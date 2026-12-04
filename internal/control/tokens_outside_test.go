package control

import (
	"context"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// tokenActors: the mail world's admin of the whole server signed in, and
// actors of a new write token that may not forward outside (the default)
// and of one that may.
func tokenActors(t *testing.T, w *mailWorld) (session, inside, outside Actor) {
	t.Helper()
	ctx := context.Background()
	v, err := w.svc.CreateAdmin(ctx, admin, "ops@example.org", newPassword(), all)
	if err != nil {
		t.Fatal(err)
	}
	ad, err := w.svc.store.Admin(ctx, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if session, err = w.svc.adminActor(ctx, ad, ViaSession); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		allow bool
		into  *Actor
	}{{false, &inside}, {true, &outside}} {
		tok, err := w.svc.CreateToken(ctx, session, "t", "write", 0, TokenOptions{MayForwardOutside: c.allow})
		if err != nil {
			t.Fatal(err)
		}
		if tok.MayForwardOutside != c.allow {
			t.Fatalf("view %+v", tok)
		}
		if *c.into, err = w.svc.TokenActor(ctx, tok.Secret); err != nil {
			t.Fatal(err)
		}
	}
	return session, inside, outside
}

// TestTokenForwardsOnlyInside: a write token made without the choice may
// not point aliases or a mailbox's forwarding at outside addresses; what
// is there already may stay; a token made with it, and a password
// session, may.
func TestTokenForwardsOnlyInside(t *testing.T) {
	ctx := context.Background()
	w := newMailWorld(t)
	session, inside, outside := tokenActors(t, w)
	const ours, theirs = "info@bobsite.example.com", "someone@example.net"

	// Aliases.
	if _, err := w.svc.CreateMailAlias(ctx, inside, "rootsite.example.com", "team", []string{ours, theirs}); KindOf(err) != Forbidden ||
		!strings.Contains(err.Error(), theirs) || strings.Contains(err.Error(), ours) {
		t.Fatalf("outside alias with the restricted token: %v", err)
	}
	if _, err := w.svc.CreateMailAlias(ctx, inside, "rootsite.example.com", "team", []string{ours}); err != nil {
		t.Fatalf("inside alias: %v", err)
	}
	if _, err := w.svc.CreateMailAlias(ctx, outside, "rootsite.example.com", "relay", []string{theirs}); err != nil {
		t.Fatalf("outside alias with a token that may: %v", err)
	}
	al, err := w.svc.CreateMailAlias(ctx, session, "rootsite.example.com", "partner", []string{theirs})
	if err != nil {
		t.Fatalf("outside alias signed in: %v", err)
	}
	// The restricted token may rename it and keep its outside target, but
	// not add another.
	if _, err := w.svc.UpdateMailAlias(ctx, inside, al.ID, "partners", []string{theirs, ours}); err != nil {
		t.Fatalf("keeping the outside target: %v", err)
	}
	if _, err := w.svc.UpdateMailAlias(ctx, inside, al.ID, "partners", []string{theirs, "new@example.net"}); KindOf(err) != Forbidden {
		t.Fatalf("adding an outside target: %v", err)
	}

	// A mailbox's forwarding.
	if _, err := w.svc.SetMailboxForwarding(ctx, inside, w.bobBox, ForwardingInput{Enabled: true, To: theirs}); KindOf(err) != Forbidden {
		t.Fatalf("outside forwarding with the restricted token: %v", err)
	}
	if _, err := w.svc.SetMailboxForwarding(ctx, inside, w.bobBox, ForwardingInput{Enabled: true, To: "root@rootsite.example.com"}); err != nil {
		t.Fatalf("inside forwarding: %v", err)
	}
	if _, err := w.svc.SetMailboxForwarding(ctx, outside, w.bobBox, ForwardingInput{Enabled: true, To: theirs}); err != nil {
		t.Fatalf("outside forwarding with a token that may: %v", err)
	}
	// On already to that address: the restricted token may keep it (with
	// another choice of keeping a copy) and turn it off.
	if _, err := w.svc.SetMailboxForwarding(ctx, inside, w.bobBox, ForwardingInput{Enabled: true, To: theirs, KeepCopy: true}); err != nil {
		t.Fatalf("keeping the forwarding: %v", err)
	}
	if _, err := w.svc.SetMailboxForwarding(ctx, inside, w.bobBox, ForwardingInput{}); err != nil {
		t.Fatalf("turning it off: %v", err)
	}

	// Only a write token can be allowed.
	if _, err := w.svc.CreateToken(ctx, session, "r", "read", 0, TokenOptions{MayForwardOutside: true}); KindOf(err) != Invalid {
		t.Fatalf("read token allowed outside: %v", err)
	}
}

// TestTokensFromBeforeMayForwardOutside: a token stored before the choice
// existed keeps what it could do.
func TestTokensFromBeforeMayForwardOutside(t *testing.T) {
	ctx := context.Background()
	w := newMailWorld(t)
	session, _, _ := tokenActors(t, w)
	secret := TokenPrefix + randomString(32)
	if _, err := w.svc.store.CreateAdminToken(ctx, store.AdminToken{AdminID: session.UserID, Name: "old", Hash: sha256Hex(secret), Access: "write"}); err != nil {
		t.Fatal(err)
	}
	list, err := w.svc.Tokens(ctx, session)
	if err != nil {
		t.Fatal(err)
	}
	for _, tok := range list {
		if tok.Name == "old" && !tok.MayForwardOutside {
			t.Fatalf("old token view %+v", tok)
		}
	}
	old, err := w.svc.TokenActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CreateMailAlias(ctx, old, "rootsite.example.com", "relay", []string{"someone@example.net"}); err != nil {
		t.Fatalf("old token: %v", err)
	}
}
