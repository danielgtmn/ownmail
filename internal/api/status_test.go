package api

import (
	"net/http"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

func TestStatus(t *testing.T) {
	t.Parallel()
	e := newEnv(t, nil)
	e.setUp()
	wantStatus(t, e.do(req{method: "GET", path: "/api/status"}), http.StatusUnauthorized, "")
	rec := e.as("GET", "/api/status", "")
	wantStatus(t, rec, http.StatusOK, "")
	got := decode[control.Status](t, rec)
	// newEnv sets no version: a development build.
	if got.Version != "dev" || !got.Development {
		t.Fatalf("status %+v, want dev and development", got)
	}
}
