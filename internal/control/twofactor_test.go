package control

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ablage/memstore"
	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// twoFactorService is a service with Secrets (so two-factor sign-in can be
// set up) and a clock the test moves.
func twoFactorService(t *testing.T) (*Service, *time.Time) {
	t.Helper()
	st, err := store.New(memstore.New())
	if err != nil {
		t.Fatal(err)
	}
	box, err := panzerschrank.New(panzerschrank.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	st.Now = clock
	svc, err := New(context.Background(), Config{Store: st, Secrets: box, Now: clock, Resolver: noAddrs{},
		Interfaces: func() ([]netip.Addr, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	return svc, &now
}

// totp is the code an authenticator app shows for secret at t.
func totp(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(at.Unix()/30))
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[off:off+4])&0x7fffffff)%1_000_000)
}

// turnOnTwoFactor sets two-factor sign-in up for the actor and returns the
// app secret and the backup codes.
func turnOnTwoFactor(t *testing.T, svc *Service, a Actor, now *time.Time) (string, []string) {
	t.Helper()
	ctx := context.Background()
	setup, err := svc.StartTwoFactor(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if setup.Secret == "" || !strings.HasPrefix(setup.URI, "otpauth://totp/OwnMail:") || len(setup.QR) == 0 {
		t.Fatalf("setup = %+v", setup)
	}
	codes, err := svc.EnableTwoFactor(ctx, a, totp(t, setup.Secret, *now))
	if err != nil {
		t.Fatal(err)
	}
	if len(codes.Codes) != 10 {
		t.Fatalf("backup codes = %v", codes.Codes)
	}
	// The next code from the app is a new one.
	*now = now.Add(30 * time.Second)
	return setup.Secret, codes.Codes
}

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	if got := CodeOf(err); got != code {
		t.Fatalf("code = %q, want %q (err: %v)", got, code, err)
	}
}

func TestTwoFactorSignIn(t *testing.T) {
	ctx := context.Background()
	svc, now := twoFactorService(t)
	_, pw, first := setUp(t, svc)
	a, err := svc.SessionActor(ctx, first)
	if err != nil {
		t.Fatal(err)
	}
	creds := Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.2"}

	st, err := svc.TwoFactorStatus(ctx, a)
	if err != nil || st.Enabled {
		t.Fatalf("status before: %+v %v", st, err)
	}
	// Turning it on needs the right code from the app.
	setup, err := svc.StartTwoFactor(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.EnableTwoFactor(ctx, a, "000000")
	wantCode(t, err, CodeInvalidCode)
	_, err = svc.EnableTwoFactor(ctx, a, "")
	wantKind(t, err, Invalid)
	if _, err := svc.EnableTwoFactor(ctx, a, totp(t, setup.Secret, *now)); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(30 * time.Second)
	if me, _ := svc.Me(ctx, a); !me.TwoFactor {
		t.Fatal("Me does not say two-factor sign-in is on")
	}
	secret := setup.Secret

	// The password alone no longer signs in.
	_, session, err := svc.SignIn(ctx, creds)
	var step *TwoFactorRequired
	if !errors.As(err, &step) || step.Pending == "" || session != "" {
		t.Fatalf("sign in with the password alone: %q %v", session, err)
	}
	// A wrong code does not; the right one does, once.
	_, _, err = svc.SignInTwoFactor(ctx, step.Pending, "123456", creds)
	wantCode(t, err, CodeInvalidCode)
	ad, session, err := svc.SignInTwoFactor(ctx, step.Pending, totp(t, secret, *now), creds)
	if err != nil || session == "" || !ad.TwoFactor {
		t.Fatalf("sign in with a code: %+v %v", ad, err)
	}
	if _, err := svc.SessionActor(ctx, session); err != nil {
		t.Fatal(err)
	}
	_, _, err = svc.SignInTwoFactor(ctx, step.Pending, totp(t, secret, now.Add(30*time.Second)), creds)
	wantCode(t, err, CodeSignInExpired)
	_, _, err = svc.SignInTwoFactor(ctx, "", "123456", creds)
	wantCode(t, err, CodeSignInExpired)

	// Too long between the password and the code.
	_, _, err = svc.SignIn(ctx, creds)
	if !errors.As(err, &step) {
		t.Fatal(err)
	}
	*now = now.Add(10 * time.Minute)
	_, _, err = svc.SignInTwoFactor(ctx, step.Pending, totp(t, secret, *now), creds)
	wantCode(t, err, CodeSignInExpired)

	// A wrong password still is one.
	_, _, err = svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw + "x", ClientIP: "192.0.2.2"})
	wantKind(t, err, Unauthenticated)
	if errors.As(err, &step) {
		t.Fatal("a wrong password asked for a code")
	}
}

func TestTwoFactorBackupCodesAndOff(t *testing.T) {
	ctx := context.Background()
	svc, now := twoFactorService(t)
	_, pw, first := setUp(t, svc)
	a, _ := svc.SessionActor(ctx, first)
	secret, codes := turnOnTwoFactor(t, svc, a, now)
	creds := Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.2"}

	// A backup code signs in once.
	var step *TwoFactorRequired
	_, _, err := svc.SignIn(ctx, creds)
	if !errors.As(err, &step) {
		t.Fatal(err)
	}
	if _, _, err := svc.SignInTwoFactor(ctx, step.Pending, strings.ToUpper(codes[0]), creds); err != nil {
		t.Fatalf("backup code: %v", err)
	}
	_, _, err = svc.SignIn(ctx, creds)
	if !errors.As(err, &step) {
		t.Fatal(err)
	}
	_, _, err = svc.SignInTwoFactor(ctx, step.Pending, codes[0], creds)
	wantCode(t, err, CodeInvalidCode)
	if st, _ := svc.TwoFactorStatus(ctx, a); st.BackupCodesLeft != 9 {
		t.Fatalf("backup codes left = %d", st.BackupCodesLeft)
	}

	// New backup codes replace the old ones.
	fresh, err := svc.NewBackupCodes(ctx, a, codes[1])
	if err != nil || len(fresh.Codes) != 10 {
		t.Fatalf("new backup codes: %v", err)
	}
	_, err = svc.NewBackupCodes(ctx, a, codes[2])
	wantCode(t, err, CodeInvalidCode)

	// Turning it off needs a code too.
	wantKind(t, svc.DisableTwoFactor(ctx, a, ""), Invalid)
	if err := svc.DisableTwoFactor(ctx, a, totp(t, secret, *now)); err != nil {
		t.Fatal(err)
	}
	if _, session, err := svc.SignIn(ctx, creds); err != nil || session == "" {
		t.Fatalf("password alone after turning off: %v", err)
	}
	wantKind(t, svc.DisableTwoFactor(ctx, a, "123456"), Conflict)
}

func TestTwoFactorNeedsPasswordSession(t *testing.T) {
	ctx := context.Background()
	svc, now := twoFactorService(t)
	_, _, first := setUp(t, svc)
	a, _ := svc.SessionActor(ctx, first)
	_, codes := turnOnTwoFactor(t, svc, a, now)

	// An access token of the admin acts without a code, but never changes
	// two-factor sign-in.
	tok := a
	tok.Via = ViaToken
	_, err := svc.TwoFactorStatus(ctx, tok)
	wantKind(t, err, Forbidden)
	_, err = svc.StartTwoFactor(ctx, tok)
	wantKind(t, err, Forbidden)
	_, err = svc.EnableTwoFactor(ctx, tok, "123456")
	wantKind(t, err, Forbidden)
	wantKind(t, svc.DisableTwoFactor(ctx, tok, codes[0]), Forbidden)
	_, err = svc.NewBackupCodes(ctx, tok, codes[0])
	wantKind(t, err, Forbidden)
	_, err = svc.StartTwoFactor(ctx, nobody)
	wantKind(t, err, Unauthenticated)
	if _, err := svc.Admins(ctx, tok); err != nil {
		t.Fatalf("token reading admins: %v", err)
	}
	// Set up already: starting again is refused.
	_, err = svc.StartTwoFactor(ctx, a)
	wantKind(t, err, Conflict)
}

func TestResetPasswordTurnsTwoFactorOff(t *testing.T) {
	ctx := context.Background()
	svc, now := twoFactorService(t)
	_, _, first := setUp(t, svc)
	a, _ := svc.SessionActor(ctx, first)
	turnOnTwoFactor(t, svc, a, now)

	pw := NewPassword()
	if err := svc.ResetAdminPassword(ctx, "root@example.org", pw); err != nil {
		t.Fatal(err)
	}
	if _, session, err := svc.SignIn(ctx, Credentials{Email: "root@example.org", Password: pw, ClientIP: "192.0.2.2"}); err != nil || session == "" {
		t.Fatalf("sign in after the reset: %v", err)
	}
	list, err := svc.store.Activities(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, e := range list {
		if e.Action == "admin.password-reset" && strings.Contains(e.Detail, "two-factor sign-in turned off") {
			found = true
		}
	}
	if !found {
		t.Fatalf("activity log: %+v", list)
	}
}

// The command line has no secret.key: it can turn two-factor sign-in off,
// never set it up.
func TestTwoFactorWithoutSecrets(t *testing.T) {
	ctx := context.Background()
	svc, _ := authService(t)
	_, _, first := setUp(t, svc)
	a, _ := svc.SessionActor(ctx, first)
	_, err := svc.StartTwoFactor(ctx, a)
	wantKind(t, err, Unavailable)
}
