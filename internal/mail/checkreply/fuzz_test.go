package checkreply

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

func checkResults(t *testing.T, checks []config.CheckResult) {
	t.Helper()
	if len(checks) > config.CheckReplyMaxChecks {
		t.Fatalf("%d checks", len(checks))
	}
	seen := map[string]bool{}
	for _, c := range checks {
		if c.Name == "" || c.Result == "" || seen[c.Name] || c.Result != strings.ToLower(c.Result) {
			t.Fatalf("checks %+v", checks)
		}
		seen[c.Name] = true
	}
}

// FuzzParse reads the text of answers as any checking service (or anyone
// who knows the address) can write it.
func FuzzParse(f *testing.F) {
	f.Add(port25)
	f.Add("Authentication-Results: mx.example.net;\n spf=pass smtp.mailfrom=example.org;\n dkim=pass header.d=example.org;\n dmarc=pass\n")
	f.Add("\"iprev\" check: pass\nSPF_x check: FAIL\n")
	f.Add(strings.Repeat("x check: pass\n", 30))
	f.Fuzz(func(t *testing.T, text string) {
		checkResults(t, Parse(text))
	})
}

// FuzzFromMessage reads answer messages: the text kept is valid UTF-8
// and bounded.
func FuzzFromMessage(f *testing.F) {
	f.Add([]byte(msg("Content-Type: text/plain; charset=us-ascii\r\n", port25)))
	f.Add([]byte(msg("MIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=b\r\n",
		"--b\nContent-Type: text/plain\n\n"+port25+"\n--b\nContent-Type: message/rfc822\n\nSubject: the test\n\nhello\n--b--\n")))
	f.Add([]byte("Subject: x\r\nMIME-Version: 1.0\r\nContent-Type: image/png\r\n\r\nxx\r\n"))
	f.Add([]byte(msg("Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n", "U1BGIGNoZWNrOiBwYXNzCg==\n")))
	f.Add([]byte(msg("Content-Type: text/plain; charset=x-unknown\r\n", "SPF check: pass\xff\n")))
	f.Fuzz(func(t *testing.T, data []byte) {
		checks, text, err := FromMessage(strings.NewReader(string(data)))
		if err != nil {
			if checks != nil || text != "" {
				t.Fatalf("results with error %v", err)
			}
			return
		}
		checkResults(t, checks)
		if len(text) > config.CheckReplyMaxText || !utf8.ValidString(text) {
			t.Fatalf("text: %d bytes %q", len(text), text)
		}
	})
}
