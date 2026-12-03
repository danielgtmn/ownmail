package account

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/web"
)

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

// newTwoFactorEnv is newEnv with two-factor sign-in available.
func newTwoFactorEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	box, err := panzerschrank.New(panzerschrank.GenerateKey())
	if err != nil {
		t.Fatal(err)
	}
	e.h = New(Options{Backend: e.srv, Logger: e.h.log, Now: e.clk.now, TwoFactorKey: box})
	e.web = web.Handler(web.Options{Account: e.h})
	return e
}

func cookieOf(rec interface{ Result() *http.Response }, name string) (string, bool) {
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c.Value, true
		}
	}
	return "", false
}

// turnOn sets up two-factor sign-in for the session and returns the
// secret and the backup codes.
func (e *env) turnOn(cookie string) (string, []string) {
	e.t.Helper()
	rec := e.do(req{method: "POST", path: "/account/api/two-factor/setup", cookie: cookie})
	want(e.t, rec, 200, `"secret"`)
	var setup twoFactorSetupView
	if err := json.Unmarshal(rec.Body.Bytes(), &setup); err != nil {
		e.t.Fatal(err)
	}
	if !strings.Contains(setup.URI, "issuer=OwnMail") || !strings.Contains(setup.URI, ":alice@example.org?") || len(setup.QR) == 0 {
		e.t.Fatalf("setup %+v", setup)
	}
	rec = e.do(req{method: "POST", path: "/account/api/two-factor/enable", cookie: cookie, body: `{"code":"` + totp(e.t, setup.Secret, e.clk.now()) + `"}`})
	want(e.t, rec, 200, `"backup_codes"`)
	var codes backupCodesView
	if err := json.Unmarshal(rec.Body.Bytes(), &codes); err != nil {
		e.t.Fatal(err)
	}
	if len(codes.Codes) != 10 {
		e.t.Fatalf("codes %v", codes.Codes)
	}
	return setup.Secret, codes.Codes
}

// passwordStep signs in with the password and expects the code step; it
// returns the pending cookie.
func (e *env) passwordStep() string {
	e.t.Helper()
	rec := e.do(req{method: "POST", path: "/account/api/session", body: signInBody(address, password)})
	want(e.t, rec, http.StatusAccepted, `"code":"two_factor_required"`)
	if _, ok := cookieOf(rec, CookieName); ok {
		e.t.Fatal("a session cookie before the code")
	}
	pending, ok := cookieOf(rec, PendingCookieName)
	if !ok || pending == "" {
		e.t.Fatal("no pending cookie")
	}
	return pending
}

func (e *env) codeStep(pending, code string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.do(req{method: "POST", path: "/account/api/session/two-factor", body: `{"code":"` + code + `"}`,
		cookies: []*http.Cookie{{Name: PendingCookieName, Value: pending}}})
}

func TestTwoFactorSignIn(t *testing.T) {
	e := newTwoFactorEnv(t)
	cookie := e.signIn(address, password)
	rec := e.do(req{method: "GET", path: "/account/api/two-factor", cookie: cookie})
	want(t, rec, 200, `"available":true,"enabled":false`)

	secret, backups := e.turnOn(cookie)
	rec = e.do(req{method: "GET", path: "/account/api/two-factor", cookie: cookie})
	want(t, rec, 200, `"enabled":true,"backup_codes_left":10`)

	// The code from the app: once per period.
	e.clk.add(30 * time.Second)
	pending := e.passwordStep()
	want(t, e.codeStep(pending, "000000x"), http.StatusUnauthorized, `"code":"invalid_code"`)
	code := totp(t, secret, e.clk.now())
	rec2 := e.codeStep(pending, code)
	want(t, rec2, 200, `"address":"alice@example.org"`)
	session, ok := cookieOf(rec2, CookieName)
	if !ok || session == "" {
		t.Fatal("no session cookie")
	}
	if v, ok := cookieOf(rec2, PendingCookieName); !ok || v != "" {
		t.Fatal("pending cookie not cleared")
	}
	if _, st := e.me(session); st != 200 {
		t.Fatalf("me %d", st)
	}
	// The pending sign-in is used up, and so is the code.
	want(t, e.codeStep(pending, code), http.StatusUnauthorized, `"code":"sign_in_expired"`)
	want(t, e.codeStep(e.passwordStep(), code), http.StatusUnauthorized, `"code":"invalid_code"`)

	// A backup code works once.
	want(t, e.codeStep(e.passwordStep(), backups[0]), 200, `"address"`)
	want(t, e.codeStep(e.passwordStep(), backups[0]), http.StatusUnauthorized, `"code":"invalid_code"`)
	rec = e.do(req{method: "GET", path: "/account/api/two-factor", cookie: session})
	want(t, rec, 200, `"backup_codes_left":9`)

	// Without the pending cookie there is nothing to finish.
	want(t, e.do(req{method: "POST", path: "/account/api/session/two-factor", body: `{"code":"123456"}`}), http.StatusUnauthorized, `sign_in_expired`)

	// Turning it off needs a code.
	want(t, e.do(req{method: "POST", path: "/account/api/two-factor/disable", cookie: session, body: `{"code":""}`}), 400, "Enter the code")
	want(t, e.do(req{method: "POST", path: "/account/api/two-factor/disable", cookie: session, body: `{"code":"` + backups[1] + `"}`}), 204, "")
	e.signIn(address, password)

	kinds := map[string]bool{}
	evs, err := e.srv.Store().Events(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range evs {
		kinds[ev.Kind] = true
		if strings.Contains(ev.Detail, secret) {
			t.Fatal("secret in an event")
		}
	}
	if !kinds[config.EventTwoFactorOn] || !kinds[config.EventTwoFactorOff] {
		t.Fatalf("events %v", kinds)
	}
	e.logsMu.Lock()
	defer e.logsMu.Unlock()
	if strings.Contains(e.logs.String(), secret) || strings.Contains(e.logs.String(), backups[2]) {
		t.Fatal("a secret in the log")
	}
}

func TestTwoFactorTurnedOffByAdmin(t *testing.T) {
	e := newTwoFactorEnv(t)
	cookie := e.signIn(address, password)
	e.turnOn(cookie)
	if st, err := e.srv.Status(context.Background()); err != nil || !mailboxStatus(st, idAlice).TwoFactor {
		t.Fatalf("status %+v %v", st, err)
	}

	// An admin turns it off: the next push carries the time.
	e.clk.add(time.Second)
	e.cfg.Mailboxes[0].TwoFactorOffAt = e.clk.now().Unix()
	if err := e.srv.Load(context.Background(), e.cfg); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.srv.Status(context.Background()); mailboxStatus(st, idAlice).TwoFactor {
		t.Fatal("still reported on")
	}
	e.signIn(address, password)
	rec := e.do(req{method: "GET", path: "/account/api/two-factor", cookie: cookie})
	want(t, rec, 200, `"enabled":false`)

	// Turned on again afterwards, it stays on.
	e.clk.add(time.Hour)
	cookie = e.signIn(address, password)
	e.turnOn(cookie)
	e.passwordStep()
}

func TestTwoFactorUnavailableWithoutKey(t *testing.T) {
	e := newEnv(t)
	cookie := e.signIn(address, password)
	want(t, e.do(req{method: "GET", path: "/account/api/two-factor", cookie: cookie}), 200, `"available":false`)
	want(t, e.do(req{method: "POST", path: "/account/api/two-factor/setup", cookie: cookie}), 409, "can't be used")
}

func mailboxStatus(st config.Status, id string) config.MailboxStatus {
	for _, m := range st.Mailboxes {
		if m.StorageID == id {
			return m
		}
	}
	return config.MailboxStatus{}
}
