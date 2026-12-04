package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Running backups. RunBackups (started by `ownmail serve` next to Run)
// looks every minute for due backups and runs them, one at a time across
// the server: "back up now" first, in the order asked, then scheduled ones.
// A backup runs in this process: the parts of the data directory are
// streamed into the target's repository, then old backups are pruned with
// the target's retention, and the run is recorded. Progress is kept in
// memory only.

// Triggers of a run.
const (
	triggerSchedule = "schedule"
	triggerManual   = "manual"
)

const (
	// maxBackupTimes is how many times a day a target may be backed up.
	maxBackupTimes = 24
	// maxSkippedReported is how many left-out files a run names, and
	// maxSkippedPath how long each name may be.
	maxSkippedReported = 5
	maxSkippedPath     = 300
	// progressEvery is how often the progress of a part is updated.
	progressEvery = time.Second
)

// backupTick is how often RunBackups looks for due backups (a variable for
// tests).
var backupTick = time.Minute

// backupRunner is the backup under way and the ones asked for.
type backupRunner struct {
	mu        sync.Mutex
	running   *runningBackup
	requested []string // target ids, in the order asked
	// wake makes RunBackups look at once (one pending token).
	wake chan struct{}
}

type runningBackup struct {
	target, trigger string
	startedAt       time.Time
	progress        *BackupProgress
	cancel          context.CancelFunc
}

// state returns the run under way to the target (nil if none) and whether
// "back up now" waits for it.
func (r *backupRunner) state(id string) (*BackupRunning, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if b := r.running; b != nil && b.target == id {
		v := &BackupRunning{Trigger: b.trigger, StartedAt: b.startedAt}
		if b.progress != nil {
			p := *b.progress
			p.Done = slices.Clone(p.Done)
			v.Progress = &p
		}
		return v, false
	}
	return nil, slices.Contains(r.requested, id)
}

// forget drops what is asked for a removed target and stops a backup to it.
func (r *backupRunner) forget(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.requested = slices.DeleteFunc(r.requested, func(t string) bool { return t == id })
	if b := r.running; b != nil && b.target == id {
		b.cancel()
	}
}

func (r *backupRunner) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// RunBackupNow starts a backup to a target at once, or right after the
// backup under way. It refuses while a backup to that target runs or was
// asked for already.
func (s *Service) RunBackupNow(ctx context.Context, a Actor, id string) (BackupTarget, error) {
	if err := s.needBackups(a); err != nil {
		return BackupTarget{}, err
	}
	b := s.backups
	if b.dataDir == "" {
		return BackupTarget{}, coded(Conflict, "backups_unavailable", "backups cannot run on this server")
	}
	t, err := s.backupTargetByID(ctx, id)
	if err != nil {
		return BackupTarget{}, err
	}
	if t.RestoreOnly {
		return BackupTarget{}, coded(Conflict, "target_other_server", "this target holds backups of another server; OwnMail only restores from it")
	}
	r := &b.run
	r.mu.Lock()
	switch {
	case r.running != nil && r.running.target == id:
		r.mu.Unlock()
		return BackupTarget{}, coded(Conflict, "backup_running", "a backup to this target is under way")
	case slices.Contains(r.requested, id):
		r.mu.Unlock()
		return BackupTarget{}, coded(Conflict, "backup_queued", "a backup to this target was asked for already and starts when the one under way ends")
	}
	r.requested = append(r.requested, id)
	r.mu.Unlock()
	r.poke()
	s.record(ctx, a, "backup.run_request", t.Name, "")
	return s.oneBackupTargetView(ctx, t)
}

// RunBackups starts due backups until ctx ends; a backup under way is
// stopped with it.
func (s *Service) RunBackups(ctx context.Context) {
	if s.backups.dataDir == "" {
		return
	}
	// Work folders of restores a stop cut off.
	if err := os.RemoveAll(filepath.Join(s.backups.dataDir, restoreWorkDir)); err != nil {
		slog.Warn("could not remove the work folders of earlier restores", "err", err)
	}
	tick := time.NewTicker(backupTick)
	defer tick.Stop()
	for {
		for ctx.Err() == nil {
			id, trigger, slot, ok := s.nextBackup(ctx)
			if !ok || !s.runBackup(ctx, id, trigger, slot) {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.backups.run.wake:
		}
	}
}

// nextBackup picks the next backup to run: the first asked for, else the
// target whose scheduled time passed longest ago. For a scheduled one,
// slot is its time.
func (s *Service) nextBackup(ctx context.Context) (id, trigger string, slot time.Time, ok bool) {
	r := &s.backups.run
	r.mu.Lock()
	if len(r.requested) > 0 {
		id = r.requested[0]
		r.mu.Unlock()
		return id, triggerManual, time.Time{}, true
	}
	r.mu.Unlock()
	list, err := s.store.BackupTargets(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("could not read the backup targets", "err", err)
		}
		return "", "", time.Time{}, false
	}
	now := s.now()
	for _, t := range list {
		if t.RestoreOnly {
			continue
		}
		last := lastSlot(strings.Fields(t.Schedule), now)
		from := t.CreatedAt
		if t.DueFrom != nil {
			from = *t.DueFrom
		}
		if last.IsZero() || !last.After(from) {
			continue
		}
		if !ok || last.Before(slot) {
			id, slot, ok = t.ID, last, true
		}
	}
	return id, triggerSchedule, slot, ok
}

// runBackup runs one backup to a target and records it. It returns false
// when it could not take the backup off the list of what is due (the
// database failed): RunBackups then waits before it tries again.
func (s *Service) runBackup(ctx context.Context, id, trigger string, slot time.Time) (ok bool) {
	b := s.backups
	r := &b.run
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	started := s.now()
	r.mu.Lock()
	if trigger == triggerManual {
		r.requested = slices.DeleteFunc(r.requested, func(t string) bool { return t == id })
	}
	r.running = &runningBackup{target: id, trigger: trigger, startedAt: started.UTC(), cancel: cancel}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.running = nil
		r.mu.Unlock()
	}()

	t, err := s.store.BackupTarget(ctx, id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return true
		}
		if ctx.Err() == nil {
			slog.Warn("could not read a backup target", "err", err)
		}
		return trigger == triggerManual
	}
	run := store.BackupRun{ID: newRunID(), TargetID: id, Trigger: trigger, StartedAt: started}
	c, key, res, err := s.doBackup(rctx, t, func(p BackupProgress) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.running != nil && r.running.target == id {
			r.running.progress = &p
		}
	})
	run.FinishedAt = s.now()
	// A scheduled time counts as taken once its backup ended, also when it
	// failed (it is not started again before the next time). A backup cut
	// off by a stop, or by a crash before this point, is not marked: it runs
	// again when the server is back instead of a day later.
	if trigger == triggerSchedule && ctx.Err() == nil {
		if _, err := s.store.UpdateBackupTarget(context.WithoutCancel(ctx), id, func(t *store.BackupTarget) error {
			t.DueFrom = &slot
			return nil
		}); err != nil && !errors.Is(err, store.ErrNotFound) {
			slog.Warn("could not record a scheduled backup", "err", err)
			defer func() { ok = false }()
		}
	}
	run.Status = store.BackupSucceeded
	code, cause := "", ""
	if res != nil {
		run.SnapshotID, run.Files, run.Bytes, run.NewBytes, run.Uploaded = res.sum.SnapshotID, res.sum.Files, res.sum.Bytes, res.sum.NewBytes, res.sum.Uploaded
		run.Pruned, run.Skipped, run.Parts, run.ExcludedMailboxes = res.pruned, res.sum.Skipped, runParts(res.sum.Parts), res.excluded
		for i, e := range res.sum.SkippedFirst {
			if i == maxSkippedReported {
				break
			}
			p, why := e.Path, e.Reason
			if len(p) > maxSkippedPath {
				p = p[:maxSkippedPath] + "…"
			}
			if len(why) > maxSkippedPath {
				why = why[:maxSkippedPath]
			}
			run.SkippedPaths = append(run.SkippedPaths, scrubBackupError(strings.ToValidUTF8(p, "�"), c, key))
			run.SkippedReasons = append(run.SkippedReasons, scrubBackupError(strings.ToValidUTF8(why, ""), c, key))
		}
		if res.pruneErr != nil {
			code, cause = codePruneFailed, backupCode(res.pruneErr)
			logTargetError("old backups could not be removed", cause, res.pruneErr.Error(), c, key, "target", t.Name)
		}
	}
	if err != nil {
		run.Status = store.BackupFailed
		switch {
		case ctx.Err() != nil:
			code = codeStopped
		case rctx.Err() != nil:
			return true // the target was removed
		default:
			if code = backupCode(err); code == "" {
				code = codeUnknown
			}
		}
		logTargetError("a backup failed", code, err.Error(), c, key, "target", t.Name)
	}
	run.Error = backupRunMessage(code, cause)
	wctx := context.WithoutCancel(ctx)
	added, err := s.store.AddBackupRun(wctx, run, backupKeepRuns)
	if err != nil {
		slog.Warn("could not record a backup run", "err", err)
		return true
	}
	if added {
		s.record(wctx, System, "backup.run", t.Name, backupRunDetail(run))
		// A failed backup is mailed to the admins at once (notify.go).
		s.notices.poke()
	}
	return true
}

// backupResult is what a backup did.
type backupResult struct {
	sum      repo.BackupSummary
	pruned   int
	pruneErr error
	excluded int
}

// doBackup backs the data directory up to t and prunes. It returns the
// target's settings and key (for scrubbing errors) and, once the backup
// is saved, its result.
func (s *Service) doBackup(ctx context.Context, t store.BackupTarget, progress func(BackupProgress)) (target.Config, string, *backupResult, error) {
	c, err := s.backupConfig(t)
	if err != nil {
		return c, "", nil, err
	}
	k, err := s.targetKey(ctx, t)
	if err != nil {
		return c, "", nil, err
	}
	key := k.Reveal()
	parts := targetParts(t)
	var except []string
	if slices.Contains(parts, backup.PartMail) {
		if except, err = s.store.BackupExcludedMailboxes(ctx); err != nil {
			return c, key, nil, err
		}
	}
	list, err := backup.Parts(s.backups.dataDir, parts, except)
	if err != nil {
		return c, key, nil, withCode(codeReadData, err)
	}
	r, st, err := s.openRepo(ctx, c, k, true)
	if err != nil {
		return c, key, nil, err
	}
	defer st.Close()
	if r.ID() != t.RepositoryID {
		return c, key, nil, withCode(codeOtherBackups, errors.New("the target holds other backups than when it was set up"))
	}
	// Leftovers of uploads a crash cut off; only a matter of space.
	if n, err := target.RemoveTemp(ctx, st); err != nil {
		slog.Warn("could not remove leftovers of interrupted uploads", "target", c.String(), "err", scrubBackupError(err.Error(), c, key))
	} else if n > 0 {
		slog.Info("removed leftovers of interrupted uploads", "target", c.String(), "count", n)
	}
	pt := &progressTracker{report: progress, now: s.now}
	sum, err := r.Backup(ctx, list, repo.BackupOptions{Progress: pt.update})
	if err != nil {
		return c, key, nil, err
	}
	res := &backupResult{sum: sum, excluded: len(except)}
	ret := BackupRetention{Last: t.KeepLast, Daily: t.KeepDaily, Weekly: t.KeepWeekly, Monthly: t.KeepMonthly}
	if ret.validate() == nil {
		p, err := r.Prune(ctx, ret.policy(), repo.PruneOptions{})
		res.pruned, res.pruneErr = len(p.Removed), err
	}
	return c, key, res, nil
}

// partOf returns the part a part of a snapshot belongs to ("" if none).
func partOf(snapshotPart string) string {
	for _, p := range backup.AllParts {
		if slices.Contains(backup.SnapshotParts[p], snapshotPart) {
			return p
		}
	}
	return ""
}

// runParts sums the sizes of the parts of a snapshot by part.
func runParts(list []repo.PartSummary) []BackupRunPart {
	var out []BackupRunPart
	for _, name := range backup.AllParts {
		var p BackupRunPart
		found := false
		for _, s := range list {
			if partOf(s.Name) == name {
				found = true
				p.Files += s.Files
				p.Bytes += s.Bytes
				p.NewBytes += s.NewBytes
			}
		}
		if found {
			p.Name = name
			out = append(out, p)
		}
	}
	return out
}

// progressTracker passes the progress of a backup on: at the start of
// every part and at most every progressEvery within one.
type progressTracker struct {
	report func(BackupProgress)
	now    func() time.Time
	mu     sync.Mutex
	part   string
	done   []string
	last   time.Time
}

func (p *progressTracker) update(b repo.BackupProgress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	part := partOf(b.Part)
	if part == "" {
		return
	}
	now := p.now()
	if part == p.part && now.Sub(p.last) < progressEvery {
		return
	}
	if part != p.part && p.part != "" && !slices.Contains(p.done, p.part) {
		p.done = append(p.done, p.part)
	}
	p.part, p.last = part, now
	p.report(BackupProgress{Part: part, Done: slices.Clone(p.done), Files: b.Files, Bytes: b.Bytes,
		NewBytes: b.NewBytes, Uploaded: b.Uploaded, UpdatedAt: now.UTC()})
}

func backupRunDetail(r store.BackupRun) string {
	how := "scheduled"
	if r.Trigger == triggerManual {
		how = "asked for"
	}
	if r.Status == store.BackupFailed {
		return fmt.Sprintf("backup failed (%s): %s", how, r.Error)
	}
	d := fmt.Sprintf("backup %s (%s): %d files, %s; %s new, %s uploaded", r.SnapshotID, how, r.Files,
		byteSize(r.Bytes), byteSize(r.NewBytes), byteSize(r.Uploaded))
	if r.Pruned > 0 {
		d += fmt.Sprintf("; %d old backups removed", r.Pruned)
	}
	if r.Skipped > 0 {
		d += fmt.Sprintf("; %d files left out (they could not be read)", r.Skipped)
	}
	if len(r.Parts) > 0 {
		names := make([]string, len(r.Parts))
		for i, p := range r.Parts {
			names[i] = p.Name
		}
		d += "; parts " + strings.Join(names, ", ")
	}
	if r.ExcludedMailboxes > 0 {
		d += fmt.Sprintf("; %d mailboxes left out by choice", r.ExcludedMailboxes)
	}
	if r.Error != "" {
		d += "; " + r.Error
	}
	return d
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

// ---- daily times ----

var timeRe = regexp.MustCompile(`^([01]\d|2[0-3]):([0-5]\d)$`)

// parseTimes reads daily times separated by spaces or commas ("03:00
// 15:30"), sorted and without repeats; "" is none.
func parseTimes(s string) ([]string, error) {
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
	if len(fields) > maxBackupTimes {
		return nil, fmt.Errorf("at most %d times a day", maxBackupTimes)
	}
	out := []string{}
	for _, f := range fields {
		if len(f) == 4 && f[1] == ':' {
			f = "0" + f
		}
		if !timeRe.MatchString(f) {
			return nil, fmt.Errorf("%q is not a time like 03:00", truncate(f, 20))
		}
		out = append(out, f)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n] + "…"
	}
	return strings.ToValidUTF8(s, "")
}

func minutes(t string) int {
	h, _ := strconv.Atoi(t[:2])
	m, _ := strconv.Atoi(t[3:])
	return h*60 + m
}

func at(day time.Time, t string) time.Time {
	m := minutes(t)
	return time.Date(day.Year(), day.Month(), day.Day(), m/60, m%60, 0, 0, day.Location())
}

// lastSlot is the newest scheduled time at or before now (today or
// yesterday, in now's time zone); zero without times.
func lastSlot(times []string, now time.Time) time.Time {
	var last time.Time
	for _, day := range []time.Time{now.AddDate(0, 0, -1), now} {
		for _, t := range times {
			if !timeRe.MatchString(t) {
				continue
			}
			if s := at(day, t); !s.After(now) && s.After(last) {
				last = s
			}
		}
	}
	return last
}

// nextSlot is the first scheduled time after now; zero without times.
func nextSlot(times []string, now time.Time) time.Time {
	for _, day := range []time.Time{now, now.AddDate(0, 0, 1)} {
		for _, t := range times {
			if !timeRe.MatchString(t) {
				continue
			}
			if s := at(day, t); s.After(now) {
				return s
			}
		}
	}
	return time.Time{}
}
