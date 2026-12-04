package control

import (
	"context"
	"strings"
	"testing"
)

// TestMTASTS: the policy is served for mta-sts.<active domain> only, its id
// follows the mode, the records list it, the proxy may get a certificate
// for the name, and "enforce" needs a certificate others trust.
func TestMTASTS(t *testing.T) {
	w := newRecordsWorld(t)
	ctx := context.Background()
	const domain = "bobsite.example.com"

	policy, ok, err := w.svc.MTASTSPolicyFor(ctx, "MTA-STS."+domain+".")
	if err != nil || !ok {
		t.Fatalf("policy: %v %v", ok, err)
	}
	if policy != "version: STSv1\r\nmode: testing\r\nmx: "+testMailHost+"\r\nmax_age: 604800\r\n" {
		t.Fatalf("policy %q", policy)
	}
	for _, name := range []string{"mta-sts.bobzone.org", "mta-sts.unknown.example", domain, "x.mta-sts." + domain} {
		if _, ok, err := w.svc.MTASTSPolicyFor(ctx, name); ok || err != nil {
			t.Fatalf("%s: served (%v)", name, err)
		}
	}
	if ok, err := w.svc.ProxyCertificateAllowed(ctx, "mta-sts."+domain); !ok || err != nil {
		t.Fatalf("certificate: %v %v", ok, err)
	}
	if ok, _ := w.svc.ProxyCertificateAllowed(ctx, "mta-sts.bobzone.org"); ok {
		t.Fatal("certificate for an inactive domain")
	}

	r, err := w.svc.MailRecords(ctx, bob, domain)
	if err != nil {
		t.Fatal(err)
	}
	cname, txt := recordOf(t, r, MailRecordMTASTS), recordOf(t, r, MailRecordMTASTSTXT)
	if !cname.Optional || cname.Want != testMailHost+"." || cname.FQDN != "mta-sts."+domain || cname.Status != RecordMissing {
		t.Fatalf("cname %+v", cname)
	}
	if !txt.Optional || txt.FQDN != "_mta-sts."+domain || !strings.HasPrefix(txt.Want, "v=STSv1; id=") || txt.Status != RecordMissing {
		t.Fatalf("txt %+v", txt)
	}
	testingID := txt.Want

	// The record in place: ok; another id: different.
	w.dns.put("_mta-sts."+domain, "TXT", testingID)
	if r, _ = w.svc.MailRecords(ctx, bob, domain); recordOf(t, r, MailRecordMTASTSTXT).Status != RecordOK {
		t.Fatalf("in place %+v", recordOf(t, r, MailRecordMTASTSTXT))
	}

	// Enforce: refused with the server's own certificate, then allowed.
	if _, err := w.svc.SetMailDomainMTASTS(ctx, bob, domain, MTASTSEnforce); KindOf(err) != Conflict {
		t.Fatalf("enforce with -tls internal: %v", err)
	}
	if _, err := w.svc.SetMailDomainMTASTS(ctx, bob, domain, "strict"); KindOf(err) != Invalid {
		t.Fatalf("unknown mode: %v", err)
	}
	w.svc.opts.TLSMode = TLSACME
	md, err := w.svc.SetMailDomainMTASTS(ctx, bob, domain, MTASTSEnforce)
	if err != nil || md.MTASTS != MTASTSEnforce {
		t.Fatalf("enforce: %+v %v", md, err)
	}
	if policy, _, _ := w.svc.MTASTSPolicyFor(ctx, "mta-sts."+domain); !strings.Contains(policy, "mode: enforce\r\n") {
		t.Fatalf("policy %q", policy)
	}
	r, _ = w.svc.MailRecords(ctx, bob, domain)
	if txt := recordOf(t, r, MailRecordMTASTSTXT); txt.Status != RecordDifferent || txt.Want == testingID || !strings.Contains(txt.Note, "id") {
		t.Fatalf("after the change %+v", txt)
	}
	reader := Actor{UserID: bob.UserID, Name: bob.Name, Admin: true, Via: ViaToken, ReadOnly: true}
	if _, err := w.svc.SetMailDomainMTASTS(ctx, reader, domain, MTASTSTesting); KindOf(err) != Forbidden {
		t.Fatalf("read-only: %v", err)
	}
}
