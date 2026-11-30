package control

import (
	"context"
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"github.com/danielgtmn/panzerschrank"
)

func TestTokens(t *testing.T) {
	ctx := context.Background()
	svc, now := authService(t)
	key := make([]byte, panzerschrank.KeySize)
	rand.Read(key)
	box, err := panzerschrank.New(key)
	if err != nil {
		t.Fatal(err)
	}
	svc.secrets = box
	_, _, secret := setUp(t, svc)
	root, err := svc.SessionActor(ctx, secret)
	if err != nil {
		t.Fatal(err)
	}

	// Validation.
	for _, c := range []struct {
		name, access string
		days         int
	}{{"", "write", 0}, {strings.Repeat("x", 65), "write", 0}, {"n", "admin", 0}, {"n", "read", -1}, {"n", "read", MaxTokenDays + 1}} {
		_, err := svc.CreateToken(ctx, root, c.name, c.access, c.days)
		wantKind(t, err, Invalid)
	}

	w, err := svc.CreateToken(ctx, root, " Assistant ", "", 30)
	if err != nil || w.Name != "Assistant" || w.Access != "write" || !strings.HasPrefix(w.Secret, TokenPrefix) || w.ExpiresAt == nil {
		t.Fatalf("create: %+v %v", w, err)
	}
	r, err := svc.CreateToken(ctx, root, "Reader", "read", 0)
	if err != nil || r.ExpiresAt != nil {
		t.Fatalf("create read: %+v %v", r, err)
	}

	// A token acts as its admin, the read token only reads.
	wa, err := svc.TokenActor(ctx, w.Secret)
	if err != nil || wa.Via != ViaToken || wa.UserID != root.UserID || wa.ReadOnly || wa.label() != "root@example.org via token Assistant" {
		t.Fatalf("write actor: %+v %v", wa, err)
	}
	ra, err := svc.TokenActor(ctx, r.Secret)
	if err != nil || !ra.ReadOnly {
		t.Fatalf("read actor: %+v %v", ra, err)
	}
	if _, err := svc.EnableMailDomain(ctx, wa, "example.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MailDomains(ctx, ra); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Settings(ctx, ra); err != nil {
		t.Fatal(err)
	}
	_, err = svc.EnableMailDomain(ctx, ra, "example.net")
	wantKind(t, err, Forbidden)
	_, err = svc.UpdateSettings(ctx, ra, SettingsUpdate{})
	wantKind(t, err, Forbidden)
	if _, err := svc.UpdateSettings(ctx, wa, SettingsUpdate{}); err != nil {
		t.Fatal(err)
	}

	// Tokens never manage tokens, admins or the password.
	_, err = svc.CreateToken(ctx, wa, "more", "write", 0)
	wantKind(t, err, Forbidden)
	_, err = svc.Tokens(ctx, wa)
	wantKind(t, err, Forbidden)
	_, err = svc.CreateAdmin(ctx, wa, "x@example.org", newPassword())
	wantKind(t, err, Forbidden)

	// The list never holds a secret and records the use.
	list, err := svc.Tokens(ctx, root)
	if err != nil || len(list) != 2 || list[0].LastUsedAt == nil {
		t.Fatalf("list: %+v %v", list, err)
	}

	// Wrong or unknown tokens.
	for _, bad := range []string{"", "op_x", TokenPrefix + "unknown", w.Secret + "x"} {
		_, err := svc.TokenActor(ctx, bad)
		wantKind(t, err, Unauthenticated)
	}

	// Expiry.
	*now = now.Add(31 * 24 * time.Hour)
	_, err = svc.TokenActor(ctx, w.Secret)
	wantKind(t, err, Unauthenticated)
	if list, _ := svc.Tokens(ctx, root); !list[0].Expired || list[1].Expired {
		t.Fatalf("expired: %+v", list)
	}

	// Revoking: it stops at once; another admin's token is not found.
	bobAdmin, err := svc.CreateAdmin(ctx, root, "bob@example.org", newPassword())
	if err != nil {
		t.Fatal(err)
	}
	other := Actor{UserID: bobAdmin.ID, Name: bobAdmin.Email, Admin: true, Via: ViaSession}
	wantKind(t, svc.DeleteToken(ctx, other, r.ID), NotFound)
	if err := svc.DeleteToken(ctx, root, r.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.TokenActor(ctx, r.Secret)
	wantKind(t, err, Unauthenticated)
	wantKind(t, svc.DeleteToken(ctx, root, r.ID), NotFound)

	// Removing the admin ends their tokens.
	bt, err := svc.CreateToken(ctx, other, "bob's", "write", 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteAdmin(ctx, root, bobAdmin.ID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.TokenActor(ctx, bt.Secret)
	wantKind(t, err, Unauthenticated)
}
