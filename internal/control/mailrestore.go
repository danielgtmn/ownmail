package control

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/backup/target"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Restoring one mailbox from a backup (#9).
//
// Who may: admins of the whole server (backups are the server's, so an
// admin of some domains does not restore from them). A mailbox the actor
// may not see is "not found".
//
// How the mail gets there: OwnMail never writes into the mail service's
// data. It fetches the mailbox's messages and the snapshot's mail index
// from the target (backup.RestoreMailbox) into a work folder below the
// data directory and writes a zip in the form of the mail service's own
// export, with every folder below one new folder ("Restored 2026-11-28/
// INBOX", …) and the flags and received dates of the backup. It then hands
// the zip to the mail service's import of uploaded files (CreateUpload,
// UploadPart, ResumeImport) and follows that import to its end. Nothing in
// the mailbox is overwritten or deleted: the import only adds messages,
// and a message already restored into the same folder is skipped.
//
// The mailbox in the backup is found by its storage id on this server's
// own targets, and by its address (in the snapshot's mail/config.json) on
// a target with backups of another server, whose storage ids differ.
//
// The job runs in the background and lives in memory: after a restart it
// is gone from the mailbox page, but an import that had started goes on
// in the mail service and shows in the mailbox's imports.

// Limits of restores.
const (
	// maxMailRestores run at once on the server.
	maxMailRestores = 2
	// mailRestoreTimeout bounds one restore up to the start of the import.
	mailRestoreTimeout = 24 * time.Hour
	// maxRestoreFolderName bounds the name of the new folder (characters
	// and bytes: folders below it need room in the 255 bytes of a name).
	maxRestoreFolderName      = 100
	maxRestoreFolderNameBytes = 200
	// mailboxBackupListFresh is how long a mailbox's list of backups is
	// kept: listing reads every target.
	mailboxBackupListFresh = 30 * time.Second
	// maxSnapshotMailboxes is how many snapshots' lists of mailboxes are
	// kept (a snapshot never changes).
	maxSnapshotMailboxes = 256
	// restoreWorkDir is the work folder of restores below the data
	// directory.
	restoreWorkDir = "tmp-restore"
)

// mailRestorePoll is how often the import is looked at (a variable for
// tests).
var mailRestorePoll = 2 * time.Second

// States of a restore.
const (
	RestoreFetching  = "fetching"  // the mail is fetched from the backup
	RestoreHandover  = "handover"  // the mail is handed to the mail server
	RestoreImporting = "importing" // the mail server puts it into the mailbox
	RestoreDone      = "done"
	RestoreFailed    = "failed"
	RestoreCancelled = "cancelled"
)

// MailboxBackup is a backup that holds a mailbox's mail.
type MailboxBackup struct {
	Target     string    `json:"target"`
	TargetName string    `json:"target_name"`
	Snapshot   string    `json:"snapshot"`
	Time       time.Time `json:"time"`
	// OtherServer: the backup is from another server (a restore-only
	// target); the mailbox was found there by its address.
	OtherServer bool `json:"other_server"`
}

// MailboxBackups are the backups a mailbox can be restored from, newest
// first, and the targets that could not be read.
type MailboxBackups struct {
	Backups     []MailboxBackup       `json:"backups"`
	Unavailable []MailboxBackupTarget `json:"unavailable"`
}

// MailboxBackupTarget is a target whose backups could not be listed.
type MailboxBackupTarget struct {
	Target     string `json:"target"`
	TargetName string `json:"target_name"`
	Error      string `json:"error"`
}

// MailRestoreInput starts a restore. Folder is the name of the new folder;
// empty: "Restored <date>".
type MailRestoreInput struct {
	Target   string `json:"target"`
	Snapshot string `json:"snapshot"`
	Folder   string `json:"folder"`
}

// MailRestore is a restore as callers see it.
type MailRestore struct {
	ID           string    `json:"id"`
	Address      string    `json:"address"`
	State        string    `json:"state"`
	Target       string    `json:"target"`
	TargetName   string    `json:"target_name"`
	Snapshot     string    `json:"snapshot"`
	SnapshotTime time.Time `json:"snapshot_time"`
	Folder       string    `json:"folder"`
	// Fetched and FetchedBytes: messages fetched from the backup so far.
	Fetched      int   `json:"fetched"`
	FetchedBytes int64 `json:"fetched_bytes"`
	// Size is the size of what is handed to the mail server, Sent how much
	// of it is there.
	Size int64 `json:"size"`
	Sent int64 `json:"sent"`
	// Import is the mail server's import job (its id, counts and folders),
	// once there is one.
	Import *MailImport `json:"import"`
	// Messages is how many messages are restored in all; Copied, Skipped
	// (already in the folder) and Failed count them as the import goes.
	Messages int `json:"messages"`
	Copied   int `json:"copied"`
	Skipped  int `json:"skipped"`
	Failed   int `json:"failed"`
	// LeftOut: messages of the backup that were left out (flagged as
	// deleted, or too large).
	LeftOut int `json:"left_out"`
	// Renamed: folders that got another name than in the backup, as theirs
	// was taken or too long below the new folder.
	Renamed int `json:"renamed"`
	// NoIndex: the backup's mail index could not be read; the messages
	// went into INBOX without their flags.
	NoIndex    bool       `json:"no_index"`
	Error      string     `json:"error"`
	StartedBy  string     `json:"started_by"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// mailRestores are the restores since the start, the last one per
// mailbox.
type mailRestores struct {
	mu   sync.Mutex
	jobs map[string]*mailRestoreJob // by mailbox id
}

type mailRestoreJob struct {
	mu     sync.Mutex
	view   MailRestore
	cancel context.CancelFunc
	// cancelledBy is who cancelled the restore (set before cancel).
	cancelledBy string
}

func (j *mailRestoreJob) snapshot() MailRestore {
	j.mu.Lock()
	defer j.mu.Unlock()
	v := j.view
	if v.Import != nil {
		imp := *v.Import
		v.Import = &imp
	}
	return v
}

func (j *mailRestoreJob) update(fn func(v *MailRestore)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	fn(&j.view)
}

func (j *mailRestoreJob) finished() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.view.FinishedAt != nil
}

// restoreMailbox checks that the actor may restore into the mailbox and
// that restores work here.
func (s *Service) restoreMailbox(ctx context.Context, a Actor, id string, need transferNeed) (store.Mailbox, MailTransfer, error) {
	// Backups are the whole server's: an admin of some domains does not
	// see them, so neither restores from them.
	if _, err := s.visibleMailbox(ctx, a, id); err != nil {
		return store.Mailbox{}, nil, err
	}
	if !a.Admin {
		return store.Mailbox{}, nil, coded(Forbidden, "restore_whole_server", "only administrators who manage the whole server can restore from backups")
	}
	m, t, err := s.transferMailbox(ctx, a, id, need)
	if err != nil {
		return m, t, err
	}
	if s.backups.dataDir == "" || s.secrets == nil {
		return m, nil, coded(Conflict, "restore_unavailable", "restoring from backups is not available on this server")
	}
	return m, t, nil
}

// MailboxBackupList lists the backups a mailbox can be restored from: on
// this server's targets, the backups with mail taken after the mailbox was
// made (storage ids are never used twice, so exactly these can hold its
// mail; the restore itself says so if one does not); on targets with
// backups of another server, those whose mail settings name a mailbox of
// the same address.
func (s *Service) MailboxBackupList(ctx context.Context, a Actor, id string) (MailboxBackups, error) {
	out := MailboxBackups{Backups: []MailboxBackup{}, Unavailable: []MailboxBackupTarget{}}
	m, _, err := s.restoreMailbox(ctx, a, id, transferLook)
	if err != nil {
		return out, err
	}
	// One listing per mailbox at a time, kept for a moment: listing reads
	// every target.
	l := &s.backups.lists
	e := l.entry(m.ID, s.now())
	select {
	case e.busy <- struct{}{}:
	case <-ctx.Done():
		return out, ctx.Err()
	}
	defer func() { <-e.busy }()
	if !e.at.IsZero() && s.now().Sub(e.at) < mailboxBackupListFresh {
		return e.list.clone(), nil
	}
	out, err = s.listMailboxBackups(ctx, m)
	if err == nil {
		e.list, e.at = out.clone(), s.now()
	}
	return out, err
}

// listMailboxBackups reads the targets for MailboxBackupList.
func (s *Service) listMailboxBackups(ctx context.Context, m store.Mailbox) (MailboxBackups, error) {
	out := MailboxBackups{Backups: []MailboxBackup{}, Unavailable: []MailboxBackupTarget{}}
	targets, err := s.store.BackupTargets(ctx)
	if err != nil {
		return out, storeError(err)
	}
	addr := m.LocalPart + "@" + m.Domain
	for _, t := range targets {
		unavailable := func(msg string) {
			out.Unavailable = append(out.Unavailable, MailboxBackupTarget{Target: t.ID, TargetName: t.Name, Error: msg})
		}
		c, err := s.backupConfig(t)
		if err != nil {
			unavailable("the settings of this target cannot be read")
			continue
		}
		k, err := s.targetKey(ctx, t)
		if err != nil {
			unavailable("the recovery key of this target cannot be read")
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, backupListTimeout)
		list, err := s.targetMailboxBackups(lctx, t, c, k, m, addr)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			unavailable(backupFailure(err, c, k.Reveal()).Msg)
			continue
		}
		out.Backups = append(out.Backups, list...)
	}
	slices.SortStableFunc(out.Backups, func(x, y MailboxBackup) int { return y.Time.Compare(x.Time) })
	return out, nil
}

// targetMailboxBackups lists the backups on one target that hold the
// mailbox m (addr).
func (s *Service) targetMailboxBackups(ctx context.Context, t store.BackupTarget, c target.Config, k repo.RecoveryKey,
	m store.Mailbox, addr string) ([]MailboxBackup, error) {
	r, st, err := s.openRepo(ctx, c, k, false)
	if err != nil {
		return nil, err
	}
	defer st.Close()
	infos, err := r.Snapshots(ctx)
	if err != nil {
		return nil, err
	}
	var out []MailboxBackup
	for _, info := range infos {
		if !t.RestoreOnly && madeBefore(info.Time, m) {
			continue
		}
		sn, err := r.Snapshot(ctx, info.ID)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue // listed with its problem on the backup page
		}
		if !slices.Contains(sn.Parts, backup.MailDir) {
			continue
		}
		if t.RestoreOnly {
			sid, err := s.snapshotStorageID(ctx, r, t, info.ID, addr)
			if err != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				slog.Warn("the mail settings of a backup cannot be read", "target", t.Name, "backup", info.ID,
					"err", scrubBackupError(err.Error(), c, k.Reveal()))
				continue
			}
			if sid == "" {
				continue
			}
		}
		out = append(out, MailboxBackup{Target: t.ID, TargetName: t.Name, Snapshot: info.ID, Time: info.Time, OtherServer: t.RestoreOnly})
	}
	return out, nil
}

// snapshotStorageID returns the storage id of the mailbox addr in a
// snapshot of a restore-only target ("" if it has none), from the
// snapshot's mail settings, kept once read.
func (s *Service) snapshotStorageID(ctx context.Context, r *repo.Repo, t store.BackupTarget, snapshot, addr string) (string, error) {
	cache := &s.backups.snapMailboxes
	key := t.ID + "|" + t.RepositoryID + "|" + snapshot
	if ids, ok := cache.get(key); ok {
		return ids[strings.ToLower(addr)], nil
	}
	ids, err := backup.SnapshotMailboxes(ctx, r, snapshot)
	if err != nil {
		return "", err
	}
	cache.put(key, ids)
	return ids[strings.ToLower(addr)], nil
}

// snapshotMailboxes keeps the mailboxes (address → storage id) of
// snapshots once read.
type snapshotMailboxes struct {
	mu      sync.Mutex
	entries map[string]map[string]string
}

func (c *snapshotMailboxes) get(key string) (map[string]string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.entries[key]
	return v, ok
}

func (c *snapshotMailboxes) put(key string, ids map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]map[string]string{}
	}
	if len(c.entries) >= maxSnapshotMailboxes {
		for k := range c.entries {
			delete(c.entries, k)
			break
		}
	}
	c.entries[key] = ids
}

// mailboxBackupLists are the recent lists of backups, by mailbox.
type mailboxBackupLists struct {
	mu      sync.Mutex
	entries map[string]*mailboxBackupList
}

type mailboxBackupList struct {
	busy chan struct{} // holds one token while the list is made
	at   time.Time     // when list was made (zero: never)
	list MailboxBackups
}

// entry returns the entry of key, dropping entries that are old and idle.
func (l *mailboxBackupLists) entry(key string, now time.Time) *mailboxBackupList {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = map[string]*mailboxBackupList{}
	}
	for k, e := range l.entries {
		if k != key && len(e.busy) == 0 && now.Sub(e.at) >= mailboxBackupListFresh {
			delete(l.entries, k)
		}
	}
	e := l.entries[key]
	if e == nil {
		e = &mailboxBackupList{busy: make(chan struct{}, 1)}
		l.entries[key] = e
	}
	return e
}

func (b MailboxBackups) clone() MailboxBackups {
	return MailboxBackups{Backups: slices.Clone(b.Backups), Unavailable: slices.Clone(b.Unavailable)}
}

// restoreFolderName checks the name of the new folder; empty means
// "Restored <date>" with today's date.
func (s *Service) restoreFolderName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Restored " + s.now().Format("2006-01-02")
	}
	n, err := storage.NormalizeFolderName(name)
	switch {
	case err != nil || n != name || strings.ContainsAny(name, "*%") || strings.IndexFunc(name, isControl) >= 0:
		return "", coded(Invalid, "folder_name_invalid", "the folder name is not valid")
	case strings.Contains(name, storage.Separator):
		return "", coded(Invalid, "folder_name_separator", `the folder name must not contain "{char}"`, "char", string(storage.Separator))
	case strings.EqualFold(name, storage.Inbox):
		return "", coded(Invalid, "folder_name_inbox", "choose another name than INBOX for the new folder")
	case len([]rune(name)) > maxRestoreFolderName || len(name) > maxRestoreFolderNameBytes:
		return "", coded(Invalid, "folder_name_too_long", "the folder name is too long (at most {max} characters)", "max", strconv.Itoa(maxRestoreFolderName))
	}
	return name, nil
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) }

// RestoreMailbox starts restoring a mailbox's mail from a backup into a new
// folder. It returns once the work has started.
func (s *Service) RestoreMailbox(ctx context.Context, a Actor, id string, in MailRestoreInput) (MailRestore, error) {
	m, t, err := s.restoreMailbox(ctx, a, id, transferMoveMail)
	if err != nil {
		return MailRestore{}, err
	}
	folder, err := s.restoreFolderName(in.Folder)
	if err != nil {
		return MailRestore{}, err
	}
	if in.Target == "" || in.Snapshot == "" {
		return MailRestore{}, coded(Invalid, "restore_backup_needed", "choose a backup to restore from")
	}
	bt, err := s.store.BackupTarget(ctx, in.Target)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return MailRestore{}, coded(NotFound, "target_not_found", "backup target not found")
		}
		return MailRestore{}, storeError(err)
	}
	snapTime, ok := snapshotTime(in.Snapshot)
	if !ok {
		return MailRestore{}, coded(NotFound, "backup_not_found", "backup not found")
	}
	if !bt.RestoreOnly && madeBefore(snapTime, m) {
		return MailRestore{}, coded(Invalid, "backup_before_mailbox", "this backup was made before the mailbox existed")
	}
	c, err := s.backupConfig(bt)
	if err != nil {
		return MailRestore{}, newError(Internal, err)
	}
	k, err := s.targetKey(ctx, bt)
	if err != nil {
		return MailRestore{}, newError(Internal, err)
	}

	r := &s.backups.restores
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.jobs == nil {
		r.jobs = map[string]*mailRestoreJob{}
	}
	running := 0
	for mid, j := range r.jobs {
		if j.finished() {
			continue
		}
		if mid == m.ID {
			return MailRestore{}, coded(Conflict, "restore_running", "a restore of this mailbox is under way")
		}
		running++
	}
	if running >= maxMailRestores {
		return MailRestore{}, coded(Throttled, "restores_busy", "other restores are under way; try again later")
	}
	if err := s.beginImport(a); err != nil {
		return MailRestore{}, err
	}
	jctx, cancel := context.WithCancel(context.Background())
	job := &mailRestoreJob{cancel: cancel, view: MailRestore{
		ID: newRunID(), Address: m.LocalPart + "@" + m.Domain, State: RestoreFetching,
		Target: bt.ID, TargetName: bt.Name, Snapshot: in.Snapshot, SnapshotTime: snapTime, Folder: folder,
		StartedBy: a.Name, StartedAt: s.now().UTC(),
	}}
	r.jobs[m.ID] = job
	from := "the backup"
	if bt.RestoreOnly {
		from = "the backup of another server"
	}
	s.record(ctx, a, "mail.mailbox.restore-started", job.view.Address,
		fmt.Sprintf("from %s of %s on %s into the folder %q", from, snapTime.UTC().Format(time.RFC3339), bt.Name, folder))
	go s.runMailRestore(jctx, a, m, t, bt, c, k, job)
	return job.snapshot(), nil
}

// snapshotTime reads the time from a snapshot id ("20060102T150405Z-<16 hex>").
func snapshotTime(id string) (time.Time, bool) {
	ts, rnd, ok := strings.Cut(id, "-")
	if !ok || len(rnd) != 16 || strings.Trim(rnd, "0123456789abcdef") != "" {
		return time.Time{}, false
	}
	t, err := time.Parse("20060102T150405Z", ts)
	if err != nil || t.Format("20060102T150405Z") != ts {
		return time.Time{}, false
	}
	return t, true
}

// MailRestoreOf returns the restore under way or the last one of a mailbox
// (nil: none since the start).
func (s *Service) MailRestoreOf(ctx context.Context, a Actor, id string) (*MailRestore, error) {
	m, err := s.visibleMailbox(ctx, a, id)
	if err != nil {
		return nil, err
	}
	r := &s.backups.restores
	r.mu.Lock()
	job := r.jobs[m.ID]
	r.mu.Unlock()
	if job == nil {
		return nil, nil
	}
	v := job.snapshot()
	return &v, nil
}

// CancelMailRestore stops a restore under way. What the mail server put
// into the mailbox already stays.
func (s *Service) CancelMailRestore(ctx context.Context, a Actor, id string) error {
	m, err := s.visibleMailbox(ctx, a, id)
	if err != nil {
		return err
	}
	if err := needMailWrite(a); err != nil {
		return err
	}
	r := &s.backups.restores
	r.mu.Lock()
	job := r.jobs[m.ID]
	r.mu.Unlock()
	if job == nil {
		return coded(NotFound, "restore_none", "no restore of this mailbox is under way")
	}
	// Checked and marked at once, so a restore that just finished is not
	// marked as cancelled.
	job.mu.Lock()
	running := job.view.FinishedAt == nil
	if running && job.cancelledBy == "" {
		job.cancelledBy = a.Name
	}
	job.mu.Unlock()
	if !running {
		return coded(NotFound, "restore_none", "no restore of this mailbox is under way")
	}
	job.cancel()
	return nil
}

// runMailRestore does the work of a restore in the background.
func (s *Service) runMailRestore(ctx context.Context, a Actor, m store.Mailbox, t MailTransfer, bt store.BackupTarget,
	c target.Config, k repo.RecoveryKey, job *mailRestoreJob) {
	defer job.cancel()
	err := s.mailRestoreSteps(ctx, m, t, bt, c, k, job)
	now := s.now().UTC()
	state := RestoreDone
	if err != nil {
		state = RestoreFailed
		if ctx.Err() != nil {
			state = RestoreCancelled
		}
	}
	errText := ""
	if state == RestoreFailed {
		errText = restoreErrorText(err, c, k)
		if backupCode(err) == codeNoMail {
			if cur, cerr := s.store.Mailbox(context.WithoutCancel(ctx), m.ID); cerr == nil && cur.BackupExcluded && !bt.RestoreOnly {
				errText = "this backup holds no mail of this mailbox: the mailbox is left out of backups"
			}
		}
	}
	job.mu.Lock()
	jv := &job.view
	jv.State, jv.FinishedAt, jv.Error = state, &now, errText
	if state == RestoreCancelled {
		jv.Error = "cancelled"
		if job.cancelledBy != "" {
			jv.Error = "cancelled by " + job.cancelledBy
		}
	}
	job.mu.Unlock()
	v := job.snapshot()
	detail := fmt.Sprintf("from the backup of %s on %s into the folder %q: %d copied, %d already there, %d failed",
		v.SnapshotTime.UTC().Format(time.RFC3339), v.TargetName, v.Folder, v.Copied, v.Skipped, v.Failed)
	action := "mail.mailbox.restored"
	switch state {
	case RestoreFailed:
		action, detail = "mail.mailbox.restore-failed", detail+": "+v.Error
	case RestoreCancelled:
		action = "mail.mailbox.restore-cancelled"
	}
	s.record(context.Background(), a, action, v.Address, detail)
	if state == RestoreFailed {
		slog.Warn("mailbox restore failed", "mailbox", v.Address, "err", v.Error)
	}
}

// restoreErrorText explains an error of a restore in plain words, without
// secrets or technical text.
func restoreErrorText(err error, c target.Config, k repo.RecoveryKey) string {
	var pe *Error
	if errors.As(err, &pe) {
		return pe.Msg
	}
	// Problems with the target in plain words; anything else only in
	// the server log, as the technical text it is.
	if code := backupCode(err); code != "" {
		return backupFailure(err, c, k.Reveal()).Msg
	}
	logTargetError("a mailbox restore failed", "", err.Error(), c, k.Reveal())
	return "the restore stopped; the server log has the details"
}

// restoreWork makes the work folder of one restore below the data
// directory.
func (s *Service) restoreWork() (string, error) {
	base := filepath.Join(s.backups.dataDir, restoreWorkDir)
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", err
	}
	return os.MkdirTemp(base, "mailrestore-")
}

func (s *Service) mailRestoreSteps(ctx context.Context, m store.Mailbox, t MailTransfer, bt store.BackupTarget,
	c target.Config, k repo.RecoveryKey, job *mailRestoreJob) error {
	v := job.snapshot()
	// The restore's own work folder, removed however the restore ends.
	work, err := s.restoreWork()
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	fctx, cancel := context.WithTimeout(ctx, mailRestoreTimeout)
	defer cancel()
	r, st, err := s.openRepo(fctx, c, k, false)
	if err != nil {
		return err
	}
	// Closed as soon as the mail is fetched, not held while it is imported.
	closeTarget := sync.OnceFunc(func() { st.Close() })
	defer closeTarget()
	sid := m.StorageID
	if bt.RestoreOnly {
		if sid, err = s.snapshotStorageID(fctx, r, bt, v.Snapshot, v.Address); err != nil {
			return err
		}
		if sid == "" {
			return withCode(codeNoMail, backup.ErrNoMailboxData)
		}
	}
	arch, err := backup.RestoreMailbox(fctx, r, backup.MailboxRequest{Snapshot: v.Snapshot, StorageID: sid, Folder: v.Folder, WorkDir: work},
		func(p backup.MailboxProgress) {
			job.update(func(v *MailRestore) { v.Fetched, v.FetchedBytes = p.Messages, p.Bytes })
		})
	if err != nil {
		return err
	}
	closeTarget()
	job.update(func(v *MailRestore) {
		v.Fetched, v.FetchedBytes, v.Size = arch.Messages, arch.Bytes, arch.Size
		v.LeftOut, v.NoIndex, v.Renamed = arch.Deleted+arch.TooLarge, arch.NoIndex, arch.Renamed
		v.State = RestoreHandover
	})
	if arch.Messages == 0 {
		return coded(Invalid, "backup_no_messages", "the backup holds no messages of this mailbox that could be restored")
	}
	f, err := openRestoreArchive(work, arch)
	if err != nil {
		return err
	}
	defer f.Close()

	// Hand it to the mail server's import of uploaded files.
	name := "restore-" + strings.NewReplacer(":", "", "-", "").Replace(v.SnapshotTime.UTC().Format("2006-01-02T15:04")) + ".zip"
	cctx, ccancel := context.WithTimeout(ctx, mailTimeout)
	ij, err := t.CreateUpload(cctx, m.StorageID, config.UploadRequest{Name: name, Size: arch.Size})
	ccancel()
	if err != nil {
		return transferError(err, "handing the mail to the mail server")
	}
	s.setRestoreImport(job, m, ij)
	cancelImport := func() {
		cctx, ccancel := context.WithTimeout(context.Background(), mailTimeout)
		defer ccancel()
		if err := t.CancelImport(cctx, m.StorageID, ij.ID); err != nil {
			slog.Warn("could not cancel the import of a restore", "err", err)
		}
	}
	for offset := int64(0); offset < arch.Size; {
		n := min(arch.Size-offset, int64(config.MaxUploadPart))
		got, err := t.UploadPart(ctx, m.StorageID, ij.ID, offset, io.NewSectionReader(f, offset, n), n)
		if err != nil {
			cancelImport()
			return transferError(err, "handing the mail to the mail server")
		}
		if got <= offset || got > arch.Size {
			cancelImport()
			return coded(Unavailable, "import_unexpected", "the mail server took the mail in an unexpected way")
		}
		offset = got
		job.update(func(v *MailRestore) { v.Sent = got })
	}
	f.Close()
	os.RemoveAll(work) // the mail server has it now
	job.update(func(v *MailRestore) { v.State = RestoreImporting })

	// The mail server reads the zip once, then the import starts with every
	// folder in it.
	ij, err = s.waitImport(ctx, t, m, job, ij.ID, func(j config.ImportJob) bool {
		return j.State != config.ImportUploading && j.State != config.ImportChecking
	})
	if err != nil {
		cancelImport()
		return err
	}
	if ij.State != config.ImportReady || ij.Check == nil {
		return importEnd(ij)
	}
	// Only what goes below the new folder: no name in the zip may lead
	// anywhere else (a special folder, for one).
	var folders []string
	for _, f := range ij.Check.Folders {
		if f.Local == v.Folder || strings.HasPrefix(f.Local, v.Folder+storage.Separator) {
			folders = append(folders, f.Remote)
		}
	}
	if len(folders) == 0 {
		cancelImport()
		return coded(Invalid, "backup_no_messages", "the backup holds no messages of this mailbox that could be restored")
	}
	cctx, ccancel = context.WithTimeout(ctx, mailTimeout)
	ij, err = t.ResumeImport(cctx, m.StorageID, ij.ID, config.ImportResume{Choices: config.ImportChoices{Folders: folders}})
	ccancel()
	if err != nil {
		cancelImport()
		return transferError(err, "starting the import")
	}
	s.setRestoreImport(job, m, ij)
	ij, err = s.waitImport(ctx, t, m, job, ij.ID, func(j config.ImportJob) bool { return config.ImportFinished(j.State) })
	if err != nil {
		cancelImport()
		return err
	}
	if ij.State != config.ImportDone {
		return importEnd(ij)
	}
	return nil
}

// importEnd explains an import that ended other than done.
func importEnd(j config.ImportJob) error {
	switch j.State {
	case config.ImportCancelled:
		return coded(Conflict, "import_cancelled", "the import was cancelled")
	case config.ImportFailed:
		if j.Error != "" {
			return errorf(Unavailable, "the mail server could not import the mail: %s", j.Error)
		}
		return coded(Unavailable, "import_failed", "the mail server could not import the mail")
	}
	return errorf(Unavailable, "the import stopped (%s)", j.State)
}

// setRestoreImport takes the import job's numbers into the restore.
func (s *Service) setRestoreImport(job *mailRestoreJob, m store.Mailbox, j config.ImportJob) {
	view := mailImportView(m, j)
	view.Failures = nil
	job.update(func(v *MailRestore) {
		v.Import = &view
		if j.Messages > 0 {
			v.Messages = j.Messages
		} else if j.Check != nil {
			v.Messages = j.Check.Messages
		}
		v.Copied, v.Skipped, v.Failed = j.Copied, j.Skipped, j.Failed
	})
}

// waitImport looks at the import until done says so; it gives up if the
// mail server cannot be reached for long.
func (s *Service) waitImport(ctx context.Context, t MailTransfer, m store.Mailbox, job *mailRestoreJob, id string,
	done func(config.ImportJob) bool) (config.ImportJob, error) {
	var lastOK = s.now()
	for {
		cctx, cancel := context.WithTimeout(ctx, mailTimeout)
		j, err := t.ImportJob(cctx, m.StorageID, id)
		cancel()
		if err == nil {
			lastOK = s.now()
			s.setRestoreImport(job, m, j)
			if done(j) {
				return j, nil
			}
		} else {
			var ce *config.Error
			if errors.As(err, &ce) && ce.Status == 404 {
				return j, coded(Conflict, "import_removed", "the import was removed from the mailbox")
			}
			if s.now().Sub(lastOK) > 30*time.Minute {
				return j, transferError(err, "following the import")
			}
		}
		select {
		case <-ctx.Done():
			return j, ctx.Err()
		case <-time.After(mailRestorePoll):
		}
	}
}

// openRestoreArchive opens the zip of a restore after checking that it is
// where it was to be written and has the size reported.
func openRestoreArchive(work string, arch *backup.MailboxArchive) (*os.File, error) {
	dir := filepath.Dir(arch.Zip)
	if filepath.Dir(dir) != filepath.Clean(work) || !strings.HasPrefix(filepath.Base(dir), "mailbox-") {
		return nil, errors.New("the restore wrote its result somewhere unexpected")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.OpenFile(filepath.Base(arch.Zip), os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() != arch.Size || arch.Size <= 0 || arch.Size > config.MaxImportBytes {
		f.Close()
		return nil, errors.New("the restored mail is not what the restore reported")
	}
	return f, nil
}

// madeBefore reports whether a backup taken at snap was made before the
// mailbox existed, so it cannot hold its mail. Snapshot names and
// created_at keep whole seconds; a second of margin covers the rounding.
// Listing and starting a restore use this one rule.
func madeBefore(snap time.Time, m store.Mailbox) bool {
	return snap.Before(m.CreatedAt.Add(-time.Second))
}
