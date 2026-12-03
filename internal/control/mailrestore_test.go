package control

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
)

// The list of a mailbox's backups is kept for a moment: listing reads
// every target.
func TestMailboxBackupListIsKept(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	info, _ := w.mailbox("info")
	a, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: localTarget(t), Retention: &BackupRetention{Last: 5}})
	if err != nil {
		t.Fatal(err)
	}
	if !w.svc.runBackup(ctx, a.Target.ID, triggerManual, time.Time{}) {
		t.Fatal("not run")
	}
	list, err := w.svc.MailboxBackupList(ctx, admin, info)
	if err != nil || len(list.Backups) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	w.svc.runBackup(ctx, a.Target.ID, triggerManual, time.Time{})
	if list, _ := w.svc.MailboxBackupList(ctx, admin, info); len(list.Backups) != 1 {
		t.Fatalf("not kept: %+v", list)
	}
	now := time.Now().Add(time.Minute)
	w.svc.now = func() time.Time { return now }
	if list, _ := w.svc.MailboxBackupList(ctx, admin, info); len(list.Backups) != 2 {
		t.Fatalf("not listed again: %+v", list)
	}
}

// Restores need an admin, a valid backup and a folder name that works;
// a mailbox without a restore has none to show or cancel.
func TestMailRestoreChecks(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	info, _ := w.mailbox("info")
	if v, err := w.svc.MailRestoreOf(ctx, admin, info); err != nil || v != nil {
		t.Fatalf("%+v %v", v, err)
	}
	if err := w.svc.CancelMailRestore(ctx, admin, info); KindOf(err) != NotFound {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := w.svc.MailboxBackupList(ctx, nobody, info); KindOf(err) != Unauthenticated {
		t.Fatalf("nobody: %v", err)
	}
	if _, err := w.svc.RestoreMailbox(ctx, System, info, MailRestoreInput{Target: "x", Snapshot: "y"}); KindOf(err) != Forbidden {
		t.Fatalf("system: %v", err)
	}
	for _, in := range []MailRestoreInput{
		{Target: "x"},
		{Target: "x", Snapshot: "20261128T030000Z-0123456789abcdef", Folder: "a/b"},
		{Target: "x", Snapshot: "20261128T030000Z-0123456789abcdef", Folder: strings.Repeat("ä", 101)},
		{Target: "x", Snapshot: "20261128T030000Z-0123456789abcdef", Folder: "inbox"},
	} {
		if _, err := w.svc.RestoreMailbox(ctx, admin, info, in); KindOf(err) != Invalid {
			t.Errorf("%+v: %v", in, err)
		}
	}
	if _, err := w.svc.RestoreMailbox(ctx, admin, info, MailRestoreInput{Target: "x", Snapshot: "20261128T030000Z-0123456789abcdef"}); KindOf(err) != NotFound {
		t.Fatalf("unknown target: %v", err)
	}
	a, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: localTarget(t)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.RestoreMailbox(ctx, admin, info, MailRestoreInput{Target: a.Target.ID, Snapshot: "nonsense"}); KindOf(err) != NotFound {
		t.Fatalf("bad snapshot: %v", err)
	}
	if _, err := w.svc.RestoreMailbox(ctx, admin, info, MailRestoreInput{Target: a.Target.ID, Snapshot: "20200101T030000Z-0123456789abcdef"}); KindOf(err) != Invalid {
		t.Fatalf("before the mailbox: %v", err)
	}
	if n, err := w.svc.restoreFolderName(""); err != nil || !strings.HasPrefix(n, "Restored ") {
		t.Fatalf("%q %v", n, err)
	}
}

// Progress names the part under way and those done, at the start of every
// part and at most every second within one.
func TestBackupProgress(t *testing.T) {
	now := time.Now()
	var got []BackupProgress
	p := &progressTracker{report: func(b BackupProgress) { got = append(got, b) }, now: func() time.Time { return now }}
	p.update(repo.BackupProgress{Part: "ownmail.db", Files: 1})
	p.update(repo.BackupProgress{Part: "secret.key", Files: 2})
	p.update(repo.BackupProgress{Part: "mail", Files: 3})
	p.update(repo.BackupProgress{Part: "mail", Files: 4})
	now = now.Add(2 * time.Second)
	p.update(repo.BackupProgress{Part: "mail", Files: 5})
	p.update(repo.BackupProgress{Part: "tls", Files: 6})
	if len(got) != 4 || got[0].Part != "server" || got[1].Part != "mail" || !slices.Equal(got[1].Done, []string{"server"}) ||
		got[2].Files != 5 || got[3].Part != "certificates" || !slices.Equal(got[3].Done, []string{"server", "mail"}) {
		t.Fatalf("%+v", got)
	}
}

// A backup under way shows in the target with its progress.
func TestBackupRunningView(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	a, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: localTarget(t)})
	if err != nil {
		t.Fatal(err)
	}
	r := &w.svc.backups.run
	r.mu.Lock()
	r.running = &runningBackup{target: a.Target.ID, trigger: triggerManual, startedAt: time.Now(), cancel: func() {},
		progress: &BackupProgress{Part: "mail", Done: []string{"server"}, Files: 7}}
	r.mu.Unlock()
	v, err := w.svc.BackupTarget(ctx, admin, a.Target.ID)
	if err != nil || v.Running == nil || v.Running.Progress == nil || v.Running.Progress.Files != 7 || v.Requested {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := w.svc.RunBackupNow(ctx, admin, a.Target.ID); KindOf(err) != Conflict {
		t.Fatalf("while it runs: %v", err)
	}
	r.mu.Lock()
	r.running = nil
	r.mu.Unlock()
}
