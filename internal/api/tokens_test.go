package api

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// TestTokens: an admin makes a token with the session, the token works as
// Bearer on the API without the CSRF header, a read token cannot change
// anything, tokens cannot manage tokens, and a revoked token is refused.
func TestTokens(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.setUp()
	session := func(method, path, body string) (int, string) {
		rec := e.do(req{method: method, path: path, body: body, cookie: e.cookie, csrf: true})
		return rec.Code, rec.Body.String()
	}
	bearer := func(token, method, path, body string) (int, string, string) {
		rec := e.do(req{method: method, path: path, body: body, headers: map[string]string{"Authorization": token}})
		return rec.Code, rec.Body.String(), rec.Header().Get("WWW-Authenticate")
	}

	code, body := session("POST", "/api/tokens", jsonOf("name", "assistant", "expires_in_days", 30))
	if code != 201 {
		t.Fatalf("create: %d %s", code, body)
	}
	var w struct {
		ID, Token, Access string
		ExpiresAt         *string `json:"expires_at"`
	}
	json.Unmarshal([]byte(body), &w)
	if !strings.HasPrefix(w.Token, "oma_") || w.Access != "write" || w.ExpiresAt == nil || !strings.Contains(body, `"may_forward_outside":false`) {
		t.Fatalf("token: %s", body)
	}
	// Forwarding outside only when asked for, and only with write access.
	if code, body := session("POST", "/api/tokens", jsonOf("name", "relay", "may_forward_outside", true)); code != 201 || !strings.Contains(body, `"may_forward_outside":true`) {
		t.Fatalf("relay token: %d %s", code, body)
	}
	if code, body := session("POST", "/api/tokens", jsonOf("name", "relay-read", "access", "read", "may_forward_outside", true)); code != 400 {
		t.Fatalf("read token that may forward: %d %s", code, body)
	}
	code, body = session("POST", "/api/tokens", jsonOf("name", "reader", "access", "read"))
	var r struct{ ID, Token string }
	json.Unmarshal([]byte(body), &r)
	if code != 201 || r.Token == "" {
		t.Fatalf("create read: %d %s", code, body)
	}

	// The list holds no secrets.
	code, body = session("GET", "/api/tokens", "")
	if code != 200 || strings.Contains(body, w.Token) || strings.Contains(body, r.Token) || !strings.Contains(body, "assistant") {
		t.Fatalf("list: %d %s", code, body)
	}

	// The write token changes things without a cookie or CSRF header.
	if code, body, _ := bearer("Bearer "+w.Token, "POST", "/api/mail/domains", jsonOf("domain", "example.com")); code != 201 {
		t.Fatalf("enable with token: %d %s", code, body)
	}
	if code, body, _ := bearer("bearer "+r.Token, "GET", "/api/mail/domains", ""); code != 200 || !strings.Contains(body, "example.com") {
		t.Fatalf("read with token: %d %s", code, body)
	}
	if code, body, _ := bearer("Bearer "+r.Token, "POST", "/api/mail/domains", jsonOf("domain", "example.net")); code != 403 {
		t.Fatalf("write with read token: %d %s", code, body)
	}
	// Tokens never manage tokens or admins.
	if code, _, _ := bearer("Bearer "+w.Token, "POST", "/api/tokens", jsonOf("name", "more")); code != 403 {
		t.Fatalf("token made a token: %d", code)
	}
	if code, _, _ := bearer("Bearer "+w.Token, "GET", "/api/tokens", ""); code != 403 {
		t.Fatalf("token listed tokens: %d", code)
	}
	// The activity log names the token.
	if _, body, _ := bearer("Bearer "+r.Token, "GET", "/api/activity", ""); !strings.Contains(body, "via token assistant") {
		t.Fatalf("activity: %s", body)
	}

	// Bad headers are 401 with a challenge, never "nobody".
	for _, h := range []string{"Bearer", "Basic abc", "Bearer oma_unknown", "Bearer " + w.Token + "x"} {
		if code, body, ch := bearer(h, "GET", "/api/mail/domains", ""); code != 401 || !strings.HasPrefix(ch, "Bearer") {
			t.Fatalf("%q: %d %s %q", h, code, body, ch)
		}
	}

	// Revoking stops the token at once.
	if code, body := session("DELETE", "/api/tokens/"+r.ID, ""); code != 204 {
		t.Fatalf("revoke: %d %s", code, body)
	}
	if code, _, _ := bearer("Bearer "+r.Token, "GET", "/api/mail/domains", ""); code != 401 {
		t.Fatalf("revoked token: %d", code)
	}
	if code, _ := session("DELETE", "/api/tokens/"+r.ID, ""); code != 404 {
		t.Fatalf("revoke twice: %d", code)
	}
}

// TestTokenNeverGetsPasswordsOrMail: even a write token cannot set or make
// passwords, change whether app passwords are needed, or import or export
// mail; a read-only token's check of a domain changes nothing.
func TestTokenNeverGetsPasswordsOrMail(t *testing.T) {
	t.Parallel()
	e, _ := newMailEnv(t)
	wantStatus(t, e.as("PUT", "/api/settings", `{"mail_host":"mail.example.net"}`), 200, "")
	wantStatus(t, e.as("POST", "/api/mail/domains", `{"domain":"example.com"}`), 201, "")
	rec := e.as("POST", "/api/mail/domains/example.com/mailboxes", jsonOf("local_part", "anna", "password", newPassword()))
	wantStatus(t, rec, 201, "")
	anna := decode[control.Mailbox](t, rec)
	rec = e.as("POST", "/api/mail/domains/example.com/mailboxes", jsonOf("local_part", "team", "kind", "shared"))
	wantStatus(t, rec, 201, "")
	team := decode[control.Mailbox](t, rec)

	ctx := context.Background()
	admin, err := e.svc.SessionActor(ctx, e.cookie)
	if err != nil {
		t.Fatal(err)
	}
	w, err := e.svc.CreateToken(ctx, admin, "writer", "write", 0)
	if err != nil {
		t.Fatal(err)
	}
	as := func(method, path, body string) *httptest.ResponseRecorder {
		return e.do(req{method: method, path: path, body: body, headers: map[string]string{"Authorization": "Bearer " + w.Secret}})
	}
	mb := "/api/mail/mailboxes/" + anna.ID
	byAddr := "/api/mail/domains/example.com/mailboxes/anna"
	for _, c := range []struct{ method, path, body string }{
		{"POST", mb + "/password", jsonOf("password", newPassword())},
		{"POST", mb + "/app-passwords", jsonOf("name", "phone")},
		{"PATCH", mb, `{"app_passwords_only":true}`},
		{"PUT", "/api/mail/mailboxes/" + team.ID + "/kind", jsonOf("kind", "personal", "password", newPassword())},
		{"POST", "/api/mail/domains/example.com/mailboxes", jsonOf("local_part", "max", "password", newPassword())},
		{"GET", byAddr + "/export", ""},
		{"POST", byAddr + "/imports/check", jsonOf("host", "imap.example.org", "port", 993, "username", "me@example.org", "password", newPassword())},
		{"POST", byAddr + "/imports", jsonOf("host", "imap.example.org", "port", 993, "username", "me@example.org", "password", newPassword())},
		{"POST", byAddr + "/uploads", jsonOf("file_name", "mail.zip", "size", 100)},
		{"PUT", byAddr + "/uploads/x?offset=0", "data"},
		{"POST", byAddr + "/imports/x/start", "{}"},
	} {
		rec := as(c.method, c.path, c.body)
		if rec.Code != 403 || !strings.Contains(rec.Body.String(), "access token") {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body)
		}
	}
	// Nothing changed: no mailbox max, no app password.
	if aps, _ := e.svc.AppPasswords(ctx, admin, anna.ID); len(aps) != 0 {
		t.Fatalf("app passwords: %+v", aps)
	}
	if list, _ := e.svc.Mailboxes(ctx, admin, "example.com"); len(list) != 2 {
		t.Fatalf("mailboxes: %d", len(list))
	}
	// The same with the session works (one route as a check of the test).
	wantStatus(t, e.as("POST", mb+"/app-passwords", jsonOf("name", "phone")), 201, "")
}
