package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestUpdatesAPI: the routes answer, and access tokens can read but
// neither update nor change how updates work.
func TestUpdatesAPI(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.setUp()
	rec := e.as("GET", "/api/updates", "")
	wantStatus(t, rec, http.StatusOK, "")
	wantKeys(t, rec.Body.Bytes(), "version", "development", "check_enabled", "check_locked", "checked_at", "check_error", "latest",
		"available", "method", "methods", "updater_seen", "updater_running", "hook_url", "hook_token", "last", "in_progress")
	// The test server is a development build.
	wantStatus(t, e.as("POST", "/api/updates/check", ""), http.StatusConflict, "")
	wantStatus(t, e.as("POST", "/api/updates", `{"version":"0.2.0"}`), http.StatusConflict, "This is a development build; update it by hand")
	wantStatus(t, e.as("POST", "/api/updates", `{"version":`), http.StatusBadRequest, "")
	wantStatus(t, e.as("PUT", "/api/updates/settings", `{"hook_url":"https://deploy.example.com/hook","method":"hook"}`), http.StatusOK, "")
	wantStatus(t, e.as("PUT", "/api/updates/settings", `{"method":"container"}`), http.StatusConflict, "")
	// Without the CSRF header, nothing changes.
	wantStatus(t, e.do(req{method: "POST", path: "/api/updates", body: `{"version":"0.2.0"}`, cookie: e.cookie}), http.StatusForbidden, "")

	rec = e.as("POST", "/api/tokens", jsonOf("name", "assistant"))
	var tok struct{ Token string }
	json.Unmarshal(rec.Body.Bytes(), &tok)
	bearer := func(method, path, body string) *httptest.ResponseRecorder {
		return e.do(req{method: method, path: path, body: body, headers: map[string]string{"Authorization": "Bearer " + tok.Token}})
	}
	if rec := bearer("GET", "/api/updates", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"hook_url":"https://deploy.example.com"`) {
		t.Fatalf("read with token: %d %s", rec.Code, rec.Body)
	}
	wantStatus(t, bearer("PUT", "/api/updates/settings", `{"method":"manual"}`), http.StatusForbidden, "")
	wantStatus(t, bearer("POST", "/api/updates", `{"version":"0.2.0"}`), http.StatusForbidden, "")
}
