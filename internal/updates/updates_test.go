package updates

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const repo = "ghcr.io/ownlabs-dev/ownmail"

var digest = "sha256:" + strings.Repeat("ab", 32)

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.1.0", "0.1.0", 0}, {"0.1.0", "0.2.0", -1}, {"0.10.0", "0.9.9", 1}, {"1.0.0", "0.99.99", 1},
		{"0.1.1", "0.1.0", 1}, {"dev", "0.1.0", -1}, {"0.1.0", "edge-abc", 1}, {"dev", "edge", 0},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestImageIn(t *testing.T) {
	line := "Image: " + repo + "@" + digest
	for _, c := range []struct {
		name, notes, want, err string
	}{
		{"one", "## New\n\n- feat: x\n\n" + line + "\n", repo + "@" + digest, ""},
		{"crlf", "a\r\n" + line + "\r\nb", repo + "@" + digest, ""},
		{"twice same", line + "\n" + line, repo + "@" + digest, ""},
		{"none", "no image here", "", "names no image"},
		{"tag not digest", "Image: " + repo + ":0.1.0", "", "names no image"},
		{"short digest", "Image: " + repo + "@sha256:abcd", "", "names no image"},
		{"upper hex", "Image: " + repo + "@sha256:" + strings.Repeat("AB", 32), "", "names no image"},
		{"other repo", "Image: ghcr.io/someone/ownmail@" + digest, "", "not " + repo},
		{"lookalike repo", "Image: " + repo + "x@" + digest, "", "not " + repo},
		{"inline only", "see Image: " + repo + "@" + digest, "", "names no image"},
		{"two digests", line + "\nImage: " + repo + "@sha256:" + strings.Repeat("cd", 32), "", "more than one"},
	} {
		got, err := ImageIn(c.notes, repo)
		if c.err != "" {
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Errorf("%s: err %v, want %q", c.name, err, c.err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: %q %v, want %q", c.name, got, err, c.want)
		}
	}
}

// fakeAPI answers like GitHub's releases API for the given releases by tag.
func fakeAPI(t *testing.T, latest string, releases map[string]apiRelease, seen *http.Header) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = r.Header.Clone()
		}
		tag := strings.TrimPrefix(r.URL.Path, "/releases/tags/")
		if r.URL.Path == "/releases/latest" {
			tag = latest
		}
		rel, ok := releases[tag]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(rel)
	}))
	t.Cleanup(srv.Close)
	c := NewClient()
	c.api = srv.URL + "/releases"
	return c
}

func TestClient(t *testing.T) {
	body := "## New\n\n- feat: a\n\nImage: " + repo + "@" + digest + "\n"
	published := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	var seen http.Header
	c := fakeAPI(t, "v0.2.0", map[string]apiRelease{
		"v0.2.0":    {TagName: "v0.2.0", Body: body, PublishedAt: published},
		"v0.3.0":    {TagName: "v0.3.0", Body: body, Draft: true},
		"v0.4.0":    {TagName: "v0.4.0", Body: body, Prerelease: true},
		"v0.5.0":    {TagName: "v0.5.0", Body: "no image"},
		"v0.6.0":    {TagName: "v0.7.0", Body: body},
		"v0.8.0":    {TagName: "0.8.0", Body: body},
		"v0.9.0":    {TagName: "v0.9.0", Body: strings.Repeat("x", MaxNotes+10) + "\nImage: " + repo + "@" + digest},
		"v0.1.0-rc": {TagName: "v0.1.0-rc", Body: body},
	}, &seen)
	ctx := context.Background()
	r, err := c.Latest(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if r.Version != "0.2.0" || r.Image != repo+"@"+digest || !r.PublishedAt.Equal(published) ||
		r.URL != "https://github.com/ownlabs-dev/ownmail/releases/tag/v0.2.0" || r.Notes != body {
		t.Fatalf("latest %+v", r)
	}
	// Nothing about the server goes along.
	if ua := seen.Get("User-Agent"); ua != userAgent {
		t.Fatalf("User-Agent %q", ua)
	}
	for k := range seen {
		switch k {
		case "Accept", "X-Github-Api-Version", "User-Agent", "Accept-Encoding":
		default:
			t.Errorf("unexpected header %s: %q", k, seen.Get(k))
		}
	}
	if r, err := c.Release(ctx, "0.2.0"); err != nil || r.Version != "0.2.0" {
		t.Fatalf("release 0.2.0: %+v %v", r, err)
	}
	for v, want := range map[string]string{
		"0.3.0": "no such release", "0.4.0": "no such release", "0.5.0": "names no image",
		"0.6.0": "asked for release 0.6.0", "0.8.0": "no version like", "1.0.0": "no such release",
		"0.1.0-rc": "not a version", "../x": "not a version",
	} {
		if _, err := c.Release(ctx, v); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("release %s: %v, want %q", v, err, want)
		}
	}
	if _, err := c.Release(ctx, "1.0.0"); !errors.Is(err, ErrNoRelease) {
		t.Errorf("missing release: %v", err)
	}
	if r, err := c.Release(ctx, "0.9.0"); err != nil || len(r.Notes) != MaxNotes {
		t.Errorf("long notes: %d %v", len(r.Notes), err)
	}
}

func TestFiles(t *testing.T) {
	dir := t.TempDir()
	if err := WriteFile(dir, RequestFile, Request{Version: "0.2.0"}, 0o660); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, RequestFile))
	if err != nil || st.Mode().Perm() != 0o660 {
		t.Fatalf("mode %v %v", st.Mode(), err)
	}
	var r Request
	if err := ReadFile(dir, RequestFile, &r); err != nil || r.Version != "0.2.0" {
		t.Fatalf("%+v %v", r, err)
	}
	for name, content := range map[string]string{
		"unknown": `{"version":"0.2.0","image":"evil"}`,
		"two":     `{"version":"0.2.0"}{"version":"0.3.0"}`,
		"big":     `{"version":"` + strings.Repeat("1", maxFile) + `"}`,
		"broken":  `{"version":`,
	} {
		os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600)
		if err := ReadFile(dir, name, &r); err == nil {
			t.Errorf("%s: read", name)
		}
	}
	if err := ReadFile(dir, "missing", &r); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
	// Outside the directory and pipes are refused without hanging.
	os.Symlink("/etc/hosts", filepath.Join(dir, "link"))
	if err := ReadFile(dir, "link", &r); err == nil {
		t.Error("symlink out of the directory read")
	}
	if err := syscall.Mkfifo(filepath.Join(dir, "fifo"), 0o600); err == nil {
		if err := ReadFile(dir, "fifo", &r); err == nil || !strings.Contains(err.Error(), "not a file") {
			t.Errorf("fifo: %v", err)
		}
	}
	// A pipe left where the file is written first does not block the write.
	if err := syscall.Mkfifo(filepath.Join(dir, "."+StatusFile+".tmp"), 0o600); err == nil {
		if err := WriteFile(dir, StatusFile, Request{Version: "0.2.0"}, 0o640); err != nil {
			t.Fatalf("write over a pipe: %v", err)
		}
	}
	if err := RemoveFile(dir, RequestFile); err != nil {
		t.Fatal(err)
	}
	if err := RemoveFile(dir, RequestFile); err != nil {
		t.Fatalf("removing twice: %v", err)
	}
}
