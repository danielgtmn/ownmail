package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/api"
	"github.com/ownlabs-dev/ownmail/internal/control"
	"github.com/ownlabs-dev/ownmail/internal/updates"
)

func TestFlagsFromEnvironment(t *testing.T) {
	if got := envName("trusted-proxies"); got != "OWNMAIL_TRUSTED_PROXIES" {
		t.Fatal(got)
	}
	env := map[string]string{"OWNMAIL_DATA": "/srv/mail", "OWNMAIL_LISTEN": ":9000", "OWNMAIL_ALLOW_PRIVATE_MX": "true"}
	lookup := func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	var f serveFlags
	fs := serveFlagSet(&f)
	if err := parseFlags(fs, []string{"-listen", ":7000"}, lookup); err != nil {
		t.Fatal(err)
	}
	// The command line wins over the environment.
	if f.data != "/srv/mail" || f.listen != ":7000" || !f.allowPrivateMX || f.smtp != ":25" || f.tls != "acme" {
		t.Fatalf("%+v", f)
	}
	env["OWNMAIL_ALLOW_PRIVATE_MX"] = "maybe"
	if err := parseFlags(serveFlagSet(&serveFlags{}), nil, lookup); err == nil || !strings.Contains(err.Error(), "OWNMAIL_ALLOW_PRIVATE_MX") {
		t.Fatalf("bad value: %v", err)
	}
}

func TestRunCommands(t *testing.T) {
	var out, errOut bytes.Buffer
	if err := run([]string{"version"}, &out, &errOut); err != nil || !strings.HasPrefix(out.String(), "ownmail ") {
		t.Fatalf("%q %v", out.String(), err)
	}
	if err := run(nil, &out, &errOut); err == nil {
		t.Fatal("no command accepted")
	}
	if err := run([]string{"admin", "reset-password", "-data", t.TempDir(), "a@example.org"}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "no OwnMail data") {
		t.Fatalf("reset without data: %v", err)
	}
	// The updater refuses to start without knowing which container is its.
	for _, id := range []string{"", "Not Valid", "../x"} {
		if err := run([]string{"updater", "-updater-id", id}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "OWNMAIL_UPDATER_ID") {
			t.Fatalf("updater with id %q: %v", id, err)
		}
	}
	dir := t.TempDir()
	if err := run([]string{"updater", "-alive", "-updates-dir", dir}, &out, &errOut); err == nil {
		t.Fatal("alive without a heartbeat")
	}
	updates.WriteFile(dir, updates.HeartbeatFile, updates.Heartbeat{At: time.Now()}, 0o644)
	if err := run([]string{"updater", "-alive", "-updates-dir", dir}, &out, &errOut); err != nil {
		t.Fatalf("alive: %v", err)
	}
	updates.WriteFile(dir, updates.HeartbeatFile, updates.Heartbeat{At: time.Now().Add(-time.Hour)}, 0o644)
	if err := run([]string{"updater", "-alive", "-updates-dir", dir}, &out, &errOut); err == nil {
		t.Fatal("alive with an old heartbeat")
	}
	if err := run([]string{"updater", "-updater-id", "box", "-updates-dir", filepath.Join(t.TempDir(), "missing")}, &out, &errOut); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("updater without its directory: %v", err)
	}
}

// TestForwardedFor: the mail service's web handler sees only the address
// the trusted proxies vouch for, never one the client made up.
func TestForwardedFor(t *testing.T) {
	var got []string
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.Header.Values("X-Forwarded-For") })
	srv := &api.Server{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	h := forwardedFor(srv, next)
	for _, c := range []struct {
		remote, xff, want string
	}{
		{"203.0.113.7:1000", "198.51.100.1", "203.0.113.7"},
		{"10.0.0.2:1000", "6.6.6.6, 198.51.100.1", "198.51.100.1"},
		{"10.0.0.2:1000", "", "10.0.0.2"},
	} {
		r := httptest.NewRequest("GET", "/dav/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		h.ServeHTTP(httptest.NewRecorder(), r)
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("%s %q: %v", c.remote, c.xff, got)
		}
	}
}

// TestRouting: the mail service's paths win over the web interface, which
// gets everything else (the administration below /admin, the mailbox
// users' area elsewhere).
func TestRouting(t *testing.T) {
	answer := func(name string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(name)) })
	}
	svc := &control.Service{}
	h := handler(&api.Server{Control: svc}, svc, answer("mailweb"), answer("ui"))
	for path, want := range map[string]string{
		"/account/api/me":      "mailweb",
		"/account/api/session": "mailweb",
		"/dav":                 "mailweb",
		"/dav/calendars/x":     "mailweb",
		"/.well-known/caldav":  "mailweb",
		"/.well-known/carddav": "mailweb",
		"/mcp":                 "mailweb",
		"/oauth/authorize":     "mailweb",
		"/.well-known/oauth-authorization-server": "mailweb",
		"/":         "ui",
		"/admin":    "ui",
		"/admin/x":  "ui",
		"/settings": "ui",
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "https://mail.example.com"+path, nil))
		if rec.Body.String() != want {
			t.Errorf("%s: %q, want %q", path, rec.Body, want)
		}
	}
	// The administration's authorization server has its own paths, also
	// below the well-known ones of the mailboxes' (here without a mail
	// server name, so it answers that it needs one).
	for _, path := range []string{"/api/oauth/oauth2/token", "/.well-known/oauth-authorization-server/api/oauth", "/.well-known/oauth-protected-resource/api/mcp"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "https://mail.example.com"+path, nil))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "mail server's name") {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	// The administration's endpoint for AI programs is its own, next to
	// the mailbox's /mcp: without a token it asks for one.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "https://mail.example.com/api/mcp", nil))
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "access token") {
		t.Errorf("/api/mcp: %d %s", rec.Code, rec.Body)
	}
}

func TestPrepareDataDir(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(data, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := prepareDataDir(data); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{data, filepath.Join(data, runDir), filepath.Join(data, tlsDir), filepath.Join(data, mailDir)} {
		fi, err := os.Stat(d)
		if err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %v %v", d, fi.Mode().Perm(), err)
		}
	}
}
