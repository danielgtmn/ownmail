package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// engineRequest is one request the fake Docker Engine received.
type engineRequest struct {
	Method      string
	Path        string // escaped, as sent
	Query       url.Values
	ContentType string
	Body        string
}

func (r engineRequest) String() string {
	return r.Method + " " + r.Path + "?" + r.Query.Encode()
}

// fakeEngine is a Docker Engine API on a unix socket: it records every
// request and answers with handle.
type fakeEngine struct {
	mu     sync.Mutex
	reqs   []engineRequest
	handle http.HandlerFunc
	socket string
}

// newFakeEngine serves handle on a unix socket and returns the real
// client (NewEngine) talking to it.
func newFakeEngine(t *testing.T, handle http.HandlerFunc) (Docker, *fakeEngine) {
	t.Helper()
	// Not t.TempDir(): macOS allows unix socket paths of about 104 bytes.
	dir, err := os.MkdirTemp("", "d")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := &fakeEngine{handle: handle, socket: filepath.Join(dir, "s")}
	l, err := net.Listen("unix", f.socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, engineRequest{Method: r.Method, Path: r.URL.EscapedPath(), Query: r.URL.Query(),
			ContentType: r.Header.Get("Content-Type"), Body: string(b)})
		f.mu.Unlock()
		f.handle(w, r)
	}))
	srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	return NewEngine(f.socket), f
}

func (f *fakeEngine) requests() []engineRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]engineRequest(nil), f.reqs...)
}

// last is the only request since the previous call to last.
func (f *fakeEngine) last(t *testing.T) engineRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reqs) != 1 {
		t.Fatalf("%d requests, want 1: %v", len(f.reqs), f.reqs)
	}
	r := f.reqs[0]
	f.reqs = nil
	return r
}

func answer(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	io.WriteString(w, body)
}

const (
	testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	testRef    = repo + "@" + testDigest
	testID     = "4f2a9c3b1d7e4f2a9c3b1d7e4f2a9c3b1d7e4f2a9c3b1d7e4f2a9c3b1d7e4f2a"
)

// checkRequest compares what was sent with what Docker should get.
func checkRequest(t *testing.T, got engineRequest, method, path string, query url.Values) {
	t.Helper()
	if query == nil {
		query = url.Values{}
	}
	if got.Method != method || got.Path != path || !reflect.DeepEqual(got.Query, query) {
		t.Errorf("sent %s, want %s %s?%s", got, method, path, query.Encode())
	}
	if got.Method != http.MethodPost || path != "/containers/create" {
		if got.Body != "" || got.ContentType != "" {
			t.Errorf("%s: body %q (%s), want none", got, got.Body, got.ContentType)
		}
	}
}

func TestEngineContainers(t *testing.T) {
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		// The second one carries another value: Docker's filter is not
		// trusted alone.
		answer(w, 200, `[{"Id":"a1","Labels":{"`+Label+`":"box"}},{"Id":"b2","Labels":{"`+Label+`":"boxer"}},{"Id":"c3","Labels":null}]`)
	})
	ids, err := d.Containers(context.Background(), Label, "box")
	if err != nil || !reflect.DeepEqual(ids, []string{"a1"}) {
		t.Fatalf("ids %v, %v", ids, err)
	}
	checkRequest(t, f.last(t), "GET", "/containers/json",
		url.Values{"all": {"1"}, "filters": {`{"label":["` + Label + `=box"]}`}})
}

func TestEngineInspect(t *testing.T) {
	healthy := `{"Id":"` + testID + `","Name":"/ownmail-ownmail-1","Image":"sha256:img",
		"Config":{"Image":"` + repo + `:latest","Labels":{"` + Label + `":"box"},"Env":["A=1"],"Future":{"x":1}},
		"State":{"Running":true,"ExitCode":0,"Health":{"Status":"healthy","Log":[]}},
		"HostConfig":{"NetworkMode":"ownmail_default","Binds":["/srv:/srv:ro"]},
		"NetworkSettings":{"Networks":{"ownmail_default":{"Aliases":["ownmail"],"IPAddress":"172.18.0.2"}}},
		"Mounts":[{"Type":"volume","Name":"data","Source":"/var/lib/docker/volumes/data/_data","Destination":"/data","RW":true}]}`
	stopped := `{"Id":"x","Name":"/old","Image":"sha256:img","Config":{},"State":{"Running":false,"ExitCode":3}}`
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, testID) {
			answer(w, 200, healthy)
			return
		}
		answer(w, 200, stopped)
	})
	c, err := d.Inspect(context.Background(), testID)
	if err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "GET", "/containers/"+testID+"/json", nil)
	if c.ID != testID || c.Name != "ownmail-ownmail-1" || c.ImageID != "sha256:img" || c.Image != repo+":latest" ||
		!c.Running || c.Health != "healthy" || c.ExitCode != 0 || c.Labels[Label] != "box" {
		t.Errorf("container %+v", c)
	}
	// Raw configuration, including fields this program does not know.
	if string(c.Config["Future"]) != `{"x":1}` || string(c.HostConfig["Binds"]) != `["/srv:/srv:ro"]` ||
		string(c.Networks["ownmail_default"]["IPAddress"]) != `"172.18.0.2"` {
		t.Errorf("raw config %s / %s / %v", c.Config, c.HostConfig, c.Networks)
	}
	if want := []Mount{{Type: "volume", Name: "data", Source: "/var/lib/docker/volumes/data/_data", Destination: "/data", RW: true}}; !reflect.DeepEqual(c.Mounts, want) {
		t.Errorf("mounts %+v", c.Mounts)
	}

	// Without a health check, stopped; an id is one path segment.
	c, err = d.Inspect(context.Background(), "a/b")
	if err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "GET", "/containers/a%2Fb/json", nil)
	if c.Running || c.Health != "" || c.ExitCode != 3 || c.Name != "old" || c.Labels != nil || c.Image != "" {
		t.Errorf("stopped container %+v", c)
	}
}

func TestEngineImage(t *testing.T) {
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		answer(w, 200, `{"Id":"sha256:new","RepoDigests":["`+testRef+`"],
			"Config":{"Labels":{"`+versionLabel+`":"0.2.0"},"Env":["PATH=/bin"],"Healthcheck":{"Test":["CMD","true"]}}}`)
	})
	img, err := d.Image(context.Background(), testRef)
	if err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "GET", "/images/"+testRef+"/json", nil)
	if img.ID != "sha256:new" || !reflect.DeepEqual(img.RepoDigests, []string{testRef}) || img.Labels[versionLabel] != "0.2.0" ||
		string(img.Config["Env"]) != `["PATH=/bin"]` || img.Config["Healthcheck"] == nil {
		t.Errorf("image %+v", img)
	}
}

func TestEnginePull(t *testing.T) {
	var stream string
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		for _, line := range strings.SplitAfter(stream, "\n") {
			io.WriteString(w, line)
			w.(http.Flusher).Flush()
		}
	})
	ctx := context.Background()

	stream = `{"status":"Pulling from ownlabs-dev/ownmail","id":"sha256"}` + "\n" +
		`{"status":"Downloading","progressDetail":{"current":1,"total":2},"id":"abc"}` + "\n" +
		"not json\n\n" +
		`{"status":"Digest: ` + testDigest + `"}` + "\n"
	if err := d.Pull(ctx, testRef); err != nil {
		t.Fatalf("pull: %v", err)
	}
	// Pulled by digest: the whole reference in fromImage, never a tag.
	checkRequest(t, f.last(t), "POST", "/images/create", url.Values{"fromImage": {testRef}})

	// Docker answers 200 and reports the failure in the stream.
	stream = `{"status":"Pulling from ownlabs-dev/ownmail"}` + "\n" +
		`{"errorDetail":{"message":"manifest unknown"},"error":"manifest unknown"}` + "\n" +
		`{"status":"never read"}` + "\n"
	err := d.Pull(ctx, testRef)
	if err == nil || !strings.Contains(err.Error(), "manifest unknown") || !strings.Contains(err.Error(), testRef) {
		t.Fatalf("error line: %v", err)
	}
	f.last(t)

	// A line longer than the scanner takes is an error, not a success.
	stream = `{"status":"` + strings.Repeat("x", 2<<20) + `"}` + "\n"
	if err := d.Pull(ctx, testRef); err == nil {
		t.Fatal("over-long line accepted")
	}
	f.last(t)
}

func TestEnginePullRefused(t *testing.T) {
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		answer(w, 404, `{"message":"pull access denied for ghcr.io/ownlabs-dev/ownmail"}`)
	})
	err := d.Pull(context.Background(), testRef)
	if !isNotFound(err) || !strings.Contains(err.Error(), "pull access denied") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("pull: %v", err)
	}
	checkRequest(t, f.last(t), "POST", "/images/create", url.Values{"fromImage": {testRef}})
}

func TestEngineChanges(t *testing.T) {
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/containers/create":
			answer(w, 201, `{"Id":"`+testID+`","Warnings":[]}`)
		default:
			w.WriteHeader(204)
		}
	})
	ctx := context.Background()

	if err := d.Tag(ctx, testRef, repo, "latest"); err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "POST", "/images/"+testRef+"/tag", url.Values{"repo": {repo}, "tag": {"latest"}})

	if err := d.Stop(ctx, "old", 40*time.Second); err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "POST", "/containers/old/stop", url.Values{"t": {"40"}})

	if err := d.Start(ctx, "new"); err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "POST", "/containers/new/start", nil)

	if err := d.Rename(ctx, "old", "ownmail-ownmail-1-before-0.2.0"); err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "POST", "/containers/old/rename", url.Values{"name": {"ownmail-ownmail-1-before-0.2.0"}})

	// Volumes are never removed with the container.
	if err := d.Remove(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	checkRequest(t, f.last(t), "DELETE", "/containers/old", url.Values{"v": {"0"}})

	body := map[string]any{
		"Image":            testRef,
		"Env":              []string{"OWNMAIL_HOSTNAME=mail.example.com"},
		"Labels":           map[string]string{Label: "box"},
		"HostConfig":       map[string]any{"RestartPolicy": json.RawMessage(`{"Name":"unless-stopped"}`)},
		"NetworkingConfig": map[string]any{"EndpointsConfig": map[string]any{"ownmail_default": map[string]any{"Aliases": []string{"ownmail"}}}},
	}
	id, err := d.Create(ctx, "ownmail-ownmail-1", body)
	if err != nil || id != testID {
		t.Fatalf("create: %q, %v", id, err)
	}
	r := f.last(t)
	checkRequest(t, r, "POST", "/containers/create", url.Values{"name": {"ownmail-ownmail-1"}})
	if r.ContentType != "application/json" {
		t.Errorf("content type %q", r.ContentType)
	}
	var got, want any
	wantJSON := `{"Image":"` + testRef + `","Env":["OWNMAIL_HOSTNAME=mail.example.com"],"Labels":{"` + Label + `":"box"},
		"HostConfig":{"RestartPolicy":{"Name":"unless-stopped"}},
		"NetworkingConfig":{"EndpointsConfig":{"ownmail_default":{"Aliases":["ownmail"]}}}}`
	if err := json.Unmarshal([]byte(r.Body), &got); err != nil {
		t.Fatalf("body %q: %v", r.Body, err)
	}
	json.Unmarshal([]byte(wantJSON), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("create body %s", r.Body)
	}
}

func TestEngineErrors(t *testing.T) {
	type call struct {
		name string
		do   func(Docker) error
	}
	ctx := context.Background()
	calls := []call{
		{"containers", func(d Docker) error { _, err := d.Containers(ctx, Label, "box"); return err }},
		{"inspect", func(d Docker) error { _, err := d.Inspect(ctx, "x"); return err }},
		{"image", func(d Docker) error { _, err := d.Image(ctx, testRef); return err }},
		{"tag", func(d Docker) error { return d.Tag(ctx, testRef, repo, "latest") }},
		{"stop", func(d Docker) error { return d.Stop(ctx, "x", time.Second) }},
		{"start", func(d Docker) error { return d.Start(ctx, "x") }},
		{"rename", func(d Docker) error { return d.Rename(ctx, "x", "y") }},
		{"remove", func(d Docker) error { return d.Remove(ctx, "x") }},
		{"create", func(d Docker) error { _, err := d.Create(ctx, "x", map[string]any{}); return err }},
		{"pull", func(d Docker) error { return d.Pull(ctx, testRef) }},
	}
	for _, c := range []struct {
		status   int
		body     string
		message  string
		notFound bool
	}{
		{404, `{"message":"No such container: x"}`, "No such container: x", true},
		{409, `{"message":"Conflict. The container name is already in use"}`, "already in use", false},
		{500, `{"message":"driver failed"}`, "driver failed", false},
		// Not JSON (a proxy in between): the status still counts.
		{502, `<html>Bad Gateway</html>`, "Docker answered 502", false},
	} {
		d, _ := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) { answer(w, c.status, c.body) })
		for _, k := range calls {
			err := k.do(d)
			var ae *apiError
			if !errors.As(err, &ae) || ae.Status != c.status {
				t.Errorf("%s on %d: %v, want the status", k.name, c.status, err)
				continue
			}
			if !strings.Contains(err.Error(), c.message) || isNotFound(err) != c.notFound || isNotModified(err) {
				t.Errorf("%s on %d: %v (not found %v)", k.name, c.status, err, isNotFound(err))
			}
		}
	}

	// 304 (already stopped, already running) is no error.
	d, _ := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(304) })
	if err := d.Stop(ctx, "x", time.Second); err != nil {
		t.Errorf("stop on 304: %v", err)
	}
	if err := d.Start(ctx, "x"); err != nil {
		t.Errorf("start on 304: %v", err)
	}

	// An answer that is not what was asked for.
	d, _ = newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) { answer(w, 200, `{"Id":`) })
	if _, err := d.Create(ctx, "x", map[string]any{}); err == nil {
		t.Error("create took a broken answer")
	}
	if _, err := d.Inspect(ctx, "x"); err == nil {
		t.Error("inspect took a broken answer")
	}

	// A body that cannot be sent is refused before anything is sent.
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) { answer(w, 201, `{"Id":"x"}`) })
	if _, err := d.Create(ctx, "x", map[string]any{"bad": make(chan int)}); err == nil {
		t.Error("create sent an unencodable body")
	}
	if n := len(f.requests()); n != 0 {
		t.Errorf("%d requests sent", n)
	}

	// No Docker at the socket.
	gone := NewEngine(filepath.Join(t.TempDir(), "missing.sock"))
	for _, k := range calls {
		if err := k.do(gone); err == nil || !strings.Contains(err.Error(), "could not reach Docker") {
			t.Errorf("%s without Docker: %v", k.name, err)
		}
	}

	// A cancelled context stops the request.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	d, _ = newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	if err := d.Start(cctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("start with a cancelled context: %v", err)
	}
	if err := d.Pull(cctx, testRef); !errors.Is(err, context.Canceled) {
		t.Errorf("pull with a cancelled context: %v", err)
	}
}

func TestErrorKinds(t *testing.T) {
	for _, c := range []struct {
		err                   error
		notFound, notModified bool
	}{
		{nil, false, false},
		{errors.New("404"), false, false},
		{&apiError{Status: 404}, true, false},
		{&apiError{Status: 304}, false, true},
		{&apiError{Status: 500}, false, false},
		{fmt.Errorf("stopping: %w", &apiError{Status: 304}), false, true},
		{fmt.Errorf("reading: %w", &apiError{Status: 404}), true, false},
	} {
		if isNotFound(c.err) != c.notFound || isNotModified(c.err) != c.notModified {
			t.Errorf("%v: not found %v, not modified %v", c.err, isNotFound(c.err), isNotModified(c.err))
		}
	}
}

// TestUpdateOverEngine runs an update against the fake engine: the
// updater's refusals reach the status with Docker's message.
func TestUpdateOverEngine(t *testing.T) {
	d, f := newFakeEngine(t, func(w http.ResponseWriter, r *http.Request) {
		answer(w, 500, `{"message":"permission denied while trying to connect"}`)
	})
	w := newWorld(t, "latest")
	w.u.Docker = d
	st := w.update("0.2.0")
	if st.State != "failed" || !strings.Contains(st.Message, "Could not list the containers") || !strings.Contains(st.Message, "permission denied") {
		t.Fatalf("%+v", st)
	}
	// Nothing but the list was asked for.
	if reqs := f.requests(); len(reqs) != 1 || reqs[0].Path != "/containers/json" {
		t.Fatalf("requests %v", reqs)
	}
}
