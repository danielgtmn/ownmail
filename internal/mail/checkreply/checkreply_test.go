package checkreply

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

// port25 is the start of an answer of Port25's verifier.
const port25 = `This message is an automatic response from Port25's authentication verifier
service at verifier.port25.com.

==========================================================
Summary of Results
==========================================================
SPF check:          pass
"iprev" check:      pass
DKIM check:         pass
DMARC check:        fail
SpamAssassin check: ham

==========================================================
Details:
==========================================================

HELO hostname:  mail.example.org
Source IP:      192.0.2.1
mail-from:      ownmail-check-0123@example.org

----------------------------------------------------------
SPF check details:
----------------------------------------------------------
Result:         pass
`

func msg(header, body string) string {
	return "From: check-auth@verifier.port25.com\r\nTo: ownmail-check-0123@example.org\r\nSubject: Authentication Report\r\n" +
		header + "\r\n" + strings.ReplaceAll(body, "\n", "\r\n")
}

func TestFromMessagePort25(t *testing.T) {
	checks, text, err := FromMessage(strings.NewReader(msg("Content-Type: text/plain; charset=us-ascii\r\n", port25)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"spf=pass", "iprev=pass", "dkim=pass", "dmarc=fail", "spamassassin=ham"}
	var got []string
	for _, c := range checks {
		got = append(got, c.Name+"="+c.Result)
	}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("checks %v, want %v", got, want)
	}
	if !strings.Contains(text, "SPF check details") || strings.Contains(text, "\r") {
		t.Fatalf("text: %q", text)
	}
}

func TestFromMessageMultipart(t *testing.T) {
	body := "--b\nContent-Type: text/plain\n\n" + port25 + "\n--b\nContent-Type: message/rfc822\n\nSubject: the test\n\nhello\n--b--\n"
	checks, _, err := FromMessage(strings.NewReader(msg("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n", body)))
	if err != nil || len(checks) != 5 {
		t.Fatalf("%v %v", checks, err)
	}
}

func TestParseAuthenticationResults(t *testing.T) {
	text := "Your message arrived with:\nAuthentication-Results: mx.example.net;\n spf=pass smtp.mailfrom=example.org;\n dkim=pass header.d=example.org;\n dmarc=pass header.from=example.org;\n spf=fail\n"
	got := Parse(text)
	if len(got) != 3 || got[0].Name != "spf" || got[0].Result != "pass" || got[2].Name != "dmarc" {
		t.Fatalf("%+v", got)
	}
}

func TestFromMessageRefuses(t *testing.T) {
	m := "Subject: x\r\nMIME-Version: 1.0\r\nContent-Type: image/png\r\n\r\nxx\r\n"
	if _, _, err := FromMessage(strings.NewReader(m)); !errors.Is(err, ErrNoText) {
		t.Fatalf("no text: %v", err)
	}
	// A long answer is cut, at a character boundary.
	long := msg("Content-Type: text/plain; charset=utf-8\r\n", "SPF check: pass\n"+strings.Repeat("ü", 20000))
	checks, text, err := FromMessage(strings.NewReader(long))
	if err != nil || len(checks) != 1 || len(text) > 16<<10 || !utf8.ValidString(text) {
		t.Fatalf("long: %d checks, %d bytes, %v", len(checks), len(text), err)
	}
	// Many check lines: bounded.
	var b strings.Builder
	for i := range 50 {
		b.WriteString("x" + strings.Repeat("a", i%26) + string(rune('a'+i%26)) + " check: pass\n")
	}
	if got := Parse(b.String()); len(got) != 20 {
		t.Fatalf("%d checks", len(got))
	}
}
