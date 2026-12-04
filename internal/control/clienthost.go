package control

import (
	"context"
	"strings"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// A domain's own name for mail programs (#29): instead of the mail host,
// mail programs of the domain's addresses connect to a name below the
// domain (by default mail.<domain>). It points here either by CNAME to the
// mail host (follows the server's addresses) or by A/AAAA records with the
// server's addresses (no other name appears when it is looked up, for
// networks that filter by name; they must be changed when the server's
// addresses change).
//
// OwnMail gets a certificate for the name (mailtls.go, refreshOwnCerts)
// once it points here and presents it on the mail ports when a program
// asks for the name (SNI). Device setup, the answers for automatic setup,
// the SRV records and the Apple profile use the name only while that
// certificate is valid, and the mail host otherwise. The MX record always
// names the mail host (an MX must not point to a CNAME), and calendars and
// contacts stay on the mail host.

// Ways a domain's own name points here (store.ClientHostCNAME and
// store.ClientHostAddress).
const (
	ClientHostCNAME   = store.ClientHostCNAME
	ClientHostAddress = store.ClientHostAddress
)

// MailDomainClientHost is a domain's own name for mail programs.
type MailDomainClientHost struct {
	Name string `json:"name"`
	// Record is "cname" or "address".
	Record string `json:"record"`
	// InUse: its certificate is valid, so mail programs are told to use
	// it; until then they are told the mail host.
	InUse bool `json:"in_use"`
}

// clientHostView is the view of d's own name (nil without one).
func (s *Service) clientHostView(d store.MailDomain) *MailDomainClientHost {
	if d.ClientHost == "" {
		return nil
	}
	return &MailDomainClientHost{Name: d.ClientHost, Record: d.ClientHostRecord, InUse: d.Active && s.ownCertValid(d.ClientHost)}
}

// clientHostInUse is the own name mail programs of d are told to use, or
// "" for the mail host.
func (s *Service) clientHostInUse(d store.MailDomain) string {
	if v := s.clientHostView(d); v != nil && v.InUse {
		return v.Name
	}
	return ""
}

// SetMailDomainClientHost sets the domain's own name for mail programs
// (name "" removes it) and how it points here, and returns the domain.
func (s *Service) SetMailDomainClientHost(ctx context.Context, a Actor, domain, name, record string) (MailDomain, error) {
	md, err := s.visibleMailDomain(ctx, a, domain)
	if err != nil {
		return MailDomain{}, err
	}
	if err := needMailWrite(a); err != nil {
		return MailDomain{}, err
	}
	n, err := s.clientHostName(ctx, a, md.Domain, name)
	if err != nil {
		return MailDomain{}, err
	}
	if n == "" {
		record = ""
	} else if record != ClientHostCNAME && record != ClientHostAddress {
		return MailDomain{}, errorf(Invalid, "choose how the name points to the server: %q or %q", ClientHostCNAME, ClientHostAddress)
	}
	if md.ClientHost == n && md.ClientHostRecord == record {
		return s.mailDomainViewFor(ctx, a, md)
	}
	if err := s.store.SetMailDomainClientHost(ctx, md.Domain, n, record); err != nil {
		return MailDomain{}, storeError(err)
	}
	detail := "removed"
	if n != "" {
		detail = n + " (" + record + ")"
	}
	s.record(ctx, a, "mail.domain.client-host", md.Domain, detail)
	md.ClientHost, md.ClientHostRecord = n, record
	// Look for a certificate at once (without asking a CA here; the
	// certificate loop does that within a minute).
	s.refreshMailCerts(context.WithoutCancel(ctx), false)
	v, err := s.mailDomainViewFor(ctx, a, md)
	if err != nil {
		return MailDomain{}, err
	}
	return v, s.mailChanged(ctx, md.Domain)
}

// clientHostName normalizes and checks an own name for domain: a name
// below the domain, not one OwnMail uses otherwise, not another domain's.
// Another domain is named only to an actor who sees it.
func (s *Service) clientHostName(ctx context.Context, a Actor, domain, name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", nil
	}
	n, err := store.NormalizeDomain(name)
	if err != nil || !config.ValidDomain(n) {
		return "", coded(Invalid, "client_host_invalid", `"{name}" is not a valid name; enter one like mail.{domain}`, "name", strings.TrimSpace(name), "domain", domain)
	}
	sub, ok := strings.CutSuffix(n, "."+domain)
	if !ok || sub == "" {
		return "", coded(Invalid, "client_host_below", "the name must be below {domain}, like mail.{domain}", "domain", domain)
	}
	first := strings.SplitN(sub, ".", 2)[0]
	if first == autoconfigLabel || first == autodiscoverLabel || strings.HasPrefix(first, "_") {
		return "", coded(Invalid, "client_host_setup_name", "{name} is already used for setting up mail programs; choose another name, like mail.{domain}", "name", n, "domain", domain)
	}
	if n == s.MailHost() {
		return "", coded(Invalid, "client_host_server_name", "{name} is the mail server's own name; mail programs use it anyway", "name", n)
	}
	all, err := s.store.MailDomains(ctx)
	if err != nil {
		return "", storeError(err)
	}
	for _, d := range all {
		if d.Domain == n || (d.Domain != domain && d.ClientHost == n) {
			if !a.seesDomain(d.Domain) {
				return "", coded(Conflict, "client_host_taken", "{name} is already used on this server; choose another name", "name", n)
			}
			return "", coded(Conflict, "client_host_taken_by", "{name} is already used by the domain {domain}", "name", n, "domain", d.Domain)
		}
	}
	return n, nil
}
