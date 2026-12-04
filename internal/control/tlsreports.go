package control

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// TLS reports (RFC 8460, #17): other servers report daily how their
// attempts to deliver encrypted to a domain went. The record
// _smtp._tls.<domain> asks them to send the reports to
// tls-reports@<mail host>; the mail service keeps those about our domains
// (config.TLSReportKeep), and this file sums them up per domain and tells
// admins when deliveries fail.

// MailTLSReportSource is the part of the mail service's admin socket that
// returns the TLS reports received; *config.Client satisfies it.
type MailTLSReportSource interface {
	TLSReports(ctx context.Context, since time.Time) ([]config.TLSReport, error)
}

const (
	// tlsReportDays is how far back MailTLSReports sums up.
	tlsReportDays = 30
	// The notice looks at the reports received in the last
	// tlsNoticeWindow: reports cover the day before, so a fixed problem
	// leaves the notice after a few days. It needs at least tlsNoticeMin
	// failed connections and at least 1 in tlsNoticeShare of them, so a
	// single odd sender is not reported.
	tlsNoticeWindow = 3 * 24 * time.Hour
	tlsNoticeMin    = 3
	tlsNoticeShare  = 20
	noticeTLS       = "tls"
)

// tlsRecordSub is the name of the TLS report record below the domain.
const tlsRecordSub = "_smtp._tls"

// tlsRPTRecord is the TXT value at _smtp._tls.<domain>.
func tlsRPTRecord(host string) string {
	return "v=TLSRPTv1; rua=mailto:" + config.TLSReportLocal + "@" + host
}

// MailTLSReports sums up the reports about a domain of the last 30 days.
type MailTLSReports struct {
	Days int `json:"days"`
	// Reports is the number of reports; Orgs the organisations that sent
	// them, as they name themselves.
	Reports int      `json:"reports"`
	Orgs    []string `json:"orgs"`
	// Success and Failure count connections of other servers to this one.
	Success int64 `json:"success"`
	Failure int64 `json:"failure"`
	// Failures are the kinds of failure, the most frequent first.
	Failures []MailTLSFailure `json:"failures"`
	// Last is when the newest report came; zero without any.
	Last time.Time `json:"last,omitzero"`
}

// MailTLSFailure is one kind of failure (RFC 8460 result type, e.g.
// "certificate-expired") at one receiving host.
type MailTLSFailure struct {
	Result string   `json:"result"`
	MX     string   `json:"mx"`
	Count  int64    `json:"count"`
	Orgs   []string `json:"orgs"`
}

// MailTLSReports sums up the TLS reports about a domain of the last 30
// days. Readable like the domain.
func (s *Service) MailTLSReports(ctx context.Context, a Actor, domain string) (MailTLSReports, error) {
	md, err := s.visibleMailDomain(ctx, a, domain)
	if err != nil {
		return MailTLSReports{}, err
	}
	list, err := s.tlsReports(ctx, s.now().Add(-tlsReportDays*24*time.Hour))
	if err != nil {
		return MailTLSReports{}, err
	}
	return summarizeTLSReports(list, md.Domain), nil
}

// tlsReports asks the mail service for the reports received since then.
func (s *Service) tlsReports(ctx context.Context, since time.Time) ([]config.TLSReport, error) {
	if s.mail == nil {
		return nil, coded(Conflict, "mail_service_down", "the mail service is not running")
	}
	src, ok := s.mail.(MailTLSReportSource)
	if !ok {
		return nil, coded(Conflict, "no_tls_reports", "this mail service does not keep reports of other servers")
	}
	sctx, cancel := context.WithTimeout(ctx, mailStatusTimeout)
	defer cancel()
	list, err := src.TLSReports(sctx, since)
	if err != nil {
		return nil, coded(Unavailable, "mail_service_unreachable", "the mail service could not be reached")
	}
	return list, nil
}

func summarizeTLSReports(list []config.TLSReport, domain string) MailTLSReports {
	out := MailTLSReports{Days: tlsReportDays, Orgs: []string{}, Failures: []MailTLSFailure{}}
	type key struct{ result, mx string }
	fails := map[key]*MailTLSFailure{}
	reports := map[string]bool{}
	for _, r := range list {
		if r.Domain != domain {
			continue
		}
		reports[r.Org+"\x00"+r.ReportID] = true
		if !slices.Contains(out.Orgs, r.Org) {
			out.Orgs = append(out.Orgs, r.Org)
		}
		out.Success += r.Success
		out.Failure += r.Failure
		if r.Received.After(out.Last) {
			out.Last = r.Received
		}
		for _, f := range r.Failures {
			k := key{f.Result, strings.ToLower(f.MX)}
			m := fails[k]
			if m == nil {
				m = &MailTLSFailure{Result: f.Result, MX: k.mx, Orgs: []string{}}
				fails[k] = m
			}
			m.Count += f.Count
			if !slices.Contains(m.Orgs, r.Org) {
				m.Orgs = append(m.Orgs, r.Org)
			}
		}
	}
	out.Reports = len(reports)
	for _, f := range fails {
		slices.Sort(f.Orgs)
		out.Failures = append(out.Failures, *f)
	}
	slices.SortFunc(out.Failures, func(a, b MailTLSFailure) int {
		if c := cmp.Compare(b.Count, a.Count); c != 0 {
			return c
		}
		return cmp.Or(cmp.Compare(a.Result, b.Result), cmp.Compare(a.MX, b.MX))
	})
	slices.Sort(out.Orgs)
	return out
}

// tlsProblems: active domains for which the reports of the last few days
// tell that other servers could not deliver encrypted. ok is false when
// the mail service could not be asked.
func (s *Service) tlsProblems(ctx context.Context, now time.Time, domains []store.MailDomain) (list []notice, ok bool) {
	if s.mail == nil {
		return nil, false
	}
	if _, isSource := s.mail.(MailTLSReportSource); !isSource {
		return nil, false
	}
	reports, err := s.tlsReports(ctx, now.Add(-tlsNoticeWindow))
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("notifications: the reports of other servers could not be read", "err", err)
		}
		return nil, false
	}
	for _, d := range domains {
		if !d.Active {
			continue
		}
		sum := summarizeTLSReports(reports, d.Domain)
		if sum.Failure < tlsNoticeMin || sum.Failure*tlsNoticeShare < sum.Success+sum.Failure {
			continue
		}
		text := fmt.Sprintf("Other servers reported that %d of %d connections to %s in the last few days could not be encrypted.",
			sum.Failure, sum.Success+sum.Failure, d.Domain)
		if len(sum.Failures) > 0 {
			text += " Most often: " + tlsResultText(sum.Failures[0].Result) + "."
		}
		if mtaSTSMode(d) == MTASTSEnforce {
			text += " Senders that follow the domain's policy do not deliver mail then."
		}
		text += " The domain's settings list what they reported."
		list = append(list, notice{id: noticeTLS + ":" + d.Domain, domain: d.Domain,
			title: "Mail to " + d.Domain + " could not always be delivered encrypted", text: text,
			page: "#/domains/" + d.Domain + "/settings"})
	}
	return list, true
}

// tlsResultText says what a result type of RFC 8460 means.
func tlsResultText(result string) string {
	switch result {
	case "starttls-not-supported":
		return "the server did not offer encryption"
	case "certificate-host-mismatch":
		return "the certificate was for another name"
	case "certificate-expired":
		return "the certificate had expired"
	case "certificate-not-trusted":
		return "the certificate was not trusted"
	case "validation-failure":
		return "the certificate could not be checked"
	case "sts-policy-fetch-error":
		return "the policy for encrypted delivery could not be fetched"
	case "sts-policy-invalid":
		return "the policy for encrypted delivery was not valid"
	case "sts-webpki-invalid":
		return "the policy for encrypted delivery was served with a certificate that is not trusted"
	case "tlsa-invalid", "dnssec-invalid", "dane-required":
		return "the server's DANE records did not fit"
	}
	return "“" + result + "”"
}
