package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
)

const restoreUsage = `usage: ownmail restore -list [flags]
       ownmail restore -snapshot <id|latest> [flags]

Restores a whole server from a backup target into a data directory
(-data; created if it does not exist). The target is described as for
"ownmail backup-target" (-target). Asks for the recovery key (or reads it
from -recovery-key-file, from ` + recoveryKeyEnv + `, or from standard input
when that is not a terminal). OwnMail must not run on that data directory.
Nothing is overwritten: what is in the way stops the restore, or is renamed
with -move-aside.

`

func runRestore(args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fl := flag.NewFlagSet("restore", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.Usage = func() { fmt.Fprint(fl.Output(), restoreUsage); fl.PrintDefaults() }
	dataDir := fl.String("data", "/data", "data directory to restore into")
	targetFile := fl.String("target", "", "settings of the target (mode 0600; default <data>/"+target.DefaultFile+"); "+target.EnvPrefix+"* variables override them")
	list := fl.Bool("list", false, "list the backups on the target and stop")
	snapshot := fl.String("snapshot", "", "the backup to restore: its id (see -list) or latest")
	keyFile := fl.String("recovery-key-file", "", "read the recovery key from this file instead of asking for it")
	noMail := fl.Bool("no-mail", false, "leave the mail data out")
	moveAside := fl.Bool("move-aside", false, "rename data that is in the way to <name>.before-restore-<UTC time> instead of stopping")
	if err := parseFlags(fl, args, lookupDataOnly); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fl.NArg() > 0 {
		return fmt.Errorf("restore: unexpected argument %q", fl.Arg(0))
	}
	if *list == (*snapshot != "") {
		fl.Usage()
		return errors.New("restore needs either -list or -snapshot")
	}
	if *targetFile == "" {
		*targetFile = filepath.Join(*dataDir, target.DefaultFile)
	}
	if !*list {
		// ownmail serve holds the lock while it runs; the socket check
		// catches one started before the lock existed. The lock is held
		// until the restore ends, so serve cannot start meanwhile.
		if serveRunning(*dataDir) {
			return fmt.Errorf("restore: ownmail serve is running on %s; stop it first", *dataDir)
		}
		// A directory that does not exist yet has no server on it; the
		// restore creates it only once it found something to restore.
		if _, err := os.Stat(*dataDir); err == nil {
			lock, err := lockDataDir(*dataDir)
			if errors.Is(err, errDataDirInUse) {
				return fmt.Errorf("restore: ownmail serve (or another restore) is running on %s; stop it first", *dataDir)
			}
			if err != nil {
				return fmt.Errorf("restore: %w", err)
			}
			defer lock.Close()
		}
	}
	cfg, err := loadTarget(*targetFile)
	if err != nil {
		return err
	}
	// Before Ctrl-C is caught below, so it still ends the program at the
	// prompt.
	key, err := readRecoveryKey(*keyFile, stdin, stderr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		// After the first Ctrl-C, a second one ends the program.
		<-ctx.Done()
		stop()
	}()
	return restore(ctx, cfg, key, *dataDir, *list, *snapshot, backup.RestoreDataOptions{NoMail: *noMail, MoveAside: *moveAside}, stdout, stderr)
}

// restore lists the backups on the target or restores one into dataDir.
func restore(ctx context.Context, cfg target.Config, key repo.RecoveryKey, dataDir string, list bool, snapshot string,
	opts backup.RestoreDataOptions, stdout, stderr io.Writer) error {
	fmt.Fprintf(stderr, "Target: %s\n", cfg)
	store, err := cfg.Open(ctx)
	if err != nil {
		return err
	}
	defer store.Close()
	r, err := repo.Open(ctx, store, key, repo.Options{})
	if err != nil {
		return err
	}
	if list {
		return listSnapshots(ctx, r, stdout, stderr)
	}
	id, err := backup.ResolveSnapshot(ctx, r, snapshot)
	if err != nil {
		return err
	}
	fmt.Fprintf(stderr, "Restoring backup %s into %s\n", cleanText(id), dataDir)
	start := time.Now()
	last := start
	opts.Progress = func(p repo.RestoreProgress) {
		if now := time.Now(); now.Sub(last) >= 2*time.Second {
			last = now
			fmt.Fprintf(stderr, "  %d files, %s\n", p.Files, byteSize(p.Bytes))
		}
	}
	rep, err := backup.RestoreDataDir(ctx, r, id, dataDir, opts)
	for _, p := range rep.Moved {
		fmt.Fprintf(stderr, "Moved aside: %s\n", cleanText(p))
	}
	for _, p := range rep.Removed {
		fmt.Fprintf(stderr, "Removed stale %s\n", cleanText(p))
	}
	if err != nil {
		if rep.Files+rep.Dirs+rep.Links > 0 {
			fmt.Fprintf(stderr, "The restore stopped after %d files; what it wrote is still there.\n", rep.Files)
		}
		return err
	}
	if len(rep.Skipped) > 0 {
		fmt.Fprintf(stderr, "Not restored: %s\n", cleanText(strings.Join(rep.Skipped, ", ")))
	}
	fmt.Fprintf(stderr, "Restored %s: %d files, %d folders, %d links, %s in %s.\n",
		strings.Join(rep.Parts, ", "), rep.Files, rep.Dirs, rep.Links, byteSize(rep.Bytes), time.Since(start).Round(time.Second))
	fmt.Fprintf(stderr, "Start OwnMail on it: ownmail serve -data %s\n", dataDir)
	return nil
}

// serveRunning reports whether ownmail serve runs on dataDir: its mail
// service answers on the admin socket.
func serveRunning(dataDir string) bool {
	c, err := net.DialTimeout("unix", filepath.Join(dataDir, runDir, adminSock), 2*time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// readRecoveryKey reads the key from file, else from recoveryKeyEnv, else
// from the terminal without echo, else the first line of stdin. Never from
// a flag: flags end up in the shell history and the process list.
func readRecoveryKey(file string, stdin io.Reader, stderr io.Writer) (repo.RecoveryKey, error) {
	var text string
	switch {
	case file == "" && os.Getenv(recoveryKeyEnv) != "":
		text = os.Getenv(recoveryKeyEnv)
	case file != "":
		f, err := os.Open(file)
		if err != nil {
			return repo.RecoveryKey{}, err
		}
		defer f.Close()
		fi, err := f.Stat()
		if err != nil {
			return repo.RecoveryKey{}, err
		}
		if !fi.Mode().IsRegular() {
			return repo.RecoveryKey{}, fmt.Errorf("restore: %s is not a file", file)
		}
		b, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
		if err != nil {
			return repo.RecoveryKey{}, err
		}
		text = string(b)
	case isTerminal(stdin):
		fmt.Fprint(stderr, "Recovery key: ")
		tty := stdin.(*os.File)
		echo := exec.Command("stty", "-echo")
		echo.Stdin = tty
		hidden := echo.Run() == nil
		echoOn := func() {
			if hidden {
				on := exec.Command("stty", "echo")
				on.Stdin = tty
				on.Run()
			}
		}
		// Ctrl-C at the prompt ends the program, with the echo back on.
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		done := make(chan struct{})
		go func() {
			select {
			case <-sig:
				echoOn()
				fmt.Fprintln(stderr)
				os.Exit(130)
			case <-done:
			}
		}()
		line, err := bufio.NewReader(io.LimitReader(tty, maxKeyFile)).ReadString('\n')
		signal.Stop(sig)
		close(done)
		echoOn()
		fmt.Fprintln(stderr)
		if err != nil && !errors.Is(err, io.EOF) {
			return repo.RecoveryKey{}, err
		}
		text = line
	default:
		line, err := bufio.NewReader(io.LimitReader(stdin, maxKeyFile)).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return repo.RecoveryKey{}, err
		}
		text = line
	}
	if strings.TrimSpace(text) == "" {
		return repo.RecoveryKey{}, errors.New("restore: no recovery key given")
	}
	return repo.ParseRecoveryKey(text)
}

func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&fs.ModeCharDevice != 0
}
