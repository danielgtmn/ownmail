package smtpd

import (
	"context"
	"strings"
	"testing"
	"time"
)

func tlsReportMail(domain string) string {
	report := `{"organization-name":"Company-X","report-id":"r-1","date-range":{"start-datetime":"2026-12-01T00:00:00Z","end-datetime":"2026-12-01T23:59:59Z"},` +
		`"policies":[{"policy":{"policy-type":"sts","policy-domain":"` + domain + `"},"summary":{"total-successful-session-count":10,"total-failure-session-count":2},` +
		`"failure-details":[{"result-type":"certificate-expired","receiving-mx-hostname":"mail.example.net","failed-session-count":2}]}]}`
	return "From: reports@sender.test\r\nTo: tls-reports@mail.example.net\r\nSubject: Report Domain: " + domain + "\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: multipart/report; report-type=tlsrpt; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nA report.\r\n" +
		"--b\r\nContent-Type: application/tlsrpt+json\r\n\r\n" + report + "\r\n--b--\r\n"
}

func TestTLSReportReceived(t *testing.T) {
	t.Parallel()
	cfg := testConfig(t)
	cfg.Limits.MaxMessageBytes = 100_000
	e := start(t, cfg)
	ctx := context.Background()

	c := dial(t, e.addr, false)
	if err := send(c, "reports@sender.test", []string{"tls-reports@mail.example.net"}, tlsReportMail("example.org")); err != nil {
		t.Fatal(err)
	}
	// About a domain that is not ours: accepted, but not kept.
	if err := send(c, "reports@sender.test", []string{"tls-reports@mail.example.net"}, tlsReportMail("other.test")); err != nil {
		t.Fatal(err)
	}
	// Not a report at all: accepted and dropped.
	if err := send(c, "reports@sender.test", []string{"tls-reports@mail.example.net"}, body); err != nil {
		t.Fatal(err)
	}
	// The same report again replaces the first.
	if err := send(c, "reports@sender.test", []string{"tls-reports@mail.example.net"}, tlsReportMail("example.org")); err != nil {
		t.Fatal(err)
	}
	list, err := e.store.TLSReports(ctx, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Domain != "example.org" || list[0].Failure != 2 || list[0].Failures[0].Result != "certificate-expired" {
		t.Fatalf("reports: %+v", list)
	}
	// No mailbox got it.
	if len(inbox(t, e, idAlice)) != 0 || len(inbox(t, e, idBob)) != 0 {
		t.Fatal("a report was delivered to a mailbox")
	}
	// The address exists only at the host name.
	c.Reset()
	c.Mail("reports@sender.test", nil)
	if got := code(c.Rcpt("tls-reports@example.org", nil)); got != 550 {
		t.Fatalf("tls-reports at a mail domain: %d", got)
	}
	if !strings.Contains(list[0].Org, "Company-X") {
		t.Fatal(list[0].Org)
	}
}
