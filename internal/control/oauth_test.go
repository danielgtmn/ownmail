package control

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func registerProgram(t *testing.T, h http.Handler, name string) int {
	t.Helper()
	body := `{"client_name":"` + name + `","redirect_uris":["http://127.0.0.1:9/cb"],"token_endpoint_auth_method":"none"}`
	req := httptest.NewRequest("POST", "https://mail.host.test"+OAuthBasePath+"/oauth2/register", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

// TestOAuthPrograms: programs that registered themselves and were never
// agreed to are removed after a day; registering is limited per address;
// an actor of a connected program is treated like an access token.
func TestOAuthPrograms(t *testing.T) {
	w := newMailWorld(t)
	ctx := context.Background()
	h := w.svc.OAuthHandler(func(*http.Request) string { return "" }, func(*http.Request) string { return "192.0.2.7" })
	if code := registerProgram(t, h, "Left alone"); code != http.StatusCreated {
		t.Fatalf("register: %d", code)
	}
	o, err := w.svc.oauth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		list, err := o.plugin.Clients(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if err := w.svc.pruneOAuthClients(ctx); err != nil || count() != 1 {
		t.Fatalf("pruned too early: %d %v", count(), err)
	}
	w.now = w.now.Add(oauthClientUnused + time.Minute)
	if err := w.svc.pruneOAuthClients(ctx); err != nil || count() != 0 {
		t.Fatalf("not pruned: %d %v", count(), err)
	}
	for i := range oauthRegisterPerHour {
		if code := registerProgram(t, h, "p"); code != http.StatusCreated {
			t.Fatalf("register %d: %d", i, code)
		}
	}
	if code := registerProgram(t, h, "p"); code != http.StatusTooManyRequests {
		t.Fatalf("over the limit: %d", code)
	}

	// The actor of a program: like a token, never what needs a person.
	a := Actor{UserID: admin.UserID, Name: admin.Name, Admin: true, Via: ViaOAuth, tokenName: "Claude"}
	if err := needPerson(a, "setting a password"); KindOf(err) != Forbidden {
		t.Fatalf("needPerson: %v", err)
	}
	if err := needSession(a, "making tokens"); KindOf(err) != Forbidden {
		t.Fatalf("needSession: %v", err)
	}
	if a.label() != "root@example.org via program Claude" || !a.administers() {
		t.Fatalf("label %q", a.label())
	}
	if _, err := w.svc.ConnectedPrograms(ctx, a); KindOf(err) != Forbidden {
		t.Fatalf("list with a program: %v", err)
	}

	// A new mail server name makes a new server; tokens for the old name
	// are not taken.
	if _, err := w.svc.OAuthActor(ctx, "nope"); KindOf(err) != Unauthenticated {
		t.Fatalf("unknown token: %v", err)
	}
	if _, err := w.svc.UpdateSettings(ctx, admin, SettingsUpdate{MailHost: strp("mail.other.test")}); err != nil {
		t.Fatal(err)
	}
	if o2, _ := w.svc.oauth(ctx); o2 == o || o2.resource != "https://mail.other.test/api/mcp" {
		t.Fatalf("not rebuilt: %+v", o2)
	}
	if got := w.svc.OAuthResourceMetadata(); got != "https://mail.other.test/.well-known/oauth-protected-resource/api/mcp" {
		t.Fatal(got)
	}
}
