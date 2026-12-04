package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Backups to a target (S3, SFTP, a local directory) from the command line:
//
//	ownmail backup-target init|run|list|prune|check|forget [flags]
//
// Everything happens in this process, as the user running it: it reads the
// data directory and talks to the target. The settings come from a JSON
// file (target.Load) and OWNMAIL_BACKUP_* variables; the recovery key is
// kept in <data>/backup-target.key, sealed with <data>/secret.key.

const (
	// recoveryKeyFile holds the recovery key in the data directory, sealed
	// with secret.key, so later runs can open the target.
	recoveryKeyFile = "backup-target.key"
	// recoveryKeyPurpose seals that file; part of the stored format (a name
	// kept from an earlier version), never change it.
	recoveryKeyPurpose = "ownpanel/backup-target/recovery-key"
	// recoveryKeyEnv, if set, gives the recovery key instead of the file.
	recoveryKeyEnv = "OWNMAIL_BACKUP_RECOVERY_KEY"
	// backupCacheDir is the local cache in the data directory (see
	// repo.Options.CacheDir). Backups never hold it: they hold named
	// parts only.
	backupCacheDir = "backup-cache"
	// maxKeyFile bounds what is read of a key file.
	maxKeyFile = 4 << 10
)

const backupTargetUsage = `usage: ownmail backup-target <command> [flags]

commands:
  init    set up an empty target and print its recovery key (once)
  run     back up this server to the target
  list    list the backups on the target
  prune   remove old backups by a retention rule
  check   check that every backup on the target is complete
  forget  remove one backup that cannot be read any more (its id as argument)

The target's settings are a JSON file (-target, default
<data>/backup-target.json, mode 0600); OWNMAIL_BACKUP_* variables override
them. Run "ownmail backup-target <command> -h" for the flags of a command.
`

func runBackupTarget(args []string, stdout, stderr io.Writer) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return backupTarget(ctx, args, stdout, stderr)
}

func backupTarget(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		fmt.Fprint(stderr, backupTargetUsage)
		return errors.New("backup-target needs a command")
	}
	op, args := args[0], args[1:]
	switch op {
	case "init", "run", "list", "prune", "check", "forget":
	case "help":
		fmt.Fprint(stdout, backupTargetUsage)
		return nil
	default:
		fmt.Fprint(stderr, backupTargetUsage)
		return fmt.Errorf("unknown backup-target command %q", op)
	}
	fl := flag.NewFlagSet("backup-target "+op, flag.ContinueOnError)
	fl.SetOutput(stderr)
	dataDir := fl.String("data", "/data", "data directory")
	targetFile := fl.String("target", "", "settings of the target (mode 0600; default <data>/"+target.DefaultFile+"); "+target.EnvPrefix+"* variables override them")
	keyFile := fl.String("key-file", "", "the recovery key, sealed with the data directory's secret key (default <data>/"+recoveryKeyFile+"; "+recoveryKeyEnv+" overrides it)")
	cacheDir := fl.String("cache", "", "local cache that saves reading unchanged files again (default <data>/"+backupCacheDir+"; \"\": none)")
	var (
		dryRun, readData *bool
		policy           repo.Policy
		parts            = checkedList{valid: func(s string) bool { return slices.Contains(backup.AllParts, s) }, what: "a part (" + strings.Join(backup.AllParts, ", ") + ")"}
		excludeMailboxes = checkedList{valid: config.ValidStorageID, what: "a mailbox's storage id (32 hex digits)"}
	)
	switch op {
	case "run":
		fl.Var(&parts, "parts", "what to back up, separated by commas: "+strings.Join(backup.AllParts, ", ")+" (default: all; server is always backed up)")
		fl.Var(&excludeMailboxes, "exclude-mailbox", "leave the messages, calendars and contacts of the mailbox with this storage id out (repeat it, or separate ids by commas)")
	case "prune":
		fl.IntVar(&policy.Last, "keep-last", 0, "keep the newest n backups")
		fl.IntVar(&policy.Daily, "keep-daily", 7, "keep the newest backup of each of the last n days")
		fl.IntVar(&policy.Weekly, "keep-weekly", 4, "keep the newest backup of each of the last n weeks")
		fl.IntVar(&policy.Monthly, "keep-monthly", 6, "keep the newest backup of each of the last n months")
		dryRun = fl.Bool("dry-run", false, "only show what would be removed")
	case "check":
		readData = fl.Bool("read-data", false, "download and verify every piece (slow, reads the whole target)")
	}
	if err := parseFlags(fl, args, lookupDataOnly); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	var forgetID string
	if op == "forget" {
		if fl.NArg() != 1 {
			return errors.New("forget needs the id of one backup (see \"backup-target list\")")
		}
		forgetID = fl.Arg(0)
	} else if fl.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q", fl.Arg(0))
	}
	if *targetFile == "" {
		*targetFile = filepath.Join(*dataDir, target.DefaultFile)
	}
	if *keyFile == "" {
		*keyFile = filepath.Join(*dataDir, recoveryKeyFile)
	}
	if !flagSet(fl, "cache") {
		*cacheDir = filepath.Join(*dataDir, backupCacheDir)
	}
	if policy.Last < 0 || policy.Daily < 0 || policy.Weekly < 0 || policy.Monthly < 0 {
		return errors.New("the -keep-* numbers must not be negative")
	}

	cfg, err := loadTarget(*targetFile)
	if err != nil {
		return err
	}
	var src []repo.Part
	if op == "run" {
		if _, err := os.Stat(filepath.Join(*dataDir, backup.DBFile)); err != nil {
			return fmt.Errorf("no OwnMail data in %s: %w", *dataDir, err)
		}
		// The mailboxes left out of backups in the administration stay out
		// here too, together with those given by -exclude-mailbox.
		except, err := backup.ExcludedMailboxes(ctx, *dataDir)
		if err != nil {
			return err
		}
		if len(except) > 0 {
			fmt.Fprintf(stderr, "Leaving out %d mailboxes set to be left out of backups.\n", len(except))
		}
		if src, err = backup.Parts(*dataDir, parts.list(), append(except, excludeMailboxes.values...)); err != nil {
			return err
		}
	}
	fmt.Fprintf(stderr, "Target: %s\n", cfg)
	opts := repoOptions(*cacheDir, stderr)

	if op == "init" {
		return targetInit(ctx, cfg, *dataDir, *keyFile, opts, stdout)
	}
	key, err := storedRecoveryKey(*keyFile, *dataDir)
	if err != nil {
		return err
	}
	store, err := cfg.Open(ctx)
	if err != nil {
		return err
	}
	defer store.Close()
	r, err := repo.Open(ctx, store, key, opts)
	if err != nil {
		return err
	}
	if op == "run" || op == "prune" {
		// Leftovers of uploads a crash cut off; only a matter of space.
		if n, err := target.RemoveTemp(ctx, store); err != nil {
			fmt.Fprintf(stderr, "Warning: could not remove leftovers of interrupted uploads: %v\n", err)
		} else if n > 0 {
			fmt.Fprintf(stderr, "Removed %d leftovers of interrupted uploads.\n", n)
		}
	}

	switch op {
	case "run":
		pr := &progressPrinter{w: stderr, every: 10 * time.Second}
		sum, err := r.Backup(ctx, src, repo.BackupOptions{Progress: pr.print})
		if err != nil {
			return err
		}
		printBackupSummary(stderr, sum)
		fmt.Fprintln(stdout, cleanText(sum.SnapshotID))
	case "list":
		return listSnapshots(ctx, r, stdout, stderr)
	case "prune":
		sum, err := r.Prune(ctx, policy, repo.PruneOptions{DryRun: *dryRun})
		if err != nil {
			if ctx.Err() == nil && strings.Contains(err.Error(), "forget it") {
				err = fmt.Errorf("%w; to forget it: ownmail backup-target forget <id>", err)
			}
			return err
		}
		verb := "Removed"
		if *dryRun {
			verb = "Would remove"
		}
		for _, s := range sum.Removed {
			fmt.Fprintf(stdout, "%s %s\n", strings.ToLower(verb), cleanText(s.ID))
		}
		fmt.Fprintf(stderr, "%s %d backups and %d unused pieces (%s); kept %d backups.\n",
			verb, len(sum.Removed), sum.DeletedObjects, byteSize(sum.DeletedBytes), len(sum.Kept))
	case "check":
		pr := &progressPrinter{w: stderr, every: 10 * time.Second}
		res, err := r.Check(ctx, repo.CheckOptions{ReadData: *readData, Progress: pr.check})
		if err != nil && !errors.Is(err, repo.ErrCheckFailed) {
			return err
		}
		for _, p := range res.Problems {
			fmt.Fprintln(stdout, "problem:", cleanText(p))
		}
		fmt.Fprintf(stderr, "%d backups, %d pieces in use, %d unused (removed by the next prune).\n", res.Snapshots, res.Objects, res.Unused)
		if len(res.Problems) > 0 || err != nil {
			return fmt.Errorf("the check found %d problems", len(res.Problems))
		}
		fmt.Fprintln(stderr, "No problems found.")
	case "forget":
		if err := r.Forget(ctx, forgetID); err != nil {
			return err
		}
		fmt.Fprintf(stderr, "Removed backup %s; the next prune deletes the pieces no other backup uses.\n", cleanText(forgetID))
	}
	return nil
}

// targetInit sets up the target. The sealed recovery key is stored first
// (never over an existing file), so the key is not lost when the target is
// set up but the answer does not arrive. The file is removed again only
// when the target cannot have been set up (connecting failed, or it is set
// up already); after any other error the key is shown and the file stays.
func targetInit(ctx context.Context, cfg target.Config, dataDir, keyFile string, opts repo.Options, stdout io.Writer) error {
	if _, err := os.Lstat(keyFile); err == nil {
		return fmt.Errorf("%s exists: a target was set up already (move it away to set up a new one)", keyFile)
	}
	box, err := dataBox(dataDir)
	if err != nil {
		return err
	}
	key := repo.NewRecoveryKey()
	if err := writeRecoveryKey(key, keyFile, box); err != nil {
		return fmt.Errorf("store the recovery key in %s: %w", keyFile, err)
	}
	forget := func(err error) error {
		if rerr := os.Remove(keyFile); rerr != nil {
			return fmt.Errorf("%w (and %s could not be removed: %v)", err, keyFile, rerr)
		}
		return err
	}
	store, err := cfg.Open(ctx)
	if err != nil {
		return forget(err)
	}
	defer store.Close()
	r, err := repo.Init(ctx, store, key, opts)
	switch {
	case errors.Is(err, repo.ErrExists):
		return forget(fmt.Errorf("%w (to use it, give its recovery key in %s)", err, recoveryKeyEnv))
	case err != nil:
		// The config may be stored on the target: keep the key.
		fmt.Fprintf(stdout, "It is not known whether the target was set up (%v).\nIf it was, this is its recovery key.\n", err)
	default:
		fmt.Fprintf(stdout, "The target is set up (id %s).\n", cleanText(r.ID()))
	}
	fmt.Fprintf(stdout, `
Recovery key:

    %s

Write it down and keep it somewhere other than this server: without it,
nobody can read the backups, also not you. It is not shown again.

This server keeps it sealed with its secret key in %s for later runs.
`, key.Reveal(), keyFile)
	if err != nil {
		return fmt.Errorf("setting up the target: %w (to try again, move %s away first)", err, keyFile)
	}
	return nil
}

// loadTarget reads and checks the target settings.
func loadTarget(file string) (target.Config, error) {
	cfg, err := target.Load(file)
	if err != nil {
		return target.Config{}, fmt.Errorf("target settings: %w", err)
	}
	if err := cfg.ApplyEnv(os.Getenv); err != nil {
		return target.Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return target.Config{}, err
	}
	return cfg, nil
}

// repoOptions makes the cache directory (0700); without it, every file is
// read in full.
func repoOptions(cacheDir string, stderr io.Writer) repo.Options {
	var opts repo.Options
	if cacheDir == "" {
		return opts
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		fmt.Fprintf(stderr, "Warning: no local cache (%v); every file is read in full\n", err)
		return opts
	}
	opts.CacheDir = cacheDir
	return opts
}

// dataBox opens the data directory's secret key without creating it.
func dataBox(dataDir string) (*panzerschrank.Box, error) {
	file := filepath.Join(dataDir, panzerschrank.KeyFile)
	if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist: start ownmail serve once first (or check -data)", file)
	}
	return panzerschrank.OpenKeyFile(file)
}

func writeRecoveryKey(key repo.RecoveryKey, keyFile string, box *panzerschrank.Box) error {
	sealed := base64.StdEncoding.EncodeToString(box.Seal([]byte(key.Reveal()), recoveryKeyPurpose)) + "\n"
	f, err := os.OpenFile(keyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(sealed); err != nil {
		f.Close()
		os.Remove(keyFile)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(keyFile)
		return err
	}
	return nil
}

// storedRecoveryKey returns the key from the environment, or from the
// sealed file.
func storedRecoveryKey(keyFile, dataDir string) (repo.RecoveryKey, error) {
	if s := os.Getenv(recoveryKeyEnv); s != "" {
		k, err := repo.ParseRecoveryKey(s)
		if err != nil {
			return repo.RecoveryKey{}, fmt.Errorf("%s: %w", recoveryKeyEnv, err)
		}
		return k, nil
	}
	f, err := os.Open(keyFile)
	if errors.Is(err, fs.ErrNotExist) {
		return repo.RecoveryKey{}, fmt.Errorf("%s does not exist: set the target up with \"ownmail backup-target init\", or give the recovery key in %s", keyFile, recoveryKeyEnv)
	}
	if err != nil {
		return repo.RecoveryKey{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxKeyFile))
	if err != nil {
		return repo.RecoveryKey{}, err
	}
	sealed, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(data)))
	if err != nil {
		return repo.RecoveryKey{}, fmt.Errorf("%s is damaged", keyFile)
	}
	box, err := dataBox(dataDir)
	if err != nil {
		return repo.RecoveryKey{}, err
	}
	plain, err := box.Open(sealed, recoveryKeyPurpose)
	if err != nil {
		return repo.RecoveryKey{}, fmt.Errorf("%s does not open with %s (another server's key?)", keyFile, filepath.Join(dataDir, panzerschrank.KeyFile))
	}
	k, err := repo.ParseRecoveryKey(string(plain))
	clear(plain)
	if err != nil {
		return repo.RecoveryKey{}, fmt.Errorf("%s is damaged", keyFile)
	}
	return k, nil
}

// listSnapshots prints the backups on the target, newest first.
func listSnapshots(ctx context.Context, r *repo.Repo, stdout, stderr io.Writer) error {
	infos, err := r.Snapshots(ctx)
	if err != nil {
		return err
	}
	if len(infos) == 0 {
		fmt.Fprintln(stderr, "No backups on the target yet.")
		return nil
	}
	fmt.Fprintf(stdout, "%-34s  %-20s  %-16s  %8s  %10s  %s\n", "ID", "TIME (UTC)", "HOST", "FILES", "SIZE", "PARTS")
	for _, info := range infos {
		when := info.Time.UTC().Format("2006-01-02 15:04:05")
		s, err := r.Snapshot(ctx, info.ID)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			fmt.Fprintf(stdout, "%-34s  %-20s  unreadable: %s\n", cleanText(info.ID), when, cleanText(err.Error()))
			continue
		}
		fmt.Fprintf(stdout, "%-34s  %-20s  %-16s  %8d  %10s  %s\n", cleanText(s.ID), when,
			cleanText(s.Host), s.Files, byteSize(s.Bytes), cleanText(strings.Join(s.Parts, " ")))
	}
	return nil
}

func printBackupSummary(w io.Writer, s repo.BackupSummary) {
	fmt.Fprintf(w, "Backup %s done in %s: %d files, %s; new: %s in %d pieces, uploaded %s",
		cleanText(s.SnapshotID), s.Duration.Round(time.Second), s.Files, byteSize(s.Bytes), byteSize(s.NewBytes), s.NewObjects, byteSize(s.Uploaded))
	if s.CachedFiles > 0 {
		fmt.Fprintf(w, "; %d files unchanged since the last run", s.CachedFiles)
	}
	fmt.Fprintln(w)
	if s.Skipped <= 0 {
		return
	}
	// Names are quoted (%q), so any bytes in them are shown escaped and
	// cannot steer the terminal.
	fmt.Fprintf(w, "Left out %d files that could not be read (the rest of the backup is complete):\n", s.Skipped)
	for _, e := range s.SkippedFirst {
		fmt.Fprintf(w, "  %q: %s\n", e.Path, cleanText(e.Reason))
	}
	if more := s.Skipped - int64(len(s.SkippedFirst)); more > 0 {
		fmt.Fprintf(w, "  … and %d more\n", more)
	}
}

// progressPrinter writes a progress line at most every so often.
type progressPrinter struct {
	w     io.Writer
	every time.Duration
	mu    sync.Mutex
	last  time.Time
}

func (p *progressPrinter) due() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	if p.last.IsZero() {
		p.last = now
		return false
	}
	if now.Sub(p.last) < p.every {
		return false
	}
	p.last = now
	return true
}

func (p *progressPrinter) print(b repo.BackupProgress) {
	if p.due() {
		fmt.Fprintf(p.w, "… %s: %d files, %s read, %s new, %s uploaded\n", cleanText(b.Part), b.Files, byteSize(b.Bytes), byteSize(b.NewBytes), byteSize(b.Uploaded))
	}
}

func (p *progressPrinter) check(c repo.CheckProgress) {
	if p.due() {
		fmt.Fprintf(p.w, "… read %d of %d pieces\n", c.Read, c.Total)
	}
}

// checkedList collects the values of a flag given several times or with
// commas ("-exclude-mailbox a -exclude-mailbox b,c"), each checked by
// valid. Once set, the list is not nil (an empty -parts means server only).
type checkedList struct {
	values []string
	set    bool
	valid  func(string) bool
	what   string
}

func (l *checkedList) String() string {
	if l == nil {
		return ""
	}
	return strings.Join(l.values, ",")
}

func (l *checkedList) Set(v string) error {
	l.set = true
	for s := range strings.SplitSeq(v, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if l.valid != nil && !l.valid(s) {
			return fmt.Errorf("%q is not %s", cleanText(s), l.what)
		}
		if !slices.Contains(l.values, s) {
			l.values = append(l.values, s)
		}
	}
	return nil
}

// list is the values, nil when the flag was not given.
func (l *checkedList) list() []string {
	if !l.set {
		return nil
	}
	return append([]string{}, l.values...)
}

// flagSet reports whether the flag name was given.
func flagSet(fl *flag.FlagSet, name string) bool {
	found := false
	fl.Visit(func(f *flag.Flag) { found = found || f.Name == name })
	return found
}

// cleanText replaces control characters, so text from the network cannot
// steer the terminal, and cuts it to a sane length.
func cleanText(s string) string {
	if len(s) > 2000 {
		s = s[:2000] + "…"
	}
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return '?'
		}
		return r
	}, s)
}

func byteSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}
