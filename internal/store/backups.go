package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Backup targets, their runs and the recovery key (#9). The store keeps
// what internal/control hands it; secrets arrive sealed.

// Statuses of a backup run.
const (
	BackupSucceeded = "succeeded"
	BackupFailed    = "failed"
)

// backupKeyID is the id of the one recovery key row.
const backupKeyID = "recovery"

// BackupTarget is a place backups go to; see backupTargetRow.
type BackupTarget struct {
	ID           string
	Name         string
	Kind         string
	Settings     string
	Credentials  []byte
	RepositoryID string
	// RestoreOnly: the target holds backups of another server; OwnMail
	// only reads them, with RecoveryKey (sealed), the target's own key.
	RestoreOnly bool
	RecoveryKey []byte
	Schedule    string
	KeepLast    int
	KeepDaily   int
	KeepWeekly  int
	KeepMonthly int
	AlertDays   int
	// DueFrom: scheduled times at or before it are done (or came before
	// the target or its schedule); nil means its creation time.
	DueFrom    *time.Time
	CheckedAt  *time.Time
	CheckError string
	CreatedBy  string // the admin's e-mail address, "" if the admin was removed
	CreatedAt  time.Time
	UpdatedAt  time.Time
	// Parts are what is backed up (backup.Part*); nil is everything.
	Parts []string
}

// BackupRun is one backup run to a target; see backupRunRow.
type BackupRun struct {
	ID         string
	TargetID   string
	Trigger    string
	Status     string
	StartedAt  time.Time
	FinishedAt time.Time
	SnapshotID string
	Files      int64
	Bytes      int64
	NewBytes   int64
	Uploaded   int64
	Pruned     int
	Error      string
	// Skipped files were left out of the backup; SkippedPaths and
	// SkippedReasons name the first few.
	Skipped        int64
	SkippedPaths   []string
	SkippedReasons []string
	// Parts are the sizes of the parts backed up; ExcludedMailboxes how
	// many mailboxes were left out.
	Parts             []BackupRunPart
	ExcludedMailboxes int
}

// BackupRunPart is the size of one part of a backup run.
type BackupRunPart struct {
	Name     string `json:"name"`
	Files    int64  `json:"files"`
	Bytes    int64  `json:"bytes"`
	NewBytes int64  `json:"new_bytes"`
}

var (
	errBackupTargetNotFound = notFoundf("backup target not found")
	errBackupTargetName     = conflictf("there is already a backup target with that name")
)

func backupTargetOf(r backupTargetRow, names map[string]string) BackupTarget {
	return BackupTarget{ID: r.ID, Name: r.Name, Kind: r.Kind, Settings: r.Settings, Credentials: r.Credentials,
		RepositoryID: r.RepositoryID, RestoreOnly: r.RestoreOnly, RecoveryKey: r.RecoveryKey,
		Schedule: r.Schedule, KeepLast: r.KeepLast, KeepDaily: r.KeepDaily,
		KeepWeekly: r.KeepWeekly, KeepMonthly: r.KeepMonthly, AlertDays: r.AlertDays, DueFrom: r.DueFrom,
		CheckedAt: r.CheckedAt, CheckError: r.CheckError, CreatedBy: names[deref(r.CreatedBy)],
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, Parts: derefParts(r.Parts)}
}

func derefParts(p *[]string) []string {
	if p == nil {
		return nil
	}
	return slices.Clone(*p)
}

func partsPtr(p []string) *[]string {
	if p == nil {
		return nil
	}
	c := slices.Clone(p)
	return &c
}

func backupRunOf(r backupRunRow) BackupRun {
	return BackupRun{ID: r.ID, TargetID: r.TargetID, Trigger: r.Trigger, Status: r.Status, StartedAt: r.StartedAt,
		FinishedAt: r.FinishedAt, SnapshotID: r.SnapshotID, Files: r.Files, Bytes: r.Bytes, NewBytes: r.NewBytes,
		Uploaded: r.Uploaded, Pruned: r.Pruned, Error: r.Error, Skipped: r.Skipped, SkippedPaths: r.SkippedPaths,
		SkippedReasons: r.SkippedReasons, Parts: r.Parts, ExcludedMailboxes: r.ExcludedMailboxes}
}

// adminEmails returns the e-mail addresses of the admins with the ids.
func adminEmails(ctx context.Context, r repos, ids []string) (map[string]string, error) {
	ids = unique(ids)
	out := map[string]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.admins.Find(ctx, ablage.Query{Where: ablage.In("id", ids...)})
	if err != nil {
		return nil, err
	}
	for _, a := range rows {
		out[a.ID] = a.Email
	}
	return out, nil
}

// BackupTargets returns every backup target, sorted by name.
func (s *Store) BackupTargets(ctx context.Context) ([]BackupTarget, error) {
	rows, err := s.r.backupTgts.Find(ctx, ablage.Query{OrderBy: []ablage.Order{ablage.Asc("name")}})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, deref(r.CreatedBy))
	}
	names, err := adminEmails(ctx, s.r, ids)
	if err != nil {
		return nil, err
	}
	out := make([]BackupTarget, 0, len(rows))
	for _, r := range rows {
		out = append(out, backupTargetOf(r, names))
	}
	return out, nil
}

// BackupTarget returns one backup target.
func (s *Store) BackupTarget(ctx context.Context, id string) (BackupTarget, error) {
	row, err := s.r.backupTgts.Get(ctx, id)
	if err != nil {
		return BackupTarget{}, missing(err, errBackupTargetNotFound)
	}
	names, err := adminEmails(ctx, s.r, []string{deref(row.CreatedBy)})
	if err != nil {
		return BackupTarget{}, err
	}
	return backupTargetOf(row, names), nil
}

// AddBackupTarget stores a new backup target; by is the id of the admin
// who adds it ("" for none; an admin that is gone counts as none). The id
// is made by the store.
func (s *Store) AddBackupTarget(ctx context.Context, t BackupTarget, by string) (BackupTarget, error) {
	if t.Name == "" || t.Kind == "" || t.RepositoryID == "" {
		return BackupTarget{}, invalidf("a backup target needs a name, a type and the id it was set up with")
	}
	if t.RestoreOnly != (len(t.RecoveryKey) > 0) {
		return BackupTarget{}, invalidf("a target from another server, and only such a target, has its own recovery key")
	}
	now := s.now()
	row := backupTargetRow{Name: t.Name, Kind: t.Kind, Settings: t.Settings, Credentials: t.Credentials,
		RepositoryID: t.RepositoryID, RestoreOnly: t.RestoreOnly, RecoveryKey: t.RecoveryKey,
		Schedule: t.Schedule, KeepLast: t.KeepLast, KeepDaily: t.KeepDaily,
		KeepWeekly: t.KeepWeekly, KeepMonthly: t.KeepMonthly, AlertDays: t.AlertDays, DueFrom: secondsPtr(t.DueFrom),
		CheckedAt: secondsPtr(t.CheckedAt), CheckError: t.CheckError, CreatedBy: optional(by), CreatedAt: now, UpdatedAt: now,
		Parts: partsPtr(t.Parts)}
	err := s.r.backupTgts.Create(ctx, &row)
	if errors.Is(err, ablage.ErrReference) {
		// The admin was removed meanwhile: the target has no creator.
		row.ID, row.CreatedBy = "", nil
		err = s.r.backupTgts.Create(ctx, &row)
	}
	if err != nil {
		return BackupTarget{}, dup(err, errBackupTargetName)
	}
	return s.BackupTarget(ctx, row.ID)
}

// UpdateBackupTarget lets fn change a stored target and saves it. The id,
// the repository id, whether it is restore-only, its own recovery key,
// who created it and when cannot change.
func (s *Store) UpdateBackupTarget(ctx context.Context, id string, fn func(*BackupTarget) error) (BackupTarget, error) {
	_, err := s.r.backupTgts.Update(ctx, id, func(row *backupTargetRow) error {
		t := backupTargetOf(*row, nil)
		if err := fn(&t); err != nil {
			return err
		}
		if t.Name == "" || t.Kind == "" {
			return invalidf("a backup target needs a name and a type")
		}
		row.Name, row.Kind, row.Settings, row.Credentials = t.Name, t.Kind, t.Settings, t.Credentials
		row.Schedule, row.KeepLast, row.KeepDaily, row.KeepWeekly, row.KeepMonthly = t.Schedule, t.KeepLast, t.KeepDaily, t.KeepWeekly, t.KeepMonthly
		row.AlertDays, row.DueFrom = t.AlertDays, secondsPtr(t.DueFrom)
		row.CheckedAt, row.CheckError = secondsPtr(t.CheckedAt), t.CheckError
		row.Parts = partsPtr(t.Parts)
		row.UpdatedAt = s.now()
		return nil
	})
	if err != nil {
		return BackupTarget{}, dup(missing(err, errBackupTargetNotFound), errBackupTargetName)
	}
	return s.BackupTarget(ctx, id)
}

// DeleteBackupTarget removes a target and its runs (not the backups on it).
func (s *Store) DeleteBackupTarget(ctx context.Context, id string) error {
	return missing(s.r.backupTgts.Delete(ctx, id), errBackupTargetNotFound)
}

// AddBackupRun records a run, once: added is false when a run with the id
// is known already or its target is gone. It keeps the newest keep runs of
// the target and removes older ones.
func (s *Store) AddBackupRun(ctx context.Context, run BackupRun, keep int) (added bool, err error) {
	if run.ID == "" || run.TargetID == "" || (run.Status != BackupSucceeded && run.Status != BackupFailed) {
		return false, invalidf("a backup run needs an id, a target and a result")
	}
	keep = max(keep, 1)
	row := backupRunRow{ID: run.ID, TargetID: run.TargetID, Trigger: run.Trigger, Status: run.Status,
		StartedAt: seconds(run.StartedAt), FinishedAt: seconds(run.FinishedAt), SnapshotID: run.SnapshotID,
		Files: run.Files, Bytes: run.Bytes, NewBytes: run.NewBytes, Uploaded: run.Uploaded, Pruned: run.Pruned, Error: run.Error,
		Skipped: run.Skipped, SkippedPaths: run.SkippedPaths, SkippedReasons: run.SkippedReasons,
		Parts: run.Parts, ExcludedMailboxes: run.ExcludedMailboxes}
	err = s.tx(ctx, func(r repos) error {
		if ok, err := r.backupRuns.Exists(ctx, run.ID); err != nil || ok {
			return err
		}
		if ok, err := r.backupTgts.Exists(ctx, run.TargetID); err != nil || !ok {
			return err
		}
		if err := r.backupRuns.Create(ctx, &row); err != nil {
			return err
		}
		added = true
		old, err := r.backupRuns.Find(ctx, ablage.Query{Where: ablage.Eq("target_id", run.TargetID),
			OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Offset: keep})
		if err != nil {
			return err
		}
		for _, o := range old {
			if err := r.backupRuns.Delete(ctx, o.ID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return added, nil
}

// BackupRuns returns the runs of a target, newest first, at most limit.
func (s *Store) BackupRuns(ctx context.Context, targetID string, limit int) ([]BackupRun, error) {
	rows, err := s.r.backupRuns.Find(ctx, ablage.Query{Where: ablage.Eq("target_id", targetID),
		OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Limit: limit})
	if err != nil {
		return nil, err
	}
	out := make([]BackupRun, 0, len(rows))
	for _, r := range rows {
		out = append(out, backupRunOf(r))
	}
	return out, nil
}

// LastBackupRuns returns for each of the targets its newest run and its
// newest successful run (nil where there is none).
func (s *Store) LastBackupRuns(ctx context.Context, targetIDs []string) (last, lastOK map[string]*BackupRun, err error) {
	last, lastOK = map[string]*BackupRun{}, map[string]*BackupRun{}
	if len(targetIDs) == 0 {
		return last, lastOK, nil
	}
	for _, id := range unique(targetIDs) {
		rows, err := s.r.backupRuns.Find(ctx, ablage.Query{Where: ablage.Eq("target_id", id),
			OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Limit: 1})
		if err != nil {
			return nil, nil, err
		}
		if len(rows) == 0 {
			continue
		}
		run := backupRunOf(rows[0])
		last[id] = &run
		ok, err := s.r.backupRuns.Find(ctx, ablage.Query{
			Where:   ablage.And(ablage.Eq("target_id", id), ablage.Eq("status", BackupSucceeded)),
			OrderBy: []ablage.Order{ablage.Desc("finished_at"), ablage.Desc("id")}, Limit: 1})
		if err != nil {
			return nil, nil, err
		}
		if len(ok) > 0 {
			run := backupRunOf(ok[0])
			lastOK[id] = &run
		}
	}
	return last, lastOK, nil
}

// BackupKey returns the sealed recovery key and whether an admin confirmed
// that it is kept safe (shown); ErrNotFound if there is none yet.
func (s *Store) BackupKey(ctx context.Context) (sealed []byte, shown bool, err error) {
	row, err := s.r.backupKeys.Get(ctx, backupKeyID)
	if err != nil {
		return nil, false, missing(err, notFoundf("no recovery key yet"))
	}
	return row.Sealed, row.Shown, nil
}

// PutBackupKey stores the sealed recovery key, unless there is one: then it
// answers ErrConflict, and the stored key stays.
func (s *Store) PutBackupKey(ctx context.Context, sealed []byte) error {
	row := backupKeyRow{ID: backupKeyID, Sealed: sealed, CreatedAt: s.now()}
	return dup(s.r.backupKeys.Create(ctx, &row), conflictf("there is a recovery key already"))
}

// MarkBackupKeyShown remembers that an admin confirmed the recovery key is
// kept safe: it is not handed out again.
func (s *Store) MarkBackupKeyShown(ctx context.Context) error {
	return missing(s.r.backupKeys.Patch(ctx, backupKeyID, ablage.Row{"shown": true}), notFoundf("no recovery key yet"))
}

// BackupExcludedMailboxes returns the storage ids of the mailboxes left
// out of backups.
func (s *Store) BackupExcludedMailboxes(ctx context.Context) ([]string, error) {
	rows, err := s.r.mailboxes.Find(ctx, ablage.Query{Where: ablage.Eq("backup_excluded", true),
		OrderBy: []ablage.Order{ablage.Asc("storage_id")}})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, m := range rows {
		out = append(out, m.StorageID)
	}
	return out, nil
}
