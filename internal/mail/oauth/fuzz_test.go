package oauth

import (
	"net/url"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzRedirect checks return addresses as anyone can register and then
// ask for at /authorize (both unauthenticated). The address a code is
// sent to is a registered one exactly, or http to the own computer with
// the same host, path and query as a registered one (only the port may
// differ); https addresses match only exactly.
func FuzzRedirect(f *testing.F) {
	for _, s := range [][2]string{
		{"https://app.example.com/callback", "https://app.example.com/callback"},
		{"https://app.example.com/callback", "https://app.example.com/callback?x=1"},
		{"http://127.0.0.1/callback", "http://127.0.0.1:53123/callback"},
		{"http://localhost:8080/cb?a=b", "http://localhost:9/cb?a=b"},
		{"http://[::1]/cb", "http://[::1]:1/cb"},
		{"http://localhost/cb", "http://localhost@evil.test/cb"},
		{"http://127.0.0.1/cb", "http://127.0.0.1.evil.test/cb"},
		{"https://app.example.com/cb", "https://APP.example.com/cb"},
		{"myapp:/callback", "myapp:/callback"},
		{"https://user:pw@app.example.com/cb#x", "https://app.example.com/cb"},
	} {
		f.Add(s[0], s[1])
	}
	f.Fuzz(func(t *testing.T, registered, given string) {
		if validRedirect(registered) {
			u, err := url.Parse(registered)
			if err != nil || u.User != nil || u.Fragment != "" || u.Host == "" ||
				!(u.Scheme == "https" || u.Scheme == "http" && loopback(u.Hostname())) {
				t.Fatalf("validRedirect accepted %q", registered)
			}
		}
		if !validRedirect(registered) || !validRedirect(given) || !matchRedirect([]string{registered}, given) {
			return
		}
		if given == registered {
			return
		}
		r, _ := url.Parse(registered)
		g, err := url.Parse(given)
		if err != nil || g.Scheme != "http" || r.Scheme != "http" || !loopback(g.Hostname()) ||
			g.Hostname() != r.Hostname() || g.Path != r.Path || g.RawQuery != r.RawQuery || g.User != nil {
			t.Fatalf("%q matched registered %q", given, registered)
		}
	})
}

// FuzzCleanName cleans the names programs give themselves, which the
// mailbox owner sees when asked to allow access.
func FuzzCleanName(f *testing.F) {
	for _, s := range []string{
		"Claude", "  My\tApp \r\n(beta) ", "evil‮gnp.exe", "zero​width", "\xff\xfe broken",
		strings.Repeat("ü", 100), "a\u0085b c", "",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := cleanName(s)
		if !utf8.ValidString(n) || utf8.RuneCountInString(n) > MaxNameRunes || n != strings.TrimSpace(n) {
			t.Fatalf("cleanName(%q) = %q", s, n)
		}
		for _, r := range n {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.IsSpace(r) && r != ' ' {
				t.Fatalf("cleanName(%q) = %q keeps %U", s, n, r)
			}
		}
		if strings.Contains(n, "  ") || cleanName(n) != n {
			t.Fatalf("cleanName(%q) = %q is not clean", s, n)
		}
	})
}
