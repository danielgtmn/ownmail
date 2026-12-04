package smtpd

import (
	"crypto"
	"strings"
	"testing"

	"github.com/emersion/go-msgauth/dkim"
	"github.com/emersion/go-smtp"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/mailtest"
)

// signPlain signs msg for domain with selector s1 the way signatures made
// before oversigning look (each field listed once), so a field put in
// front later does not break them.
func signPlain(t *testing.T, domain, keyPEM, msg string) string {
	t.Helper()
	key, err := config.ParseDKIMKey(keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	err = dkim.Sign(&b, strings.NewReader(msg), &dkim.SignOptions{
		Domain: domain, Selector: "s1", Signer: key, Hash: crypto.SHA256,
		HeaderCanonicalization: dkim.CanonicalizationRelaxed,
		BodyCanonicalization:   dkim.CanonicalizationRelaxed,
		HeaderKeys:             []string{"From", "To", "Subject", "Date", "Message-ID"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// A message once DKIM-signed for one of our domains, replayed from the
// internet with a second From (or Sender) in front, still verifies for the
// bottom field and passes DMARC, while mail clients show the top one. It
// must be refused, also when the signature does not oversign.
func TestPrependedFromRefused(t *testing.T) {
	t.Parallel()
	e := start(t, fwdConfig(t))
	senderDNS(t, e, "")
	keyPEM, record := mailtest.DKIMKey(t)
	e.res.TXT["example.org"] = []string{"v=spf1 ip4:203.0.113.0/24 -all"}
	e.res.TXT["s1._domainkey.example.org"] = []string{record}
	e.res.TXT["_dmarc.example.org"] = []string{"v=DMARC1; p=reject"}
	bobMsg := strings.Replace(goodMsg, "From: A <a@sender.test>", "From: Bob <bob@example.org>", 1)
	signed := signPlain(t, "example.org", keyPEM, bobMsg)

	e.from("192.0.2.10") // SPF passes for sender.test only
	c := dial(t, e.addr, false)
	// Control: the unaltered signed message arrives.
	if err := send(c, "a@sender.test", []string{"alice@example.org"}, signed); err != nil {
		t.Fatalf("signed message: %v", err)
	}
	for _, extra := range []string{
		"From: Admin <admin@example.org>\r\nReply-To: a@sender.test\r\n",
		"From: A <a@sender.test>\r\n",
		"Sender: Admin <admin@example.org>\r\nSender: x@sender.test\r\n",
	} {
		c.Reset()
		err := send(c, "a@sender.test", []string{"alice@example.org"}, extra+signed)
		var se *smtp.SMTPError
		if !asSMTP(err, &se) || se.Code != 550 || se.EnhancedCode != (smtp.EnhancedCode{5, 6, 0}) {
			t.Errorf("prepended %q not refused: %v", extra, err)
		}
	}
	if n := len(inbox(t, e, idAlice)); n != 1 {
		t.Fatalf("alice has %d messages, want 1", n)
	}

	// Local programs (loopback) keep the score only.
	e.from("127.0.0.1")
	c = dial(t, e.addr, false)
	if err := send(c, "a@sender.test", []string{"alice@example.org"}, "From: A <a@sender.test>\r\n"+goodMsg); err != nil {
		t.Fatalf("loopback: %v", err)
	}
}
