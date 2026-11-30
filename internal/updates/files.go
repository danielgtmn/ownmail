package updates

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
	"time"
)

// The volume OwnMail and its update container share (/updates in the
// image; directory mode 2770, group 0, so OwnMail's user and the update
// container's root both reach it without extra capabilities):
//
//	request.json   OwnMail writes {"version":"X.Y.Z"}; the update container
//	               takes it (removes it) and acts on it
//	status.json    the update container's report on the last request
//	updater.json   the update container's sign of life, rewritten every
//	               HeartbeatEvery
const (
	RequestFile   = "request.json"
	StatusFile    = "status.json"
	HeartbeatFile = "updater.json"

	// HeartbeatEvery is how often the update container writes
	// HeartbeatFile; OwnMail takes it as gone after HeartbeatStale.
	HeartbeatEvery = 20 * time.Second
	HeartbeatStale = 2 * time.Minute

	maxFile = 64 << 10
)

// Request asks the update container to move to a version. Exactly this
// shape; anything else is refused.
type Request struct {
	Version string `json:"version"`
}

// States of an update in status.json.
const (
	StateRunning    = "running"     // pulling, replacing, waiting for the health check
	StateDone       = "done"        // the new version runs and is healthy
	StateFailed     = "failed"      // nothing was changed (e.g. the release or image was refused)
	StateRolledBack = "rolled_back" // the new version was not healthy; the old one runs again
)

// Status is the update container's report on the last request.
type Status struct {
	Version    string     `json:"version"`
	From       string     `json:"from,omitempty"`
	State      string     `json:"state"`
	Message    string     `json:"message"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// Heartbeat is the update container's sign of life.
type Heartbeat struct {
	Version string    `json:"version"`
	At      time.Time `json:"at"`
}

// WriteFile writes v as JSON to name in dir, atomically (a temporary file
// renamed over it), with the given mode.
func WriteFile(dir, name string, v any, mode fs.FileMode) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := "." + name + ".tmp"
	// Whatever is left at tmp (the other side may have put a named pipe
	// there, which would block the open) is removed; the new file is ours.
	if err := root.Remove(tmp); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(b, '\n')); err != nil {
		f.Close()
		return err
	}
	// The mode is set again: the umask may have taken bits away.
	if err := f.Chmod(mode); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return root.Rename(tmp, name)
}

// ReadFile reads name in dir as JSON into v, strictly: unknown fields,
// trailing data and files over 64 KiB are refused. A missing file is
// fs.ErrNotExist.
func ReadFile(dir, name string, v any) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	// Non-blocking, so a named pipe put there cannot hang the reader; it
	// is refused below as not a regular file.
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil {
		return err
	} else if !st.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil {
		return err
	}
	if len(b) > maxFile {
		return fmt.Errorf("%s is larger than %d bytes", name, maxFile)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if dec.More() {
		return fmt.Errorf("%s: more than one value", name)
	}
	return nil
}

// RemoveFile removes name in dir; a missing file is no error.
func RemoveFile(dir, name string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
