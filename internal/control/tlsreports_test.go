package control

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

func tlsReport(org, id, domain string, received time.Time, success, failure int64, fails ...config.TLSReportFailure) config.TLSReport {
	return config.TLSReport{ID: org + id + domain, Received: received, Org: org, ReportID: id, Domain: domain,
		PolicyType: "sts", Success: success, Failure: failure, Failures: fails}
}

// TestTLSReportRecord: the records ask for reports to the mail host; a
// record that also sends them elsewhere is fine, one without us is not.
func TestTLSReportRecord(t *testing.T) {
	w := newRecordsWorld(t)
	ctx := context.Background()
	const domain = "bobsite.example.com"
	r, err := w.svc.MailRecords(ctx, bob, domain)
	if err != nil {
		t.Fatal(err)
	}
	rec := recordOf(t, r, MailRecordTLSRPT)
	if !rec.Optional || rec.FQDN != "_smtp._tls."+domain || rec.Want != "v=TLSRPTv1; rua=mailto:tls-reports@"+testMailHost || rec.Status != RecordMissing {
		t.Fatalf("record %+v", rec)
	}
	for _, c := range []struct{ value, want string }{
		{"v=TLSRPTv1; rua=mailto:tls-reports@" + testMailHost, RecordOK},
		{"v=TLSRPTv1; rua=mailto:reports@elsewhere.example,mailto:TLS-Reports@" + testMailHost, RecordOK},
		{"v=TLSRPTv1; rua=mailto:reports@elsewhere.example", RecordDifferent},
	} {
		w.dns.put("_smtp._tls."+domain, "TXT", c.value)
		r, _ = w.svc.MailRecords(ctx, bob, domain)
		if got := recordOf(t, r, MailRecordTLSRPT); got.Status != c.want {
			t.Fatalf("%s: %+v", c.value, got)
		}
	}
}

// TestMailTLSReports: the reports of the last 30 days about the domain
// are summed up, failures grouped and the most frequent first; other
// domains are seen only by who may see them.
func TestMailTLSReports(t *testing.T) {
	w := newNoticeWorld(t)
	ctx := context.Background()
	now := w.now
	w.mail.set(func(f *fakeMail) {
		f.tlsReports = []config.TLSReport{
			tlsReport("Old", "0", "bobsite.example.com", now.Add(-40*24*time.Hour), 1, 99),
			tlsReport("Google", "1", "bobsite.example.com", now.Add(-48*time.Hour), 100, 0),
			tlsReport("Google", "2", "bobsite.example.com", now.Add(-24*time.Hour), 90, 10,
				config.TLSReportFailure{Result: "certificate-expired", MX: "Mail.Example.net", Count: 10}),
			tlsReport("Microsoft", "a", "bobsite.example.com", now.Add(-time.Hour), 50, 3,
				config.TLSReportFailure{Result: "certificate-expired", MX: "mail.example.net", Count: 2},
				config.TLSReportFailure{Result: "sts-policy-fetch-error", Count: 1}),
			tlsReport("Google", "3", "bobzone.org", now.Add(-time.Hour), 5, 5),
		}
	})
	got, err := w.svc.MailTLSReports(ctx, admin, "bobsite.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if got.Reports != 3 || got.Success != 240 || got.Failure != 13 || strings.Join(got.Orgs, ",") != "Google,Microsoft" || !got.Last.Equal(now.Add(-time.Hour)) {
		t.Fatalf("summary %+v", got)
	}
	if len(got.Failures) != 2 || got.Failures[0].Result != "certificate-expired" || got.Failures[0].Count != 12 ||
		got.Failures[0].MX != "mail.example.net" || strings.Join(got.Failures[0].Orgs, ",") != "Google,Microsoft" || got.Failures[1].Count != 1 {
		t.Fatalf("failures %+v", got.Failures)
	}
	dom := w.actor(w.domID, ViaSession)
	if _, err := w.svc.MailTLSReports(ctx, dom, "bobzone.org"); KindOf(err) != NotFound {
		t.Fatalf("other domain: %v", err)
	}
}

// TestNoticesOfTLSReports: enough failed connections in the reports of
// the last days are mailed to the domain's admins; a few among many are
// not, and the notice ends once the reports are fine again.
func TestNoticesOfTLSReports(t *testing.T) {
	w := newNoticeWorld(t)
	now := w.now
	set := func(list ...config.TLSReport) { w.mail.set(func(f *fakeMail) { f.tlsReports = list }) }

	set(tlsReport("Google", "1", "bobsite.example.com", now.Add(-time.Hour), 1000, 2))
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed a few failures: %+v", got)
	}
	set(tlsReport("Google", "1", "bobsite.example.com", now.Add(-time.Hour), 100, 40,
		config.TLSReportFailure{Result: "certificate-expired", MX: testMailHost, Count: 40}))
	got := byRecipient(w.round())
	m := got["dom@example.org"]
	if len(got) != 2 || m.Subject != "Mail to bobsite.example.com could not always be delivered encrypted" ||
		!strings.Contains(m.Text, "40 of 140 connections") || !strings.Contains(m.Text, "the certificate had expired") ||
		!strings.Contains(m.Text, "#/domains/bobsite.example.com/settings") {
		t.Fatalf("mails %+v", got)
	}
	// Reports older than the window no longer count.
	w.now = now.Add(4 * 24 * time.Hour)
	if w.round(); len(w.reported()) != 0 {
		t.Fatalf("reported %v", w.reported())
	}
}
