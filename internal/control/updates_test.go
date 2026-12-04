package control

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ownlabs-dev/ablage/memstore"
	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/store"
	"github.com/ownlabs-dev/ownmail/internal/updates"
)

// fakeReleases is the release list: latest and the releases by version.
type fakeReleases struct {
	mu       sync.Mutex
	latest   string
	releases map[string]updates.Release
	asked    int
}

func (f *fakeReleases) Latest(ctx context.Context) (updates.Release, error) {
	f.mu.Lock()
	f.asked++
	v := f.latest
	f.mu.Unlock()
	return f.Release(ctx, v)
}

func (f *fakeReleases) Release(_ context.Context, v string) (updates.Release, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.releases[v]
	if !ok {
		return updates.Release{}, updates.ErrNoRelease
	}
	return r, nil
}

func release(v string) updates.Release {
	return updates.Release{Version: v, Notes: "## New\n\n- feat: " + v, URL: "https://github.com/ownlabs-dev/ownmail/releases/tag/v" + v,
		Image: "ghcr.io/ownlabs-dev/ownmail@sha256:" + strings.Repeat("a", 64)}
}

type updateWorld struct {
	svc  *Service
	rels *fakeReleases
	dir  string
	now  time.Time
}

// newUpdateWorld: OwnMail version at 0.1.0 with releases 0.1.0 and 0.2.0;
// dir is the volume shared with the update container ("" for none).
func newUpdateWorld(t *testing.T, version string, withDir bool) *updateWorld {
	t.Helper()
	st, err := store.New(memstore.New())
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, panzerschrank.KeySize)
	rand.Read(key)
	box, err := panzerschrank.New(key)
	if err != nil {
		t.Fatal(err)
	}
	w := &updateWorld{rels: &fakeReleases{latest: "0.2.0", releases: map[string]updates.Release{"0.1.0": release("0.1.0"), "0.2.0": release("0.2.0")}},
		now: time.Now().UTC()} // the request file's time is the real one
	if withDir {
		w.dir = t.TempDir()
	}
	w.svc, err = New(context.Background(), Config{Store: st, Secrets: box, Resolver: noAddrs{}, Version: version, Releases: w.rels,
		UpdatesDir: w.dir, Now: func() time.Time { return w.now }, Interfaces: func() ([]netip.Addr, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// updaterAlive writes the update container's heartbeat.
func (w *updateWorld) updaterAlive(t *testing.T) {
	t.Helper()
	if err := updates.WriteFile(w.dir, updates.HeartbeatFile, updates.Heartbeat{Version: "0.1.0", At: w.now}, 0o644); err != nil {
		t.Fatal(err)
	}
}

var tokenActor = Actor{UserID: "1", Name: "root@example.org", Admin: true, Via: ViaToken}

func TestUpdatesCheck(t *testing.T) {
	ctx := context.Background()
	w := newUpdateWorld(t, "0.1.0", true)
	info, err := w.svc.Updates(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "0.1.0" || info.Development || !info.CheckEnabled || info.Latest != nil || info.Available || info.Method != UpdateContainer ||
		len(info.Methods) != 3 || info.UpdaterRunning {
		t.Fatalf("before a check: %+v", info)
	}
	if info, err = w.svc.CheckForUpdates(ctx, admin); err != nil || !info.Available || info.Latest.Version != "0.2.0" || info.CheckedAt == nil {
		t.Fatalf("after a check: %+v %v", info, err)
	}
	// A restart remembers the answer.
	again, err := New(ctx, Config{Store: w.svc.store, Secrets: w.svc.secrets, Resolver: noAddrs{}, Version: "0.1.0", Releases: w.rels,
		Interfaces: func() ([]netip.Addr, error) { return nil, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := again.Updates(ctx, admin); !info.Available || info.Latest.Version != "0.2.0" || info.CheckedAt == nil {
		t.Fatalf("after a restart: %+v", info)
	}
	// Asked again at once: the cached answer.
	w.svc.CheckForUpdates(ctx, admin)
	if w.rels.asked != 1 {
		t.Fatalf("asked %d times", w.rels.asked)
	}
	// A read-only token sees it; it cannot ask.
	ro := tokenActor
	ro.ReadOnly = true
	if _, err := w.svc.Updates(ctx, ro); err != nil {
		t.Fatal(err)
	}
	_, err = w.svc.CheckForUpdates(ctx, ro)
	wantKind(t, err, Forbidden)
	_, err = w.svc.Updates(ctx, nobody)
	wantKind(t, err, Unauthenticated)

	// Turned off: no more asking.
	off := false
	if info, err = w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{Check: &off}); err != nil || info.CheckEnabled {
		t.Fatalf("off: %+v %v", info, err)
	}
	w.now = w.now.Add(time.Hour)
	_, err = w.svc.CheckForUpdates(ctx, admin)
	wantKind(t, err, Conflict)

	// The latest release is the running one: nothing available.
	w = newUpdateWorld(t, "0.2.0", false)
	if info, _ := w.svc.CheckForUpdates(ctx, admin); info.Available || info.Latest.Version != "0.2.0" || info.Method != UpdateManual || len(info.Methods) != 2 {
		t.Fatalf("up to date: %+v", info)
	}
}

func TestUpdatesDevelopmentBuild(t *testing.T) {
	ctx := context.Background()
	for _, v := range []string{"dev", "edge-0123abc", ""} {
		w := newUpdateWorld(t, v, true)
		w.updaterAlive(t)
		info, _ := w.svc.Updates(ctx, admin)
		if !info.Development || info.Available {
			t.Fatalf("%q: %+v", v, info)
		}
		_, err := w.svc.CheckForUpdates(ctx, admin)
		wantKind(t, err, Conflict)
		_, err = w.svc.UpdateNow(ctx, admin, "0.2.0")
		wantKind(t, err, Conflict)
		if w.rels.asked != 0 {
			t.Fatalf("%q: asked the release list", v)
		}
	}
}

func TestUpdateWithContainer(t *testing.T) {
	ctx := context.Background()
	w := newUpdateWorld(t, "0.1.0", true)

	// Only a person signed in with a password.
	_, err := w.svc.UpdateNow(ctx, tokenActor, "0.2.0")
	wantKind(t, err, Forbidden)
	_, err = w.svc.UpdateNow(ctx, nobody, "0.2.0")
	wantKind(t, err, Unauthenticated)

	for v, want := range map[string]Kind{"0.1.0": Conflict, "0.0.9": Conflict, "0.3.0": NotFound, "latest": Invalid, "../x": Invalid} {
		_, err := w.svc.UpdateNow(ctx, admin, v)
		wantKind(t, err, want)
	}
	// Without the update container running.
	_, err = w.svc.UpdateNow(ctx, admin, "0.2.0")
	wantKind(t, err, Unavailable)
	if _, err := os.Stat(filepath.Join(w.dir, updates.RequestFile)); err == nil {
		t.Fatal("request written without an update container")
	}

	w.updaterAlive(t)
	info, err := w.svc.UpdateNow(ctx, admin, "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if !info.InProgress || info.Last == nil || info.Last.State != UpdateStateRequested || info.Last.Version != "0.2.0" {
		t.Fatalf("after the request: %+v", info.Last)
	}
	b, err := os.ReadFile(filepath.Join(w.dir, updates.RequestFile))
	if err != nil || string(b) != `{"version":"0.2.0"}`+"\n" {
		t.Fatalf("request %q %v", b, err)
	}
	if st, _ := os.Stat(filepath.Join(w.dir, updates.RequestFile)); st.Mode().Perm() != 0o660 {
		t.Fatalf("mode %v", st.Mode())
	}
	// A second one while it is under way.
	_, err = w.svc.UpdateNow(ctx, admin, "0.2.0")
	wantKind(t, err, Conflict)

	// The update container reports.
	os.Remove(filepath.Join(w.dir, updates.RequestFile))
	done := w.now
	updates.WriteFile(w.dir, updates.StatusFile, updates.Status{Version: "0.2.0", From: "0.1.0", State: updates.StateRolledBack,
		Message: "Version 0.2.0 did not start properly. Version 0.1.0 runs again.", StartedAt: w.now, FinishedAt: &done}, 0o644)
	info, _ = w.svc.Updates(ctx, admin)
	if info.InProgress || info.Last.State != updates.StateRolledBack || !strings.Contains(info.Last.Message, "runs again") {
		t.Fatalf("report: %+v", info.Last)
	}
	// An old heartbeat: the update container is gone.
	w.now = w.now.Add(updates.HeartbeatStale + time.Second)
	if info, _ := w.svc.Updates(ctx, admin); info.UpdaterRunning || info.UpdaterSeen == nil {
		t.Fatalf("stale heartbeat: %+v", info)
	}
	acts, _ := w.svc.Activities(ctx, admin, 10)
	if len(acts) == 0 || acts[0].Action != "update.start" || acts[0].Target != "0.2.0" {
		t.Fatalf("activity %+v", acts)
	}
}

func TestUpdateWithHook(t *testing.T) {
	ctx := context.Background()
	var mu sync.Mutex
	var got []*http.Request
	status := http.StatusOK
	hook := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.Clone(context.Background()))
		rw.WriteHeader(status)
		rw.Write([]byte("secret answer"))
	}))
	defer hook.Close()

	w := newUpdateWorld(t, "0.1.0", false)
	_, err := w.svc.UpdateNow(ctx, admin, "0.2.0")
	wantKind(t, err, Conflict) // by hand

	method := UpdateHook
	_, err = w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{Method: &method})
	wantKind(t, err, Invalid) // no address yet
	container := UpdateContainer
	_, err = w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{Method: &container})
	wantKind(t, err, Conflict) // no update container here
	for _, bad := range []string{"ftp://x", "https://user:pw@example.com/", "https:///x", "not a url", "https://example.com/#x", "javascript:alert(1)"} {
		_, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: &bad})
		wantKind(t, err, Invalid)
	}
	bad := "two words"
	_, err = w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookToken: &bad})
	wantKind(t, err, Invalid)

	url := hook.URL + "/api/v1/deploy?uuid=abc&force=false"
	b := make([]byte, 18)
	rand.Read(b)
	token := base64.RawURLEncoding.EncodeToString(b)
	// Access tokens never change it.
	_, err = w.svc.UpdateUpdateSettings(ctx, tokenActor, UpdateSettingsUpdate{HookURL: &url, HookToken: &token, Method: &method})
	wantKind(t, err, Forbidden)
	info, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: &url, HookToken: &token, Method: &method})
	if err != nil || info.Method != UpdateHook || info.HookURL != url || !info.HookToken {
		t.Fatalf("%+v %v", info, err)
	}
	// The token is stored sealed.
	m, _ := w.svc.store.Settings(ctx)
	if strings.Contains(m[keyUpdateHookToken], token) || m[keyUpdateHookToken] == "" {
		t.Fatal("token stored in the clear")
	}
	acts, _ := w.svc.Activities(ctx, admin, 10)
	for _, a := range acts {
		if strings.Contains(a.Detail, token) {
			t.Fatal("token in the activity log")
		}
		// Nor the hook's path and query, where some platforms keep a secret.
		if strings.Contains(a.Detail, "uuid=abc") {
			t.Fatalf("hook address in the activity log: %q", a.Detail)
		}
	}
	// Access tokens see only where the hook goes.
	for _, tok := range []Actor{tokenActor, {UserID: "1", Name: "root@example.org", Admin: true, Via: ViaToken, ReadOnly: true}} {
		seen, err := w.svc.Updates(ctx, tok)
		if err != nil || seen.HookURL != hook.URL || !seen.HookToken {
			t.Fatalf("token sees %q %v", seen.HookURL, err)
		}
	}
	if seen, _ := w.svc.Updates(ctx, admin); seen.HookURL != url {
		t.Fatalf("admin sees %q", seen.HookURL)
	}

	info, err = w.svc.UpdateNow(ctx, admin, "0.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Method != http.MethodPost || got[0].URL.RequestURI() != "/api/v1/deploy?uuid=abc&force=false" ||
		got[0].Header.Get("Authorization") != "Bearer "+token {
		t.Fatalf("hook call %+v", got)
	}
	if !info.InProgress || info.Last.State != UpdateStateRequested || info.Last.Method != UpdateHook {
		t.Fatalf("after the hook: %+v", info.Last)
	}
	_, err = w.svc.UpdateNow(ctx, admin, "0.2.0")
	wantKind(t, err, Conflict) // under way

	// The hook refuses: the answer's body stays out of the message.
	w.now = w.now.Add(updateUnderWay + time.Minute)
	status = http.StatusUnauthorized
	_, err = w.svc.UpdateNow(ctx, admin, "0.2.0")
	wantKind(t, err, Unavailable)
	if !strings.Contains(err.Error(), "401") || strings.Contains(err.Error(), "secret answer") || strings.Contains(err.Error(), token) {
		t.Fatalf("message %q", err)
	}
	// The address cannot go while the hook is in use; the token can.
	empty := ""
	_, err = w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: &empty})
	wantKind(t, err, Invalid)
	if info, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookToken: &empty}); err != nil || info.HookToken {
		t.Fatalf("%+v %v", info, err)
	}
	status = http.StatusOK
	w.svc.UpdateNow(ctx, admin, "0.2.0")
	if h := got[len(got)-1].Header.Get("Authorization"); h != "" {
		t.Fatalf("Authorization %q without a token", h)
	}
}

// TestUpdateHookTokenStaysWithItsSite: the saved token is never sent to
// another site than the one it was saved for.
func TestUpdateHookTokenStaysWithItsSite(t *testing.T) {
	ctx := context.Background()
	w := newUpdateWorld(t, "0.1.0", false)
	sp := func(v string) *string { return &v }
	hasToken := func() bool {
		t.Helper()
		m, err := w.svc.store.Settings(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return m[keyUpdateHookToken] != ""
	}
	if _, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: sp("https://coolify.example.com/api/v1/deploy?uuid=a"),
		HookToken: sp("tok1")}); err != nil {
		t.Fatal(err)
	}
	// Same site, another path: the token stays.
	if info, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: sp("https://coolify.example.com/api/v1/deploy?uuid=b")}); err != nil || !info.HookToken {
		t.Fatalf("same site: %+v %v", info, err)
	}
	// Another site without a token: refused, nothing changes.
	for _, other := range []string{"https://evil.example/hook", "http://coolify.example.com/api/v1/deploy?uuid=b", "https://coolify.example.com:8443/x"} {
		_, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: sp(other)})
		wantKind(t, err, Invalid)
		if !strings.Contains(err.Error(), "token") {
			t.Fatalf("message %q", err)
		}
	}
	if seen, _ := w.svc.Updates(ctx, admin); seen.HookURL != "https://coolify.example.com/api/v1/deploy?uuid=b" || !seen.HookToken {
		t.Fatalf("changed after a refusal: %+v", seen)
	}
	// With a new token, or removing it, the site may change.
	if info, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: sp("https://other.example/hook"), HookToken: sp("tok2")}); err != nil || !info.HookToken {
		t.Fatalf("new site with a token: %+v %v", info, err)
	}
	if info, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: sp("https://third.example/hook"), HookToken: sp("")}); err != nil || info.HookToken || hasToken() {
		t.Fatalf("new site, token removed: %+v %v", info, err)
	}
	// Removing the address removes the token with it.
	if _, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookToken: sp("tok3")}); err != nil || !hasToken() {
		t.Fatal(err)
	}
	if info, err := w.svc.UpdateUpdateSettings(ctx, admin, UpdateSettingsUpdate{HookURL: sp("")}); err != nil || info.HookURL != "" || info.HookToken || hasToken() {
		t.Fatalf("address removed: %+v %v", info, err)
	}
}

// TestUpdateHookDone: once the new version runs, the hook's request shows
// as done.
func TestUpdateHookDone(t *testing.T) {
	ctx := context.Background()
	w := newUpdateWorld(t, "0.2.0", false)
	w.svc.store.PutSettings(ctx, map[string]string{keyUpdateLast: `{"version":"0.2.0","from":"0.1.0","state":"requested","method":"hook","message":"x","started_at":"2026-12-01T09:00:00Z"}`})
	info, _ := w.svc.Updates(ctx, admin)
	if info.Last == nil || info.Last.State != updates.StateDone || info.InProgress {
		t.Fatalf("%+v", info.Last)
	}
}
