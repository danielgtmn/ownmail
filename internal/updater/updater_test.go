package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/updates"
)

const repo = "ghcr.io/ownlabs-dev/ownmail"

func digestOf(v string) string {
	return "sha256:" + strings.Repeat(fmt.Sprintf("%02x", len(v)+int(v[len(v)-3])), 32)
}

// fakeReleases knows releases by version.
type fakeReleases map[string]updates.Release

func (f fakeReleases) Latest(context.Context) (updates.Release, error) { return updates.Release{}, nil }
func (f fakeReleases) Release(_ context.Context, v string) (updates.Release, error) {
	r, ok := f[v]
	if !ok {
		return updates.Release{}, updates.ErrNoRelease
	}
	return r, nil
}

type fakeImage struct {
	info    ImageInfo
	healthy bool // containers from it become healthy
}

type fakeContainer struct {
	c       Container
	created map[string]any
}

// fakeDocker keeps containers and images in memory.
type fakeDocker struct {
	mu         sync.Mutex
	images     map[string]*fakeImage // by ref: id, repo@digest, repo:tag
	containers map[string]*fakeContainer
	pullable   map[string]*fakeImage // what Pull may fetch
	calls      []string
	n          int
	failCreate bool
	// fail, if set, gets every call ("stop <id>", "image <ref>", …) and
	// makes it fail with what it returns.
	fail func(call string) error
}

func (f *fakeDocker) log(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *fakeDocker) failed(format string, args ...any) error {
	if f.fail == nil {
		return nil
	}
	return f.fail(fmt.Sprintf(format, args...))
}

func (f *fakeDocker) Containers(_ context.Context, label, value string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failed("containers"); err != nil {
		return nil, err
	}
	var ids []string
	for id, c := range f.containers {
		if c.c.Labels[label] == value {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

func (f *fakeDocker) Inspect(_ context.Context, id string) (Container, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failed("inspect %s", id); err != nil {
		return Container{}, err
	}
	c, ok := f.containers[id]
	if !ok {
		return Container{}, &apiError{Status: 404, Message: "no such container"}
	}
	return c.c, nil
}

func (f *fakeDocker) Image(_ context.Context, ref string) (ImageInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.failed("image %s", ref); err != nil {
		return ImageInfo{}, err
	}
	img, ok := f.images[ref]
	if !ok {
		return ImageInfo{}, &apiError{Status: 404, Message: "no such image"}
	}
	return img.info, nil
}

func (f *fakeDocker) Pull(_ context.Context, ref string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("pull %s", ref)
	img, ok := f.pullable[ref]
	if !ok {
		return errors.New("manifest unknown")
	}
	f.images[ref] = img
	f.images[img.info.ID] = img
	return nil
}

func (f *fakeDocker) Tag(_ context.Context, ref, repo, tag string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("tag %s %s:%s", ref, repo, tag)
	if err := f.failed("tag %s %s:%s", ref, repo, tag); err != nil {
		return err
	}
	img, ok := f.images[ref]
	if !ok {
		return &apiError{Status: 404}
	}
	f.images[repo+":"+tag] = img
	return nil
}

func (f *fakeDocker) Stop(_ context.Context, id string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("stop %s", id)
	if err := f.failed("stop %s", id); err != nil {
		return err
	}
	c := f.containers[id]
	if !c.c.Running {
		return &apiError{Status: 304}
	}
	c.c.Running, c.c.Health = false, ""
	return nil
}

func (f *fakeDocker) Start(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("start %s", id)
	if err := f.failed("start %s", id); err != nil {
		return err
	}
	c := f.containers[id]
	if c.c.Running {
		return &apiError{Status: 304}
	}
	c.c.Running = true
	c.c.Health = "unhealthy"
	if f.images[c.c.ImageID].healthy {
		c.c.Health = "healthy"
	}
	return nil
}

func (f *fakeDocker) Rename(_ context.Context, id, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("rename %s %s", id, name)
	if err := f.failed("rename %s %s", id, name); err != nil {
		return err
	}
	for _, c := range f.containers {
		if c.c.Name == name {
			return &apiError{Status: 409, Message: "name in use"}
		}
	}
	f.containers[id].c.Name = name
	return nil
}

func (f *fakeDocker) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("remove %s", id)
	if err := f.failed("remove %s", id); err != nil {
		return err
	}
	delete(f.containers, id)
	return nil
}

func (f *fakeDocker) Create(_ context.Context, name string, body map[string]any) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log("create %s %s", name, body["Image"])
	if f.failCreate {
		return "", &apiError{Status: 500, Message: "boom"}
	}
	img, ok := f.images[body["Image"].(string)]
	if !ok {
		return "", &apiError{Status: 404, Message: "no such image"}
	}
	f.n++
	id := fmt.Sprintf("%064d", f.n)
	labels, _ := body["Labels"].(map[string]string)
	f.containers[id] = &fakeContainer{c: Container{ID: id, Name: name, ImageID: img.info.ID, Image: body["Image"].(string), Labels: labels}, created: body}
	return id, nil
}

type world struct {
	t       *testing.T
	d       *fakeDocker
	u       *Updater
	dir     string
	oldID   string
	reports []updates.Status
}

func image(version string, healthy bool) *fakeImage {
	d := digestOf(version)
	return &fakeImage{healthy: healthy, info: ImageInfo{
		ID: "sha256:id-" + version, RepoDigests: []string{repo + "@" + d},
		Labels: map[string]string{versionLabel: version, "org.opencontainers.image.title": "OwnMail"},
		Config: map[string]json.RawMessage{
			"Env":         json.RawMessage(`["PATH=/usr/bin","OWNMAIL_DATA=/data"]`),
			"Cmd":         json.RawMessage(`["serve"]`),
			"Healthcheck": json.RawMessage(`{"Test":["CMD","true"],"Interval":30000000000}`),
		},
	}}
}

// newWorld: one container from repo:<tag> at 0.1.0; releases 0.2.0
// (healthy) and 0.3.0 (unhealthy) exist.
func newWorld(t *testing.T, tag string) *world {
	t.Helper()
	old := image("0.1.0", true)
	d := &fakeDocker{images: map[string]*fakeImage{}, containers: map[string]*fakeContainer{}, pullable: map[string]*fakeImage{}}
	d.images[old.info.ID] = old
	d.images[repo+":"+tag] = old
	rels := fakeReleases{}
	for _, v := range []struct {
		version string
		healthy bool
	}{{"0.2.0", true}, {"0.3.0", false}, {"1.0.0", true}} {
		img := image(v.version, v.healthy)
		ref := repo + "@" + digestOf(v.version)
		d.pullable[ref] = img
		rels[v.version] = updates.Release{Version: v.version, Image: ref}
	}
	oldID := strings.Repeat("a", 64)
	d.containers[oldID] = &fakeContainer{c: Container{
		ID: oldID, Name: "ownmail-ownmail-1", ImageID: old.info.ID, Image: repo + ":" + tag, Running: true, Health: "healthy",
		Labels: map[string]string{Label: "box", versionLabel: "0.1.0", "org.opencontainers.image.title": "OwnMail",
			"com.docker.compose.service": "ownmail", composeImageLabel: old.info.ID},
		Config: map[string]json.RawMessage{
			"Image":       json.RawMessage(`"` + repo + ":" + tag + `"`),
			"Hostname":    json.RawMessage(`"` + oldID[:12] + `"`),
			"Env":         json.RawMessage(`["PATH=/usr/bin","OWNMAIL_DATA=/data","OWNMAIL_HOSTNAME=mail.example.com"]`),
			"Cmd":         json.RawMessage(`["serve"]`),
			"Healthcheck": json.RawMessage(`{"Test":["CMD","true"],"Interval":30000000000}`),
			"StopTimeout": json.RawMessage(`40`),
		},
		HostConfig: map[string]json.RawMessage{
			"NetworkMode":   json.RawMessage(`"ownmail_ownmail"`),
			"RestartPolicy": json.RawMessage(`{"Name":"unless-stopped"}`),
			"Mounts":        json.RawMessage(`[{"Type":"volume","Source":"ownmail_ownmail-data","Target":"/data"}]`),
			"PortBindings":  json.RawMessage(`{"25/tcp":[{"HostPort":"25"}]}`),
		},
		Networks: map[string]map[string]json.RawMessage{
			"ownmail_ownmail": {"Aliases": json.RawMessage(`["ownmail-ownmail-1","ownmail","` + oldID[:12] + `"]`), "IPAMConfig": json.RawMessage(`null`), "MacAddress": json.RawMessage(`"02:42:ac:11:00:02"`)},
		},
		Mounts: []Mount{
			{Type: "volume", Name: "ownmail_ownmail-data", Destination: "/data", RW: true},
			{Type: "volume", Name: "anon123", Destination: "/certs", RW: true},
		},
	}}
	w := &world{t: t, d: d, dir: t.TempDir(), oldID: oldID}
	w.u = &Updater{Dir: w.dir, ID: "box", Docker: d, Releases: rels, Repo: repo, Version: "0.1.0",
		Poll: time.Millisecond, HealthTimeout: time.Second, StableFor: time.Millisecond}
	return w
}

func (w *world) update(version string) updates.Status {
	return w.u.Update(context.Background(), version, func(s updates.Status) { w.reports = append(w.reports, s) })
}

func (w *world) only() *fakeContainer {
	w.t.Helper()
	if len(w.d.containers) != 1 {
		w.t.Fatalf("%d containers: %v", len(w.d.containers), w.d.calls)
	}
	for _, c := range w.d.containers {
		return c
	}
	return nil
}

func TestUpdate(t *testing.T) {
	w := newWorld(t, "latest")
	st := w.update("0.2.0")
	if st.State != updates.StateDone || st.From != "0.1.0" || st.Version != "0.2.0" || st.FinishedAt == nil {
		t.Fatalf("%+v\n%v", st, w.d.calls)
	}
	if len(w.reports) < 3 || w.reports[0].State != updates.StateRunning {
		t.Fatalf("reports %+v", w.reports)
	}
	c := w.only()
	if c.c.Name != "ownmail-ownmail-1" || c.c.ImageID != "sha256:id-0.2.0" || !c.c.Running || c.c.Health != "healthy" {
		t.Fatalf("new container %+v", c.c)
	}
	// The moving tag points to the new image and stays the configured one.
	if c.c.Image != repo+":latest" || w.d.images[repo+":latest"].info.ID != "sha256:id-0.2.0" {
		t.Fatalf("image %s, tag -> %s", c.c.Image, w.d.images[repo+":latest"].info.ID)
	}
	b := c.created
	labels := b["Labels"].(map[string]string)
	if labels[Label] != "box" || labels[composeImageLabel] != "sha256:id-0.2.0" || labels[versionLabel] != "" || labels["org.opencontainers.image.title"] != "" {
		t.Fatalf("labels %v", labels)
	}
	if env := b["Env"].([]string); len(env) != 1 || env[0] != "OWNMAIL_HOSTNAME=mail.example.com" {
		t.Fatalf("env %v", env)
	}
	for _, k := range []string{"Cmd", "Healthcheck", "Hostname"} {
		if _, ok := b[k]; ok {
			t.Errorf("%s copied from the old image", k)
		}
	}
	if string(b["StopTimeout"].(json.RawMessage)) != "40" {
		t.Errorf("StopTimeout lost")
	}
	host := b["HostConfig"].(map[string]any)
	if string(host["RestartPolicy"].(json.RawMessage)) != `{"Name":"unless-stopped"}` || string(host["PortBindings"].(json.RawMessage)) == "" {
		t.Errorf("host config %v", host)
	}
	mounts, _ := json.Marshal(host["Mounts"])
	if !strings.Contains(string(mounts), `"Source":"ownmail_ownmail-data","Target":"/data"`) || !strings.Contains(string(mounts), `"Source":"anon123"`) || strings.Count(string(mounts), "/data") != 1 {
		t.Errorf("mounts %s", mounts)
	}
	nets, _ := json.Marshal(b["NetworkingConfig"])
	if string(nets) != `{"EndpointsConfig":{"ownmail_ownmail":{"Aliases":["ownmail-ownmail-1","ownmail"]}}}` {
		t.Errorf("networks %s", nets)
	}
	// The same again: nothing to do.
	if st := w.update("0.2.0"); st.State != updates.StateDone || !strings.Contains(st.Message, "already runs") {
		t.Fatalf("again: %+v", st)
	}
}

func TestUpdateRollsBack(t *testing.T) {
	w := newWorld(t, "latest")
	st := w.update("0.3.0")
	if st.State != updates.StateRolledBack || !strings.Contains(st.Message, "health check failed") || !strings.Contains(st.Message, "0.1.0 runs again") {
		t.Fatalf("%+v\n%v", st, w.d.calls)
	}
	c := w.only()
	if c.c.ID != w.oldID || c.c.Name != "ownmail-ownmail-1" || !c.c.Running || c.c.Health != "healthy" {
		t.Fatalf("old container %+v", c.c)
	}
	if w.d.images[repo+":latest"].info.ID != "sha256:id-0.1.0" {
		t.Fatalf("tag not pointed back: %s", w.d.images[repo+":latest"].info.ID)
	}

	w = newWorld(t, "latest")
	w.d.failCreate = true
	if st := w.update("0.2.0"); st.State != updates.StateRolledBack || !strings.Contains(st.Message, "boom") {
		t.Fatalf("create fails: %+v", st)
	}
	if c := w.only(); c.c.ID != w.oldID || c.c.Name != "ownmail-ownmail-1" || !c.c.Running {
		t.Fatalf("old container %+v", c.c)
	}
}

func TestUpdatePinnedTag(t *testing.T) {
	// An exact version or a tag of another series does not move: the new
	// container names the digest.
	for _, c := range []struct{ tag, version string }{{"0.1.0", "0.2.0"}, {"0", "1.0.0"}, {"0.1", "0.2.0"}} {
		w := newWorld(t, c.tag)
		if st := w.update(c.version); st.State != updates.StateDone {
			t.Fatalf("%s: %+v", c.tag, st)
		}
		want := repo + "@" + digestOf(c.version)
		if got := w.only().c.Image; got != want {
			t.Errorf("%s -> %s: image %s, want %s", c.tag, c.version, got, want)
		}
		if w.d.images[repo+":"+c.tag].info.ID != "sha256:id-0.1.0" {
			t.Errorf("%s moved", c.tag)
		}
	}
	w := newWorld(t, "0")
	w.update("0.2.0")
	if got := w.only().c.Image; got != repo+":0" {
		t.Errorf("0 -> 0.2.0: image %s", got)
	}
}

func TestUpdateRefuses(t *testing.T) {
	cases := []struct {
		name, version, want string
		change              func(w *world)
	}{
		{"not a version", "latest", "not a version", nil},
		{"path", "../../x", "not a version", nil},
		{"no release", "0.9.0", "not a published release", nil},
		{"older", "0.2.0", "older than", func(w *world) {
			w.d.images[w.d.containers[w.oldID].c.ImageID].info.Labels[versionLabel] = "0.2.5"
		}},
		{"development build", "0.2.0", "development build", func(w *world) {
			w.d.images[w.d.containers[w.oldID].c.ImageID].info.Labels[versionLabel] = "edge-abc"
		}},
		{"other image", "0.2.0", "not an image of", func(w *world) { w.d.containers[w.oldID].c.Image = "ghcr.io/someone/else:latest" }},
		{"lookalike image", "0.2.0", "not an image of", func(w *world) { w.d.containers[w.oldID].c.Image = repo + "x:latest" }},
		{"no container", "0.2.0", "Found 0 containers", func(w *world) { w.d.containers[w.oldID].c.Labels[Label] = "other" }},
		{"two containers", "0.2.0", "Found 2 containers", func(w *world) {
			c := *w.d.containers[w.oldID]
			c.c.ID = "b"
			w.d.containers["b"] = &c
		}},
		{"release from elsewhere", "0.2.0", "not one of", func(w *world) {
			w.u.Releases.(fakeReleases)["0.2.0"] = updates.Release{Version: "0.2.0", Image: "ghcr.io/evil/ownmail@" + digestOf("0.2.0")}
		}},
		{"image cannot be pulled", "0.2.0", "Could not download", func(w *world) { w.d.pullable = map[string]*fakeImage{} }},
		{"image of another version", "0.2.0", "says it is version", func(w *world) {
			w.d.pullable[repo+"@"+digestOf("0.2.0")].info.Labels = map[string]string{versionLabel: "0.3.0"}
		}},
	}
	for _, c := range cases {
		w := newWorld(t, "latest")
		if c.change != nil {
			c.change(w)
		}
		st := w.update(c.version)
		if st.State != updates.StateFailed || !strings.Contains(st.Message, c.want) {
			t.Errorf("%s: %+v, want failed with %q", c.name, st, c.want)
		}
		for _, call := range w.d.calls {
			if !strings.HasPrefix(call, "pull ") {
				t.Errorf("%s: changed something: %v", c.name, w.d.calls)
				break
			}
		}
		if old := w.d.containers[w.oldID]; old == nil || !old.c.Running {
			t.Errorf("%s: old container not running", c.name)
		}
	}
}

func TestHandle(t *testing.T) {
	w := newWorld(t, "latest")
	ctx := context.Background()
	// No request: nothing happens.
	w.u.Handle(ctx)
	if _, err := os.Stat(filepath.Join(w.dir, updates.StatusFile)); err == nil {
		t.Fatal("status without request")
	}
	// A request with more than the version is refused, and taken.
	os.WriteFile(filepath.Join(w.dir, updates.RequestFile), []byte(`{"version":"0.2.0","image":"ghcr.io/evil/x"}`), 0o600)
	w.u.Handle(ctx)
	var st updates.Status
	if err := updates.ReadFile(w.dir, updates.StatusFile, &st); err != nil || st.State != updates.StateFailed {
		t.Fatalf("%+v %v", st, err)
	}
	if _, err := os.Stat(filepath.Join(w.dir, updates.RequestFile)); err == nil {
		t.Fatal("request left behind")
	}
	if len(w.d.calls) != 0 {
		t.Fatalf("acted on a bad request: %v", w.d.calls)
	}
	updates.WriteFile(w.dir, updates.RequestFile, updates.Request{Version: "0.2.0"}, 0o660)
	w.u.Handle(ctx)
	if err := updates.ReadFile(w.dir, updates.StatusFile, &st); err != nil || st.State != updates.StateDone || st.From != "0.1.0" {
		t.Fatalf("%+v %v", st, err)
	}
	// An update that was running when the updater stopped is marked.
	running := updates.Status{Version: "0.3.0", State: updates.StateRunning}
	updates.WriteFile(w.dir, updates.StatusFile, running, 0o644)
	w.u.recover()
	if err := updates.ReadFile(w.dir, updates.StatusFile, &st); err != nil || st.State != updates.StateFailed || !strings.Contains(st.Message, "stopped during") {
		t.Fatalf("recover: %+v %v", st, err)
	}
}

func TestTagFits(t *testing.T) {
	for _, c := range []struct {
		tag, version string
		want         bool
	}{
		{"latest", "3.0.0", true}, {"0", "0.2.0", true}, {"0", "1.0.0", false}, {"0.2", "0.2.5", true},
		{"0.2", "0.3.0", false}, {"1", "10.0.0", false}, {"0.1.0", "0.2.0", false}, {"edge", "0.2.0", false}, {"", "0.2.0", false},
	} {
		if got := TagFits(c.tag, c.version); got != c.want {
			t.Errorf("TagFits(%q, %q) = %v", c.tag, c.version, got)
		}
	}
	if ValidID("") || ValidID("A") || ValidID("a b") || ValidID("../x") || !ValidID("ownmail") || !ValidID("my-mail_2") {
		t.Error("ValidID")
	}
}
