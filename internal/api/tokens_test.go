package api

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestTokens: an admin makes a token with the session, the token works as
// Bearer on the API without the CSRF header, a read token cannot change
// anything, tokens cannot manage tokens, and a revoked token is refused.
func TestTokens(t *testing.T) {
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
	if !strings.HasPrefix(w.Token, "oma_") || w.Access != "write" || w.ExpiresAt == nil {
		t.Fatalf("token: %s", body)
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
