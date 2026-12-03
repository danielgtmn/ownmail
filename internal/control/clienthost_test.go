package control

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

func mustDomain(t *testing.T, s *Service, d string) store.MailDomain {
	t.Helper()
	md, err := s.store.MailDomain(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	return md
}

func TestSetMailDomainClientHost(t *testing.T) {
	w := newMailWorld(t)
	ctx := context.Background()
	const d = "bobsite.example.com"
	for _, c := range []struct {
		name, record string
		kind         Kind
	}{
		{"bobsite.example.com", ClientHostCNAME, Invalid},            // the domain itself
		{"mail.other.example", ClientHostCNAME, Invalid},             // not below it
		{"autoconfig.bobsite.example.com", ClientHostCNAME, Invalid}, // used for setup
		{"_imaps._tcp.bobsite.example.com", ClientHostCNAME, Invalid},
		{"mail bobsite.example.com", ClientHostCNAME, Invalid},
		{"mail.bobsite.example.com", "mx", Invalid},
		{"mail.bobsite.example.com", "", Invalid},
	} {
		_, err := w.svc.SetMailDomainClientHost(ctx, bob, d, c.name, c.record)
		wantKind(t, err, c.kind)
	}
	readOnly := Actor{UserID: "2", Name: "bob@example.org", Admin: true, Via: ViaToken, ReadOnly: true}
	_, err := w.svc.SetMailDomainClientHost(ctx, readOnly, d, "mail.bobsite.example.com", ClientHostCNAME)
	wantKind(t, err, Forbidden)

	md, err := w.svc.SetMailDomainClientHost(ctx, bob, d, " Mail.BobSite.Example.com. ", ClientHostAddress)
	if err != nil || md.ClientHost == nil || md.ClientHost.Name != "mail.bobsite.example.com" || md.ClientHost.Record != ClientHostAddress || md.ClientHost.InUse {
		t.Fatalf("%+v %v", md.ClientHost, err)
	}
	// Another domain cannot take the same name (it is not below it anyway),
	// and a domain cannot be another's own name.
	if _, err := w.svc.EnableMailDomain(ctx, bob, "mail.bobsite.example.com"); err == nil {
		// Allowed to add, but then it cannot be chosen again.
		_, err := w.svc.SetMailDomainClientHost(ctx, bob, d, "mail.bobsite.example.com", ClientHostCNAME)
		wantKind(t, err, Conflict)
		// An admin of only this domain is not told which other domain it is.
		some := domainAdmin(t, w.svc, "some@example.org", d)
		_, err = w.svc.SetMailDomainClientHost(ctx, some, d, "mail.bobsite.example.com", ClientHostCNAME)
		wantKind(t, err, Conflict)
		if strings.Contains(err.Error(), "used by the domain") {
			t.Errorf("names a domain the admin does not see: %v", err)
		}
	} else {
		t.Fatalf("adding mail.bobsite.example.com: %v", err)
	}
	md, err = w.svc.SetMailDomainClientHost(ctx, bob, d, "", "")
	if err != nil || md.ClientHost != nil {
		t.Fatalf("removed: %+v %v", md.ClientHost, err)
	}
}

// TestClientHostInUse: with a valid certificate for the own name, mail
// programs are told to use it, the mail service gets the certificate and
// the name; without one, the mail host.
func TestClientHostInUse(t *testing.T) {
	w := newMailWorld(t)
	svc := w.svc
	ctx := context.Background()
	svc.certs = newMailCerts(t.TempDir(), TLSInternal, "", "")
	svc.now = time.Now
	svc.refreshMailCerts(ctx, true)
	const d, own = "bobsite.example.com", "imap.bobsite.example.com"

	if set, _ := svc.MailSetupFor(ctx, d); set.Client.Server != testMailHost {
		t.Fatalf("before: %+v", set)
	}
	md, err := svc.SetMailDomainClientHost(ctx, bob, d, own, ClientHostCNAME)
	if err != nil || !md.ClientHost.InUse {
		t.Fatalf("%+v %v", md.ClientHost, err)
	}
	set, err := svc.MailSetupFor(ctx, d)
	if err != nil || set.Client.Server != own || set.Client.DAVURL != "https://"+testMailHost+"/dav/" || set.Client.MailHost != testMailHost {
		t.Fatalf("setup %+v %v", set, err)
	}
	box, err := svc.MailboxSetupOf(ctx, bob, w.bobBox)
	if err != nil || box.Client.Server != own {
		t.Fatalf("mailbox %+v %v", box, err)
	}
	if other, _ := svc.MailSetupFor(ctx, "rootsite.example.com"); other.Client.Server != testMailHost {
		t.Fatalf("other domain %+v", other)
	}
	cfg := w.mail.last()
	if len(cfg.OtherCertificates) != 1 || len(cfg.Certificates) != 1 {
		t.Fatalf("certificates %d %d", len(cfg.Certificates), len(cfg.OtherCertificates))
	}
	if name, err := parseCert(cfg.OtherCertificates[0]); err != nil || name != own {
		t.Fatalf("certificate for %q %v", name, err)
	}
	i := slices.IndexFunc(cfg.Domains, func(x config.Domain) bool { return x.Name == d })
	if i < 0 || cfg.Domains[i].ClientHost != own {
		t.Fatalf("domains %+v", cfg.Domains)
	}
	// SRV records name the own name now; one to the mail host is fine too.
	specs, err := svc.mailRecordSpecs(ctx, mustDomain(t, svc, d), testMailHost)
	if err != nil {
		t.Fatal(err)
	}
	for _, sp := range specs {
		if sp.kind == MailRecordSRVIMAPS && sp.want != "0 1 993 "+own+"." {
			t.Fatalf("SRV %+v", sp)
		}
		if sp.kind == MailRecordSRVIMAPS {
			if j := judge(sp, testMailHost, []string{"0 1 993 " + testMailHost + "."}); j.status != RecordOK {
				t.Fatalf("SRV to the mail host: %+v", j)
			}
			if j := judge(sp, testMailHost, []string{"0 1 993 " + own + "."}); j.status != RecordOK {
				t.Fatalf("SRV to the own name: %+v", j)
			}
		}
	}

	// Removed: back to the mail host, the certificate goes.
	if _, err := svc.SetMailDomainClientHost(ctx, bob, d, "", ""); err != nil {
		t.Fatal(err)
	}
	if set, _ := svc.MailSetupFor(ctx, d); set.Client.Server != testMailHost {
		t.Fatalf("after removing: %+v", set)
	}
	if cfg := w.mail.last(); len(cfg.OtherCertificates) != 0 {
		t.Fatal("certificate still pushed")
	}
}

// TestClientHostChallenges: with ACME, the CA's challenges and the
// certificate manager accept the own name, nothing else.
func TestClientHostChallenges(t *testing.T) {
	w := newMailWorld(t)
	svc := w.svc
	ctx := context.Background()
	svc.certs = newMailCerts(t.TempDir(), TLSACME, "", "")
	svc.refreshMailCerts(ctx, false)
	if svc.certs.allowed("imap.bobsite.example.com") {
		t.Fatal("allowed before it is set")
	}
	if _, err := svc.SetMailDomainClientHost(ctx, bob, "bobsite.example.com", "imap.bobsite.example.com", ClientHostCNAME); err != nil {
		t.Fatal(err)
	}
	if !svc.certs.allowed("imap.bobsite.example.com") || !svc.certs.allowed(testMailHost) || svc.certs.allowed("other.example") {
		t.Fatal("challenges")
	}
	if md, _ := svc.MailDomainOf(ctx, bob, "bobsite.example.com"); md.ClientHost.InUse {
		t.Fatal("in use without a certificate")
	}
	if err := svc.certs.manager().HostPolicy(ctx, "imap.bobsite.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := svc.certs.manager().HostPolicy(ctx, "x.bobsite.example.com"); err == nil {
		t.Fatal("certificate for any name")
	}
}

func TestClientHostRecords(t *testing.T) {
	w := newRecordsWorld(t)
	ctx := context.Background()
	d := w.dns
	const own = "mail.bobzone.org"
	if _, err := w.svc.SetMailDomainClientHost(ctx, bob, "bobzone.org", own, ClientHostCNAME); err != nil {
		t.Fatal(err)
	}
	r, _ := w.svc.MailRecords(ctx, bob, "bobzone.org")
	c := recordOf(t, r, MailRecordClientHost)
	if c.Type != "CNAME" || c.Name != "mail" || c.FQDN != own || c.Want != testMailHost+"." || c.Status != RecordMissing || !c.Optional {
		t.Fatalf("%+v", c)
	}
	d.put(own, "CNAME", testMailHost+".")
	r, _ = w.svc.MailRecords(ctx, bob, "bobzone.org")
	if c := recordOf(t, r, MailRecordClientHost); c.Status != RecordOK {
		t.Fatalf("%+v", c)
	}

	// By address: exactly the server's addresses; a changed address shows.
	if _, err := w.svc.SetMailDomainClientHost(ctx, bob, "bobzone.org", own, ClientHostAddress); err != nil {
		t.Fatal(err)
	}
	d.put(own, "CNAME")
	r, _ = w.svc.MailRecords(ctx, bob, "bobzone.org")
	a := recordOf(t, r, MailRecordClientHostA)
	if a.Type != "A" || a.Want != serverV4.String() || a.Status != RecordMissing {
		t.Fatalf("%+v", a)
	}
	if slices.ContainsFunc(r.Records, func(x MailRecord) bool { return x.Kind == MailRecordClientHostAAAA || x.Kind == MailRecordClientHost }) {
		t.Fatalf("unexpected rows %+v", r.Records)
	}
	d.put(own, "A", serverV4.String())
	r, _ = w.svc.MailRecords(ctx, bob, "bobzone.org")
	if a := recordOf(t, r, MailRecordClientHostA); a.Status != RecordOK {
		t.Fatalf("%+v", a)
	}
	d.put(own, "A", "198.51.100.7")
	r, _ = w.svc.MailRecords(ctx, bob, "bobzone.org")
	if a := recordOf(t, r, MailRecordClientHostA); a.Status != RecordDifferent || !slices.Equal(a.Found, []string{"198.51.100.7"}) {
		t.Fatalf("%+v", a)
	}
	// The MX stays on the mail host.
	if mx := recordOf(t, r, MailRecordMX); mx.Want != "10 "+testMailHost+"." {
		t.Fatalf("%+v", mx)
	}
}
