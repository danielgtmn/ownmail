package auth

import (
	"errors"
	"strings"
	"testing"

	"github.com/emersion/go-msgauth/dkim"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/mailtest"
)

func TestSignature(t *testing.T) {
	key, txt := mailtest.DKIMKey(t)
	other, _ := mailtest.NewDKIMKey(t)
	d := &config.Domain{Name: "example.org", DKIM: []config.DKIMKey{
		{Selector: "old", PrivateKeyPEM: other},
		{Selector: "s1", PrivateKeyPEM: key, Active: true},
	}}
	msg := "From: a@example.org\r\nTo: b@remote.test\r\nSubject:  Hi  there\r\nX-Other: 1\r\n\r\nBody  line \r\n\r\n\r\n"
	s := NewSigner()
	sig, err := s.Signature(d, strings.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(sig, "DKIM-Signature: ") || !strings.HasSuffix(sig, "\r\n") ||
		!strings.Contains(sig, "c=relaxed/relaxed") || !strings.Contains(sig, "a=rsa-sha256") || !strings.Contains(sig, "s=s1") {
		t.Fatalf("signature %q", sig)
	}
	// Relaxed canonicalization survives whitespace changes in transit.
	transit := strings.Replace(sig+msg, "Subject:  Hi  there", "Subject: Hi there", 1)
	vs, err := dkim.VerifyWithOptions(strings.NewReader(transit), &dkim.VerifyOptions{
		LookupTXT: func(string) ([]string, error) { return []string{txt}, nil },
	})
	if err != nil || len(vs) != 1 || vs[0].Err != nil {
		t.Fatalf("verify: %v %+v", err, vs)
	}
	if h := strings.Join(vs[0].HeaderKeys, ","); h != "To,From,From,Reply-To,Subject,Subject,Sender" {
		t.Fatalf("signed headers %s", h)
	}
	// A changed body fails.
	vs, _ = dkim.VerifyWithOptions(strings.NewReader(sig+strings.Replace(msg, "Body", "body", 1)), &dkim.VerifyOptions{
		LookupTXT: func(string) ([]string, error) { return []string{txt}, nil },
	})
	if len(vs) != 1 || vs[0].Err == nil {
		t.Fatal("tampered body verified")
	}

	if _, err := s.Signature(&config.Domain{Name: "x.test"}, strings.NewReader(msg)); !errors.Is(err, ErrNoKey) {
		t.Fatalf("no key: %v", err)
	}
}

// From, Reply-To, Subject and Sender are oversigned: a copy added later,
// in front of the signed one where mail clients read it, breaks the
// signature, even for a field the message did not have.
func TestSignatureOversigned(t *testing.T) {
	key, txt := mailtest.DKIMKey(t)
	d := &config.Domain{Name: "example.org", DKIM: []config.DKIMKey{{Selector: "s1", PrivateKeyPEM: key, Active: true}}}
	msg := "From: Bob <bob@example.org>\r\nTo: x@remote.test\r\nSubject: hi\r\nReply-To: bob@example.org\r\n\r\nBody\r\n"
	sig, err := NewSigner().Signature(d, strings.NewReader(msg))
	if err != nil {
		t.Fatal(err)
	}
	verify := func(m string) error {
		t.Helper()
		vs, err := dkim.VerifyWithOptions(strings.NewReader(m), &dkim.VerifyOptions{
			LookupTXT: func(string) ([]string, error) { return []string{txt}, nil },
		})
		if err != nil || len(vs) != 1 {
			t.Fatalf("verify: %v %+v", err, vs)
		}
		return vs[0].Err
	}
	if err := verify(sig + msg); err != nil {
		t.Fatalf("unaltered: %v", err)
	}
	for _, extra := range []string{
		"From: Admin <admin@example.org>\r\n",
		"Reply-To: evil@attacker.test\r\n",
		"Subject: urgent\r\n",
		"Sender: admin@example.org\r\n",
	} {
		if verify(extra+sig+msg) == nil {
			t.Errorf("signature still verifies with %q added in front", extra)
		}
		if verify(sig+extra+msg) == nil {
			t.Errorf("signature still verifies with %q added after it", extra)
		}
	}
	// A field the signature does not cover may still be added.
	if err := verify("X-Spam: no\r\n" + sig + msg); err != nil {
		t.Fatalf("unsigned field added: %v", err)
	}
}
