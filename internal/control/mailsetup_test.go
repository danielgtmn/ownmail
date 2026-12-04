package control

import (
	"context"
	"strings"
	"testing"
)

func TestMergeHostSPF(t *testing.T) {
	for _, c := range []struct{ in, want, conflict string }{
		{"v=spf1 -all", "v=spf1 a -all", ""},
		{"v=spf1 ip4:192.0.2.1 mx ~all", "v=spf1 a ip4:192.0.2.1 mx ~all", ""},
		{"v=spf1 a -all", "v=spf1 a -all", ""},
		{"v=spf1 -a -all", "", "the mail server itself"},
		{"v=spf1 a ?all", "", "?all"},
	} {
		m := mergeSPF(c.in, "a")
		if c.conflict != "" {
			if !strings.Contains(m.conflict.en, c.conflict) {
				t.Errorf("%q: want conflict %q, got %+v", c.in, c.conflict, m)
			}
			continue
		}
		if m.conflict.en != "" || m.value != c.want || m.ok != (c.in == c.want) {
			t.Errorf("%q: %+v, want %q", c.in, m, c.want)
		}
	}
	// mx in a mail host's record counts as a lookup, not as a.
	if m := mergeSPF("v=spf1 mx -all", "a"); m.ok || m.value != "v=spf1 a mx -all" {
		t.Fatalf("%+v", m)
	}
}

func TestMailSetupFor(t *testing.T) {
	w := newMailWorld(t)
	ctx := context.Background()
	// bobzone.org has no MX record: not active.
	if md, err := w.svc.EnableMailDomain(ctx, bob, "bobzone.org"); err != nil || md.Active {
		t.Fatalf("%+v %v", md, err)
	}
	set, err := w.svc.MailSetupFor(ctx, "BobSite.Example.com.")
	if err != nil || set.Domain != "bobsite.example.com" || set.Client.Server != testMailHost || set.Client.IMAPPort != 993 ||
		set.Client.SMTPPort != 465 || set.Client.SMTPStartTLS != 587 {
		t.Fatalf("%+v %v", set, err)
	}
	// Inactive, unknown, the mail host itself, nonsense: all the same.
	for _, d := range []string{"bobzone.org", "unknown.example", testMailHost, "", "a b", "x"} {
		_, err := w.svc.MailSetupFor(ctx, d)
		wantKind(t, err, NotFound)
		if err.Error() != errNoMailSetup.Error() {
			t.Fatalf("%q: %v", d, err)
		}
	}
}

func TestProxyCertificateAllowed(t *testing.T) {
	w := newMailWorld(t)
	ctx := context.Background()
	if _, err := w.svc.EnableMailDomain(ctx, bob, "bobzone.org"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{
		"autoconfig.bobsite.example.com":    true,
		"AutoDiscover.BobSite.Example.com.": true,
		"autoconfig.bobzone.org":            false, // not active
		"autoconfig.unknown.example":        false,
		"bobsite.example.com":               false,
		"mail.bobsite.example.com":          false,
		"autoconfig." + testMailHost:        false,
		testMailHost:                        false,
		"autoconfig.":                       false,
		"":                                  false,
		"x.autoconfig.bobsite.example.com":  false,
	} {
		got, err := w.svc.ProxyCertificateAllowed(ctx, name)
		if err != nil || got != want {
			t.Errorf("%q: %v %v, want %v", name, got, err, want)
		}
	}
}

func TestMailboxSetupOf(t *testing.T) {
	w := newMailWorld(t)
	ctx := context.Background()
	for _, a := range []Actor{bob, admin} {
		s, err := w.svc.MailboxSetupOf(ctx, a, w.bobBox)
		if err != nil || s.Address != "info@bobsite.example.com" || s.Client.Server != testMailHost {
			t.Fatalf("%s: %+v %v", a.Name, s, err)
		}
	}
	_, err := w.svc.MailboxSetupOf(ctx, bob, "missing")
	wantKind(t, err, NotFound)
	_, err = w.svc.MailboxSetupOf(ctx, nobody, w.bobBox)
	wantKind(t, err, Unauthenticated)
}
