package control

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestSelfServiceHealth: mailbox users sign in at the mail host once it
// has a name and a certificate.
func TestSelfServiceHealth(t *testing.T) {
	w := newMailWorld(t)
	svc := w.svc
	ctx := context.Background()
	svc.now = time.Now
	selfService := func() MailHealthCheck {
		t.Helper()
		h, err := svc.MailHealth(ctx, admin)
		if err != nil {
			t.Fatal(err)
		}
		return healthCheck(t, h, HealthSelfService)
	}
	if p := svc.selfServiceProblem(); p != "" {
		t.Fatal(p)
	}
	if c := selfService(); c.State != HealthWarning || !strings.Contains(c.Detail, "certificate") {
		t.Fatalf("no certificate: %+v", c)
	}
	svc.certs = newMailCerts(t.TempDir(), TLSInternal, "", "")
	svc.refreshMailCerts(ctx, true)
	if c := selfService(); c.State != HealthOK || !strings.Contains(c.Detail, testMailHost) {
		t.Fatalf("ready: %+v", c)
	}
	if got := len(svc.mailCertificates()); got != 1 {
		t.Fatalf("%d certificates", got)
	}
	// Without a mail host there is no sign-in page.
	if _, err := svc.UpdateSettings(ctx, admin, SettingsUpdate{MailHost: strp("")}); err != nil && KindOf(err) != NotSynced {
		t.Fatal(err)
	}
	if svc.selfServiceProblem() != selfServiceNoHost {
		t.Fatal("no problem without a mail host")
	}
	if c := selfService(); c.State != HealthUnknown {
		t.Fatalf("no host: %+v", c)
	}
}
