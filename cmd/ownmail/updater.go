package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/updater"
	"github.com/ownlabs-dev/ownmail/internal/updates"
)

type updaterFlags struct {
	dir, socket, id string
	healthTimeout   time.Duration
	alive           bool
}

func updaterFlagSet(f *updaterFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("updater", flag.ContinueOnError)
	fs.StringVar(&f.dir, "updates-dir", "/updates", "the volume shared with OwnMail (its -updates-dir): update requests and their status")
	fs.StringVar(&f.socket, "docker-socket", "/var/run/docker.sock", "the Docker Engine API socket")
	fs.StringVar(&f.id, "updater-id", "", "only the container labelled "+updater.Label+"=<this> is updated (lower-case letters, digits, '.', '_', '-')")
	fs.DurationVar(&f.healthTimeout, "health-timeout", 3*time.Minute, "how long a new version has to pass its health check before going back to the old one")
	fs.BoolVar(&f.alive, "alive", false, "only check that the update container runs (its sign of life is recent) and exit: the health check")
	return fs
}

// runUpdater is `ownmail updater`: the update container (see
// internal/updater and docs/Updates.md).
func runUpdater(args []string) error {
	var f updaterFlags
	fs := updaterFlagSet(&f)
	if err := parseFlags(fs, args, os.LookupEnv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("updater takes no arguments, got %q", fs.Args())
	}
	if f.alive {
		var hb updates.Heartbeat
		if err := updates.ReadFile(f.dir, updates.HeartbeatFile, &hb); err != nil {
			return err
		}
		if age := time.Since(hb.At); age > updates.HeartbeatStale {
			return fmt.Errorf("no sign of life for %s", age.Round(time.Second))
		}
		return nil
	}
	if !updater.ValidID(f.id) {
		return fmt.Errorf("-updater-id (OWNMAIL_UPDATER_ID) must be set to the value of the label %s on the container to update", updater.Label)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	u := &updater.Updater{
		Dir:           f.dir,
		ID:            f.id,
		Docker:        updater.NewEngine(f.socket),
		Releases:      updates.NewClient(),
		Repo:          updates.ImageRepo(),
		Version:       version,
		HealthTimeout: f.healthTimeout,
	}
	return u.Run(ctx)
}
