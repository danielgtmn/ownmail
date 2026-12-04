package updater

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/updates"
)

// clock is a time that moves by step every time it is read.
type clock struct {
	mu   sync.Mutex
	t    time.Time
	step time.Duration
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(c.step)
	return c.t
}

// eventually waits up to 5 seconds for cond.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestWaitHealthy(t *testing.T) {
	const id = "new"
	cases := []struct {
		name    string
		c       *Container // nil: no such container
		stable  time.Duration
		cancel  bool
		wantErr string // "" means healthy
	}{
		{name: "healthy", c: &Container{Running: true, Health: "healthy"}},
		{name: "unhealthy", c: &Container{Running: true, Health: "unhealthy"}, wantErr: "health check failed"},
		{name: "exited", c: &Container{Running: false, ExitCode: 2}, wantErr: "it stopped (exit code 2)"},
		{name: "gone", wantErr: "could not read the new container"},
		// Each read of the clock moves it by a minute: the 3 minutes are
		// over after a few rounds.
		{name: "starting for too long", c: &Container{Running: true, Health: "starting"}, wantErr: "not healthy within 3m0s"},
		// Without a health check, running for StableFor is enough.
		{name: "no health check, stable", c: &Container{Running: true}, stable: 2 * time.Minute},
		{name: "no health check, never stable", c: &Container{Running: true}, stable: time.Hour, wantErr: "not healthy within"},
		{name: "asked to stop", c: &Container{Running: true, Health: "starting"}, cancel: true, wantErr: context.Canceled.Error()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := &fakeDocker{containers: map[string]*fakeContainer{}}
			if c.c != nil {
				d.containers[id] = &fakeContainer{c: *c.c}
			}
			clk := &clock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), step: time.Minute}
			u := &Updater{Docker: d, Poll: time.Millisecond, StableFor: c.stable, Now: clk.Now}
			ctx := context.Background()
			if c.cancel {
				clk.step = 0 // the deadline never comes
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			u.defaults()
			err := u.waitHealthy(ctx, id)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("not healthy: %v", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Fatalf("got %v, want %q", err, c.wantErr)
			}
		})
	}
}

// TestWaitHealthyBecomesHealthy: starting, then healthy on a later look.
func TestWaitHealthyBecomesHealthy(t *testing.T) {
	d := &fakeDocker{containers: map[string]*fakeContainer{"new": {c: Container{Running: true, Health: "starting"}}}}
	looks := 0
	d.fail = func(call string) error {
		if call == "inspect new" {
			looks++
			if looks == 3 {
				d.containers["new"].c.Health = "healthy"
			}
		}
		return nil
	}
	u := &Updater{Docker: d, Poll: time.Millisecond}
	u.defaults()
	if err := u.waitHealthy(context.Background(), "new"); err != nil || looks != 3 {
		t.Fatalf("%v after %d looks", err, looks)
	}
}

func TestHeartbeats(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.FixedZone("x", 3600))
	u := &Updater{Dir: dir, Version: "0.4.0", Now: func() time.Time { return at }}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { u.heartbeats(ctx); close(done) }()
	var hb updates.Heartbeat
	eventually(t, "the heartbeat", func() bool { return updates.ReadFile(dir, updates.HeartbeatFile, &hb) == nil })
	if hb.Version != "0.4.0" || !hb.At.Equal(at) || hb.At.Location() != time.UTC {
		t.Errorf("heartbeat %+v", hb)
	}
	cancel()
	<-done

	// A directory that cannot be written: logged, and it still stops.
	u.Dir = filepath.Join(dir, "missing")
	ctx, cancel = context.WithCancel(context.Background())
	done = make(chan struct{})
	go func() { u.heartbeats(ctx); close(done) }()
	cancel()
	<-done
}

func TestRunRefuses(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	os.WriteFile(file, nil, 0o600)
	for _, c := range []struct {
		name, id, dir, want string
	}{
		{"bad id", "Box", t.TempDir(), "-id"},
		{"empty id", "", t.TempDir(), "-id"},
		{"no directory", "box", filepath.Join(t.TempDir(), "missing"), "not a directory"},
		{"a file", "box", file, "not a directory"},
	} {
		u := &Updater{Dir: c.dir, ID: c.id, Docker: &fakeDocker{}}
		if err := u.Run(context.Background()); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
		if _, err := os.Stat(filepath.Join(c.dir, updates.HeartbeatFile)); err == nil {
			t.Errorf("%s: started anyway", c.name)
		}
	}
}

// TestRun: an update left running is marked, the heartbeat is written, a
// request is taken and carried out, and the updater stops with ctx.
func TestRun(t *testing.T) {
	w := newWorld(t, "latest")
	updates.WriteFile(w.dir, updates.StatusFile, updates.Status{Version: "0.9.0", State: updates.StateRunning}, 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.u.Run(ctx) }()

	var st updates.Status
	eventually(t, "the interrupted update to be marked", func() bool {
		return updates.ReadFile(w.dir, updates.StatusFile, &st) == nil && st.State == updates.StateFailed
	})
	if st.Version != "0.9.0" || !strings.Contains(st.Message, "stopped during") || st.FinishedAt == nil {
		t.Fatalf("recovered %+v", st)
	}
	eventually(t, "the heartbeat", func() bool {
		var hb updates.Heartbeat
		return updates.ReadFile(w.dir, updates.HeartbeatFile, &hb) == nil && hb.Version == "0.1.0"
	})

	updates.WriteFile(w.dir, updates.RequestFile, updates.Request{Version: "0.2.0"}, 0o660)
	eventually(t, "the update", func() bool {
		return updates.ReadFile(w.dir, updates.StatusFile, &st) == nil && st.State == updates.StateDone
	})
	if st.Version != "0.2.0" || st.From != "0.1.0" {
		t.Fatalf("status %+v", st)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
	w.d.mu.Lock()
	defer w.d.mu.Unlock()
	if len(w.d.containers) != 1 {
		t.Fatalf("containers %v", w.d.calls)
	}
}

// TestUpdateDockerFails: every call to Docker that can fail does so once;
// before the old container is touched that is a plain failure, after it
// the old container comes back.
func TestUpdateDockerFails(t *testing.T) {
	newRef := repo + "@" + digestOf("0.2.0")
	oldID := strings.Repeat("a", 64)
	apiErr := &apiError{Status: 500, Message: "boom"}
	for _, c := range []struct {
		call, state, want string
	}{
		{"containers", updates.StateFailed, "Could not list the containers"},
		{"inspect " + oldID, updates.StateFailed, "Could not read the container"},
		{"image sha256:id-0.1.0", updates.StateFailed, "Could not read the container's image"},
		{"image " + newRef, updates.StateFailed, "Could not read the downloaded image"},
		{"tag " + newRef + " " + repo + ":latest", updates.StateFailed, "Could not point " + repo + ":latest at the new version"},
		{"stop " + oldID, updates.StateRolledBack, "could not stop the old container"},
		{"rename " + oldID + " ownmail-ownmail-1-before-0.2.0", updates.StateRolledBack, "could not rename the old container"},
		{"start 0000000000000000000000000000000000000000000000000000000000000001", updates.StateRolledBack, "could not start the new container"},
		{"inspect 0000000000000000000000000000000000000000000000000000000000000001", updates.StateRolledBack, "could not read the new container"},
	} {
		t.Run(c.call, func(t *testing.T) {
			w := newWorld(t, "latest")
			failed := false
			w.d.fail = func(call string) error {
				if call == c.call && !failed {
					failed = true
					return apiErr
				}
				return nil
			}
			st := w.update("0.2.0")
			if !failed {
				t.Fatalf("%q never called: %v", c.call, w.d.calls)
			}
			if st.State != c.state || !strings.Contains(st.Message, c.want) || !strings.Contains(st.Message, "boom") {
				t.Fatalf("%+v, want %s with %q\n%v", st, c.state, c.want, w.d.calls)
			}
			old := w.only()
			if old.c.ID != w.oldID || old.c.Name != "ownmail-ownmail-1" || !old.c.Running {
				t.Fatalf("old container %+v\n%v", old.c, w.d.calls)
			}
			if got := w.d.images[repo+":latest"].info.ID; got != "sha256:id-0.1.0" {
				t.Fatalf("latest points to %s", got)
			}
		})
	}
}

func TestUpdateWrongDigest(t *testing.T) {
	w := newWorld(t, "latest")
	img := w.d.pullable[repo+"@"+digestOf("0.2.0")]
	img.info.RepoDigests = []string{repo + "@sha256:" + strings.Repeat("f", 64)}
	st := w.update("0.2.0")
	if st.State != updates.StateFailed || !strings.Contains(st.Message, "The downloaded image is not") {
		t.Fatalf("%+v", st)
	}
	for _, call := range w.d.calls {
		if !strings.HasPrefix(call, "pull ") {
			t.Fatalf("changed something: %v", w.d.calls)
		}
	}
}

// TestUpdateStoppedContainer: an old container that is not running is
// replaced (Docker answers 304 to stop) and left stopped when going back.
func TestUpdateStoppedContainer(t *testing.T) {
	w := newWorld(t, "latest")
	w.d.containers[w.oldID].c.Running = false
	if st := w.update("0.2.0"); st.State != updates.StateDone {
		t.Fatalf("%+v\n%v", st, w.d.calls)
	}

	w = newWorld(t, "latest")
	w.d.containers[w.oldID].c.Running = false
	st := w.update("0.3.0")
	if st.State != updates.StateRolledBack {
		t.Fatalf("%+v\n%v", st, w.d.calls)
	}
	// Stop answered 304 and still counted as stopped: it is started again.
	if c := w.only(); c.c.ID != w.oldID || !c.c.Running {
		t.Fatalf("old container %+v", c.c)
	}
}

// TestRollbackProblems: when going back fails too, the status says so and
// names each problem.
func TestRollbackProblems(t *testing.T) {
	cases := []struct {
		name  string
		fail  func(w *world, call string) error
		wants []string
	}{
		{"rename back", func(w *world, call string) error {
			if call == "rename "+w.oldID+" ownmail-ownmail-1" {
				return errors.New("name taken")
			}
			return nil
		}, []string{"renaming the old container back: name taken"}},
		{"tag back", func(w *world, call string) error {
			if call == "tag sha256:id-0.1.0 "+repo+":latest" {
				return errors.New("no such image")
			}
			return nil
		}, []string{"pointing " + repo + ":latest back: no such image"}},
		{"start old", func(w *world, call string) error {
			if call == "start "+w.oldID {
				return errors.New("port in use")
			}
			return nil
		}, []string{"starting the old container: port in use"}},
		{"remove new", func(w *world, call string) error {
			if strings.HasPrefix(call, "remove 0") {
				return errors.New("in use")
			}
			return nil
		}, []string{"removing the new container: in use"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t, "latest")
			w.d.fail = func(call string) error { return c.fail(w, call) }
			st := w.update("0.3.0")
			if st.State != updates.StateFailed || !strings.Contains(st.Message, "going back to 0.1.0 had problems") ||
				!strings.Contains(st.Message, "health check failed") {
				t.Fatalf("%+v\n%v", st, w.d.calls)
			}
			for _, want := range c.wants {
				if !strings.Contains(st.Message, want) {
					t.Errorf("message %q lacks %q", st.Message, want)
				}
			}
		})
	}

	// A new container that is already gone is no problem.
	w := newWorld(t, "latest")
	w.d.fail = func(call string) error {
		if id, ok := strings.CutPrefix(call, "remove 0"); ok {
			delete(w.d.containers, "0"+id) // gone by itself (called under w.d.mu)
			return &apiError{Status: 404}
		}
		return nil
	}
	if st := w.update("0.3.0"); st.State != updates.StateRolledBack {
		t.Fatalf("%+v", st)
	}

	// The old container comes back but is not healthy.
	w = newWorld(t, "latest")
	w.d.images["sha256:id-0.1.0"].healthy = false
	st := w.update("0.3.0")
	if st.State != updates.StateFailed || !strings.Contains(st.Message, "the old version after going back: its health check failed") {
		t.Fatalf("%+v", st)
	}
}

// TestUpdateKeepsOldWhenRemoveFails: the update counts, the old container
// stays (renamed) for someone to remove.
func TestUpdateKeepsOldWhenRemoveFails(t *testing.T) {
	w := newWorld(t, "latest")
	w.d.fail = func(call string) error {
		if call == "remove "+w.oldID {
			return errors.New("busy")
		}
		return nil
	}
	if st := w.update("0.2.0"); st.State != updates.StateDone {
		t.Fatalf("%+v", st)
	}
	if old := w.d.containers[w.oldID]; old == nil || old.c.Name != "ownmail-ownmail-1-before-0.2.0" || old.c.Running {
		t.Fatalf("old container %+v", old)
	}
}

// TestUpdateNotCancelledMidway: once the old container is stopped, the
// updater being asked to stop does not leave things half done.
func TestUpdateNotCancelledMidway(t *testing.T) {
	w := newWorld(t, "latest")
	ctx, cancel := context.WithCancel(context.Background())
	w.d.fail = func(call string) error {
		if strings.HasPrefix(call, "stop ") {
			cancel()
		}
		return nil
	}
	st := w.u.Update(ctx, "0.2.0", func(updates.Status) {})
	if st.State != updates.StateDone {
		t.Fatalf("%+v\n%v", st, w.d.calls)
	}
}
