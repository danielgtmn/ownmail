package api

import (
	"context"
	"testing"
)

func TestConnectRoutes(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.setUp()
	wantStatus(t, e.as("PUT", "/api/settings", `{"mail_host":"mail.example.net"}`), 200, "")
	rec := e.as("GET", "/api/connect/programs", "")
	wantStatus(t, rec, 200, "")
	if rec.Body.String() != "[]\n" {
		t.Fatalf("programs %s", rec.Body)
	}
	wantStatus(t, e.as("GET", "/api/connect/requests/nope", ""), 404, "start again")
	wantStatus(t, e.as("POST", "/api/connect/requests/nope", `{"accept":true,"access":"read"}`), 404, "start again")
	wantStatus(t, e.as("POST", "/api/connect/programs/disconnect", `{"id":"nope"}`), 404, "not connected")
	wantStatus(t, e.do(req{method: "GET", path: "/api/connect/programs"}), 401, "")

	// Never with an access token.
	admin, err := e.svc.SessionActor(context.Background(), e.cookie)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.CreateToken(context.Background(), admin, "w", "write", 0)
	if err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do(req{method: "GET", path: "/api/connect/programs", headers: map[string]string{"Authorization": "Bearer " + tok.Secret}}), 403, "password")
}
