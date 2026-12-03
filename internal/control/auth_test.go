package control

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// newPassword is a fresh password that meets the rules.
func newPassword() string { return "pw-" + randomString(12) }

// authService is a service with a clock the test moves.
func authService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	svc := newService(t)
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return now }
	svc.store.Now = svc.now
	return svc, &now
}

func TestSetup(t *testing.T) {
	ctx := context.Background()
	svc, _ := authService(t)
	if need, err := svc.SetupRequired(ctx); err != nil || !need {
		t.Fatalf("setup required: %v %v", need, err)
	}
	code := svc.SetupCode()
	if len(code) != 29 || strings.Count(code, "-") != 5 {
		t.Fatalf("setup code %q", code)
	}
	pw := newPassword()
	c := Credentials{Email: "Root@Example.org", Password: pw, ClientIP: "192.0.2.10"}

	// A wrong code, and too many of them.
	_, _, err := svc.Setup(ctx, "WRONG-CODE", c)
	wantKind(t, err, Invalid)
	for range loginMaxPerName - 1 {
		_, _, err = svc.Setup(ctx, "WRONG-CODE", c)
		wantKind(t, err, Invalid)
	}
	_, _, err = svc.Setup(ctx, code, c)
	wantKind(t, err, Throttled)
	// From another address it works; the code is not case sensitive.
	c.ClientIP = "192.0.2.11"
	_, _, err = svc.Setup(ctx, strings.ToLower(code), Credentials{Email: "not an address", Password: pw, ClientIP: c.ClientIP})
	wantKind(t, err, Invalid)
	_, _, err = svc.Setup(ctx, code, Credentials{Email: "root@example.org", Password: "short", ClientIP: c.ClientIP})
	wantKind(t, err, Invalid)
	a, secret, err := svc.Setup(ctx, strings.ToLower(code), c)
	if err != nil || a.Email != "root@example.org" || secret == "" {
		t.Fatalf("setup: %+v %v", a, err)
	}
	if act, err := svc.SessionActor(ctx, secret); err != nil || act.Name != "root@example.org" || act.Via != ViaSession {
		t.Fatalf("session: %+v %v", act, err)
	}
	if svc.SetupCode() != "" {
		t.Fatal("setup code kept after setup")
	}
	if need, _ := svc.SetupRequired(ctx); need {
		t.Fatal("still required")
	}
	_, _, err = svc.Setup(ctx, code, Credentials{Email: "other@example.org", Password: pw, ClientIP: "192.0.2.12"})
	wantKind(t, err, Conflict)

	// A restart has no code.
	svc2, err := New(ctx, Config{Store: svc.store, Resolver: noAddrs{}})
	if err != nil || svc2.SetupCode() != "" {
		t.Fatalf("code after restart %q %v", svc2.SetupCode(), err)
	}
}

// setUp creates the first admin and returns their password.
func setUp(t *testing.T, svc *Service) (Admin, string, string) {
	t.Helper()
	pw := newPassword()
	a, secret, err := svc.Setup(context.Background(), svc.SetupCode(), Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.1"})
	if err != nil {
		t.Fatal(err)
	}
	return a, pw, secret
}

func TestSignInAndSessions(t *testing.T) {
	ctx := context.Background()
	svc, now := authService(t)
	_, pw, first := setUp(t, svc)

	_, secret, err := svc.SignIn(ctx, Credentials{Email: " ROOT@example.org", Password: pw, ClientIP: "192.0.2.2"})
	if err != nil || secret == "" || secret == first {
		t.Fatalf("sign in: %v", err)
	}
	_, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw + "x", ClientIP: "192.0.2.2"})
	wantKind(t, err, Unauthenticated)
	_, _, err = svc.SignIn(ctx, Credentials{Email: "nobody@example.org", Password: pw, ClientIP: "192.0.2.2"})
	wantKind(t, err, Unauthenticated)
	_, err = svc.SessionActor(ctx, "not-a-session")
	wantKind(t, err, Unauthenticated)
	_, err = svc.SessionActor(ctx, "")
	wantKind(t, err, Unauthenticated)

	// Too many failures for one address from one client: that client
	// waits even with the right password; others are not locked out.
	for range loginMaxPerName {
		_, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: "wrong-" + randomString(6), ClientIP: "192.0.2.3"})
		wantKind(t, err, Unauthenticated)
	}
	_, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.3"})
	wantKind(t, err, Throttled)
	if _, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.4"}); err != nil {
		t.Fatalf("another client locked out: %v", err)
	}

	// A client over its limit (many people behind one address) gets "too
	// many attempts" for wrong guesses, but the right password still works.
	for i := range loginMaxPerClient {
		_, _, err = svc.SignIn(ctx, Credentials{Email: fmt.Sprintf("guess%d@example.org", i), Password: "wrong-" + randomString(6), ClientIP: "198.51.100.7"})
		wantKind(t, err, Unauthenticated)
	}
	_, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: "wrong-" + randomString(6), ClientIP: "198.51.100.7"})
	wantKind(t, err, Throttled)
	_, _, err = svc.SignIn(ctx, Credentials{Email: "nobody@example.org", Password: pw, ClientIP: "198.51.100.7"})
	wantKind(t, err, Throttled)
	if _, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "198.51.100.7"}); err != nil {
		t.Fatalf("right password from a busy client: %v", err)
	}

	// Guessing spread over many clients is bounded per address.
	for i := range loginMaxPerAddress {
		_, _, _ = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: "wrong-" + randomString(6), ClientIP: fmt.Sprintf("203.0.113.%d", i)})
	}
	_, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.5"})
	wantKind(t, err, Throttled)
	*now = now.Add(loginWindow)
	if _, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.3"}); err != nil {
		t.Fatalf("after the window: %v", err)
	}

	// Sessions end when idle for too long ...
	*now = now.Add(SessionIdleTimeout)
	_, err = svc.SessionActor(ctx, secret)
	wantKind(t, err, Unauthenticated)
	// ... and after their lifetime, even when used.
	_, secret, _ = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.2"})
	for range 14 { // 28 days, used every other day
		*now = now.Add(2 * 24 * time.Hour)
		if _, err := svc.SessionActor(ctx, secret); err != nil {
			t.Fatalf("used session ended early: %v", err)
		}
	}
	*now = now.Add(SessionLifetime - 28*24*time.Hour + time.Hour)
	_, err = svc.SessionActor(ctx, secret)
	wantKind(t, err, Unauthenticated)

	// Signing out ends the session.
	_, secret, _ = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.2"})
	if err := svc.SignOut(ctx, secret); err != nil {
		t.Fatal(err)
	}
	_, err = svc.SessionActor(ctx, secret)
	wantKind(t, err, Unauthenticated)
}

func TestChangeAndResetPassword(t *testing.T) {
	ctx := context.Background()
	svc, _ := authService(t)
	_, pw, current := setUp(t, svc)
	_, other, _ := svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.2"})
	a, err := svc.SessionActor(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	next := newPassword()
	wantKind(t, svc.ChangePassword(ctx, a, "wrong-"+randomString(6), next), Invalid)
	wantKind(t, svc.ChangePassword(ctx, a, pw, "short"), Invalid)
	wantKind(t, svc.ChangePassword(ctx, System, pw, next), Forbidden)
	if err := svc.ChangePassword(ctx, a, pw, next); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SessionActor(ctx, current); err != nil {
		t.Fatalf("the current session ended: %v", err)
	}
	_, err = svc.SessionActor(ctx, other)
	wantKind(t, err, Unauthenticated)
	if _, _, err := svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: next, ClientIP: "192.0.2.2"}); err != nil {
		t.Fatal(err)
	}

	// The command line reset ends every session.
	reset := NewPassword()
	if err := svc.ResetAdminPassword(ctx, "Root@example.org", reset); err != nil {
		t.Fatal(err)
	}
	_, err = svc.SessionActor(ctx, current)
	wantKind(t, err, Unauthenticated)
	if _, _, err := svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: reset, ClientIP: "192.0.2.2"}); err != nil {
		t.Fatal(err)
	}
	wantKind(t, svc.ResetAdminPassword(ctx, "missing@example.org", reset), NotFound)
}

func TestAdmins(t *testing.T) {
	ctx := context.Background()
	svc, _ := authService(t)
	root, _, secret := setUp(t, svc)
	a, _ := svc.SessionActor(ctx, secret)
	pw := newPassword()
	added, err := svc.CreateAdmin(ctx, a, "Second@Example.org", pw, all)
	if err != nil || added.Email != "second@example.org" {
		t.Fatalf("%+v %v", added, err)
	}
	_, err = svc.CreateAdmin(ctx, a, "second@example.org", pw, all)
	wantKind(t, err, Conflict)
	_, err = svc.CreateAdmin(ctx, nobody, "third@example.org", pw, all)
	wantKind(t, err, Unauthenticated)
	if list, err := svc.Admins(ctx, a); err != nil || len(list) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	if _, _, err := svc.SignIn(ctx, Credentials{Email: "second@example.org", Password: pw, ClientIP: "192.0.2.2"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAdmin(ctx, a, added.ID); err != nil {
		t.Fatal(err)
	}
	wantKind(t, svc.DeleteAdmin(ctx, a, root.ID), Conflict)
	wantKind(t, svc.DeleteAdmin(ctx, a, "missing"), NotFound)
}

// TestMoveAdminsToAuth: an admin from before sesam keeps their password,
// their running session and their access tokens after the next start;
// a session that had ended stays ended.
func TestMoveAdminsToAuth(t *testing.T) {
	ctx := context.Background()
	svc, now := authService(t)
	pw := newPassword()
	hash, err := hashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	old, err := svc.store.AddUnmovedAdmin(ctx, "old@example.org", hash)
	if err != nil {
		t.Fatal(err)
	}
	live, idle := randomString(32), randomString(32)
	for _, o := range []store.OldSession{
		{ID: sha256Hex(live), CreatedAt: now.Add(-24 * time.Hour), LastSeenAt: now.Add(-time.Hour), ExpiresAt: now.Add(29 * 24 * time.Hour)},
		{ID: sha256Hex(idle), CreatedAt: now.Add(-10 * 24 * time.Hour), LastSeenAt: now.Add(-4 * 24 * time.Hour), ExpiresAt: now.Add(20 * 24 * time.Hour)},
	} {
		if err := svc.store.AddOldSession(ctx, old.ID, o); err != nil {
			t.Fatal(err)
		}
	}
	token := TokenPrefix + randomString(32)
	if _, err := svc.store.CreateAdminToken(ctx, store.AdminToken{AdminID: old.ID, Name: "Script", Hash: sha256Hex(token), Access: "read"}); err != nil {
		t.Fatal(err)
	}

	// The next start moves the admin.
	moved, err := New(ctx, Config{Store: svc.store, Resolver: noAddrs{}, Now: svc.now})
	if err != nil {
		t.Fatal(err)
	}
	if moved.SetupCode() != "" {
		t.Fatal("setup offered with an admin")
	}
	if a, err := moved.SessionActor(ctx, live); err != nil || a.UserID != old.ID || a.Via != ViaSession {
		t.Fatalf("running session: %+v %v", a, err)
	}
	_, err = moved.SessionActor(ctx, idle)
	wantKind(t, err, Unauthenticated)
	if a, err := moved.TokenActor(ctx, token); err != nil || a.UserID != old.ID || !a.ReadOnly {
		t.Fatalf("token: %+v %v", a, err)
	}
	if _, _, err := moved.SignIn(ctx, Credentials{Email: "old@example.org", Password: pw, ClientIP: "192.0.2.1"}); err != nil {
		t.Fatalf("old password: %v", err)
	}
	if un, _ := svc.store.UnmovedAdmins(ctx); len(un) != 0 {
		t.Fatalf("still unmoved: %+v", un)
	}
	// Another start changes nothing.
	again, err := New(ctx, Config{Store: svc.store, Resolver: noAddrs{}, Now: svc.now})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := again.SessionActor(ctx, live); err != nil {
		t.Fatalf("after another start: %v", err)
	}
}

// TestSignInLimitsSurviveRestart: failed attempts are stored, so a restart
// does not give a guessing client a fresh start.
func TestSignInLimitsSurviveRestart(t *testing.T) {
	ctx := context.Background()
	svc, _ := authService(t)
	_, pw, _ := setUp(t, svc)
	for range loginMaxPerName {
		_, _, err := svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: "wrong-" + randomString(6), ClientIP: "192.0.2.3"})
		wantKind(t, err, Unauthenticated)
	}
	restarted, err := New(ctx, Config{Store: svc.store, Resolver: noAddrs{}, Now: svc.now})
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = restarted.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.3"})
	wantKind(t, err, Throttled)
}

// TestDeleteAdminEndsSessions: a removed admin's sessions sign in nowhere.
func TestDeleteAdminEndsSessions(t *testing.T) {
	ctx := context.Background()
	svc, _ := authService(t)
	_, _, secret := setUp(t, svc)
	root, _ := svc.SessionActor(ctx, secret)
	pw := newPassword()
	second, err := svc.CreateAdmin(ctx, root, "second@example.org", pw, all)
	if err != nil {
		t.Fatal(err)
	}
	_, other, err := svc.SignIn(ctx, Credentials{Email: "second@example.org", Password: pw, ClientIP: "192.0.2.2"})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAdmin(ctx, root, second.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.SessionActor(ctx, other)
	wantKind(t, err, Unauthenticated)
	_, _, err = svc.SignIn(ctx, Credentials{Email: "second@example.org", Password: pw, ClientIP: "192.0.2.2"})
	wantKind(t, err, Unauthenticated)
	// The address can be given to a new admin again.
	if _, err := svc.CreateAdmin(ctx, root, "second@example.org", newPassword(), all); err != nil {
		t.Fatal(err)
	}
}
