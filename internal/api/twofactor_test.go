package api

import (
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

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// appCode is the code an authenticator app shows for secret now.
func appCode(t *testing.T, secret string, at time.Time) string {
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

func pendingCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie+"_pending" {
			return c
		}
	}
	t.Fatal("no cookie for the waiting sign-in")
	return nil
}

// TestTwoFactor: setting it up with a session, signing in with the
// password and then a code (kept in a short-lived cookie in between), a
// backup code, access tokens untouched, and turning it off.
func TestTwoFactor(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.setUp()
	signIn := jsonOf("email", e.email, "password", e.password)

	rec := e.as("GET", "/api/session/two-factor", "")
	wantStatus(t, rec, 200, "")
	wantKeys(t, rec.Body.Bytes(), "enabled", "backup_codes_left")

	rec = e.as("POST", "/api/session/two-factor/setup", "")
	wantStatus(t, rec, 200, "")
	setup := decode[control.TwoFactorSetup](t, rec)
	if setup.Secret == "" || len(setup.QR) < 21 {
		t.Fatalf("setup %s", rec.Body)
	}
	wantStatus(t, e.as("POST", "/api/session/two-factor/enable", jsonOf("code", "000000")), 401, "wrong")
	rec = e.as("POST", "/api/session/two-factor/enable", jsonOf("code", appCode(t, setup.Secret, time.Now())))
	wantStatus(t, rec, 200, "")
	codes := decode[control.BackupCodes](t, rec).Codes
	if len(codes) != 10 {
		t.Fatalf("enable %s", rec.Body)
	}
	// The secret is never answered again.
	if body := e.as("GET", "/api/session/two-factor", "").Body.String(); strings.Contains(body, setup.Secret) || !strings.Contains(body, `"enabled":true`) {
		t.Fatalf("status %s", body)
	}
	if body := e.as("GET", "/api/session", "").Body.String(); !strings.Contains(body, `"two_factor":true`) {
		t.Fatalf("session %s", body)
	}

	// An access token keeps working without a code, but cannot touch
	// two-factor sign-in.
	rec = e.as("POST", "/api/tokens", jsonOf("name", "assistant"))
	wantStatus(t, rec, 201, "")
	var tok struct{ Token string }
	json.Unmarshal(rec.Body.Bytes(), &tok)
	bearer := map[string]string{"Authorization": "Bearer " + tok.Token}
	wantStatus(t, e.do(req{method: "GET", path: "/api/admins", headers: bearer}), 200, "")
	wantStatus(t, e.do(req{method: "POST", path: "/api/session/two-factor/disable", body: jsonOf("code", codes[0]), headers: bearer}), 403, "password")

	// The password alone: 202, no session, a cookie for the waiting
	// sign-in that the page cannot read.
	rec = e.do(req{method: "POST", path: "/api/session", body: signIn})
	wantStatus(t, rec, 202, "")
	if !strings.Contains(rec.Body.String(), `"code":"two_factor_required"`) {
		t.Fatalf("sign in %s", rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookie {
			t.Fatal("a session before the code")
		}
	}
	pending := pendingCookie(t, rec)
	if !pending.HttpOnly || pending.SameSite != http.SameSiteStrictMode || pending.MaxAge <= 0 || pending.MaxAge > 600 {
		t.Fatalf("pending cookie %+v", pending)
	}
	step := func(code string) *httptest.ResponseRecorder {
		hr := httptest.NewRequest("POST", "/api/session/two-factor", strings.NewReader(jsonOf("code", code)))
		hr.Host = "localhost"
		hr.AddCookie(&http.Cookie{Name: pending.Name, Value: pending.Value})
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, hr)
		return rec
	}
	wantStatus(t, step("123456"), 401, "wrong")
	rec = step(strings.ToUpper(codes[0]))
	wantStatus(t, rec, 200, "")
	session := sessionCookie(t, rec)
	wantStatus(t, e.do(req{method: "GET", path: "/api/settings", cookie: session}), 200, "")
	// The waiting sign-in is used up.
	wantStatus(t, step(codes[1]), 401, "took too long")
	// Without the cookie there is nothing to finish.
	wantStatus(t, e.do(req{method: "POST", path: "/api/session/two-factor", body: jsonOf("code", codes[1])}), 401, "took too long")

	// Turning it off needs a code; then the password alone signs in.
	wantStatus(t, e.as("POST", "/api/session/two-factor/disable", jsonOf("code", "")), 400, "code")
	wantStatus(t, e.as("POST", "/api/session/two-factor/disable", jsonOf("code", codes[1])), 204, "")
	wantStatus(t, e.do(req{method: "POST", path: "/api/session", body: signIn}), 200, "")
}
