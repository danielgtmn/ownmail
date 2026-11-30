package main

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
)

// prepareDataDir creates the data directory and OwnMail's directories in
// it. Those OwnMail owns are made 0700: the admin socket in run/ gives full
// control over the mail service, tls/ holds private keys. The data
// directory itself may be a volume someone else created (a container
// platform mounting it as root, with OwnMail's user allowed to write): it
// is tightened only when OwnMail's user owns it, else a warning says so.
func prepareDataDir(data string) error {
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	if err := tighten(data, false); err != nil {
		return err
	}
	for _, sub := range []string{runDir, tlsDir, mailDir} {
		d := filepath.Join(data, sub)
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
		if err := tighten(d, true); err != nil {
			return err
		}
	}
	return nil
}

// tighten makes dir 0700 if the current user owns it. A directory owned by
// someone else that others may enter is an error when strict, else a
// warning.
func tighten(dir string, strict bool) error {
	fi, err := os.Stat(dir)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) == os.Getuid() {
		if fi.Mode().Perm() != 0o700 {
			return os.Chmod(dir, 0o700)
		}
		return nil
	}
	if fi.Mode().Perm()&0o077 == 0 {
		return nil
	}
	if strict {
		return fmt.Errorf("%s belongs to another user and others may enter it (%v); make it owned by the user OwnMail runs as, or remove it", dir, fi.Mode().Perm())
	}
	slog.Warn("the data directory belongs to another user and others may enter it; OwnMail keeps its own files in it private, but consider making it owned by the user OwnMail runs as with mode 0700",
		"dir", dir, "mode", fs.FileMode(fi.Mode().Perm()).String())
	return nil
}

// lockFile is held (flock) by ownmail serve, and by ownmail restore while
// it writes, so neither starts on a data directory the other uses. The
// lock goes with the process: a crash leaves no stale lock.
const lockFile = "ownmail.lock"

// errDataDirInUse: another process holds the data directory's lock.
var errDataDirInUse = errors.New("another OwnMail process uses this data directory")

// lockDataDir takes the lock of the data directory, which must exist. The
// file stays open (and locked) until the process ends or it is closed.
func lockDataDir(data string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(data, lockFile), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errDataDirInUse
		}
		return nil, fmt.Errorf("lock %s: %w", data, err)
	}
	return f, nil
}
