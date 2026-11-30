package webui

import (
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestHandler(t *testing.T) {
	app := fstest.MapFS{
		"index.html":       {Data: []byte("<html>mailbox</html>")},
		"admin/index.html": {Data: []byte("<html>admin</html>")},
		"assets/app.js":    {Data: []byte("js")},
	}
	h := Handler(app)
	for _, c := range []struct {
		path, want, cache string
		code              int
	}{
		{"/", "mailbox", "no-cache", 200},
		{"/settings/devices", "mailbox", "no-cache", 200},
		{"/administration", "mailbox", "no-cache", 200},
		{"/admin", "admin", "no-cache", 200},
		{"/admin/", "admin", "no-cache", 200},
		{"/admin/domains/example.com", "admin", "no-cache", 200},
		{"/admin/index.html", "admin", "no-cache", 200},
		{"/assets/app.js", "js", "immutable", 200},
		{"/assets/gone.js", "", "", 404},
		{"/api", "", "", 404},
		{"/api/x", "", "", 404},
		{"/account", "", "", 404},
		{"/account/api/x", "", "", 404},
		{"/dav/x", "", "", 404},
		{"/.well-known/x", "", "", 404},
		{"/mcp", "", "", 404},
		{"/oauth/authorize", "", "", 404},
		{"/mail/config-v1.1.xml", "", "", 404},
		{"/autodiscover/autodiscover.xml", "", "", 404},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", c.path, nil))
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) || !strings.Contains(rec.Header().Get("Cache-Control"), c.cache) {
			t.Errorf("%s: %d %q %q", c.path, rec.Code, rec.Body, rec.Header().Get("Cache-Control"))
		}
		if rec.Header().Get("Content-Security-Policy") == "" {
			t.Errorf("%s: no CSP", c.path)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/", nil))
	if rec.Code != 405 {
		t.Fatalf("POST %d", rec.Code)
	}
	if Build(app) == "" || Build(nil) != "" {
		t.Fatal("build")
	}
	// The build changes when only the administration does.
	changed := fstest.MapFS{"index.html": app["index.html"], "admin/index.html": {Data: []byte("<html>admin 2</html>")}}
	if Build(changed) == Build(app) {
		t.Fatal("build ignores the administration")
	}
}

// TestPlaceholder: without a built app, "/" says so and nothing else is
// answered.
func TestPlaceholder(t *testing.T) {
	for _, fsys := range []fs.FS{nil, fstest.MapFS{".gitkeep": {}}, fstest.MapFS{"index.html": {Data: []byte("only one")}}} {
		h := Handler(fsys)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "OwnMail is running") {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/other", nil))
		if rec.Code != 404 {
			t.Fatalf("other %d", rec.Code)
		}
	}
}
