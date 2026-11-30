package store

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestBackupTargetsRunsAndKey(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		u, err := s.CreateAdmin(ctx, "alice@example.org", signInUser(t, s, "alice@example.org"), true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddBackupTarget(ctx, BackupTarget{Name: "x"}, ""); !errors.Is(err, ErrInvalid) {
			t.Fatalf("incomplete: %v", err)
		}
		if _, err := s.AddBackupTarget(ctx, BackupTarget{Name: "x", Kind: "s3", RepositoryID: "r", RestoreOnly: true}, ""); !errors.Is(err, ErrInvalid) {
			t.Fatalf("restore-only without a key: %v", err)
		}
		a, err := s.AddBackupTarget(ctx, BackupTarget{Name: "S3", Kind: "s3", Settings: `{"type":"s3"}`, Credentials: []byte("sealed"),
			RepositoryID: "r1", Schedule: "03:00", KeepDaily: 7, AlertDays: 3}, u.ID)
		if err != nil || a.ID == "" || a.CreatedBy != "alice@example.org" || string(a.Credentials) != "sealed" || a.KeepDaily != 7 || a.RestoreOnly {
			t.Fatalf("%+v %v", a, err)
		}
		if _, err := s.AddBackupTarget(ctx, BackupTarget{Name: "S3", Kind: "s3", RepositoryID: "r2"}, ""); !errors.Is(err, ErrConflict) {
			t.Fatalf("same name: %v", err)
		}
		b, err := s.AddBackupTarget(ctx, BackupTarget{Name: "Box", Kind: "sftp", RepositoryID: "r2", RestoreOnly: true, RecoveryKey: []byte("k")}, "")
		if err != nil || !b.RestoreOnly || string(b.RecoveryKey) != "k" {
			t.Fatalf("%+v %v", b, err)
		}
		list, err := s.BackupTargets(ctx)
		if err != nil || len(list) != 2 || list[0].Name != "Box" {
			t.Fatalf("%+v %v", list, err)
		}
		now := time.Unix(1_800_000_000, 0)
		a, err = s.UpdateBackupTarget(ctx, a.ID, func(t *BackupTarget) error {
			t.Schedule, t.KeepLast, t.DueFrom, t.RepositoryID, t.RestoreOnly = "01:00 13:00", 2, &now, "changed", true
			return nil
		})
		if err != nil || a.Schedule != "01:00 13:00" || a.KeepLast != 2 || a.DueFrom == nil || !a.DueFrom.Equal(now) ||
			a.RepositoryID != "r1" || a.RestoreOnly {
			t.Fatalf("%+v %v", a, err)
		}
		if _, err := s.UpdateBackupTarget(ctx, b.ID, func(t *BackupTarget) error { t.Name = "S3"; return nil }); !errors.Is(err, ErrConflict) {
			t.Fatalf("rename onto another: %v", err)
		}
		if _, err := s.UpdateBackupTarget(ctx, "nope", func(*BackupTarget) error { return nil }); !errors.Is(err, ErrNotFound) {
			t.Fatalf("unknown: %v", err)
		}

		// Runs: once each, the newest kept, unknown targets skipped.
		run := func(i int, target, status string) BackupRun {
			at := now.Add(time.Duration(i) * time.Hour)
			return BackupRun{ID: fmt.Sprintf("%032d", i), TargetID: target, Trigger: "schedule", Status: status, StartedAt: at, FinishedAt: at,
				Parts: []BackupRunPart{{Name: "server", Files: 2, Bytes: 10}}, ExcludedMailboxes: i}
		}
		for i := 1; i <= 5; i++ {
			status := BackupSucceeded
			if i >= 4 {
				status = BackupFailed
			}
			if added, err := s.AddBackupRun(ctx, run(i, a.ID, status), 3); err != nil || !added {
				t.Fatalf("run %d: %v %v", i, added, err)
			}
		}
		if added, err := s.AddBackupRun(ctx, run(5, a.ID, BackupFailed), 3); err != nil || added {
			t.Fatalf("again: %v %v", added, err)
		}
		if added, err := s.AddBackupRun(ctx, run(9, "gone", BackupFailed), 3); err != nil || added {
			t.Fatalf("unknown target: %v %v", added, err)
		}
		if _, err := s.AddBackupRun(ctx, BackupRun{ID: "x", TargetID: a.ID, Status: "maybe"}, 3); !errors.Is(err, ErrInvalid) {
			t.Fatalf("bad status: %v", err)
		}
		runs, err := s.BackupRuns(ctx, a.ID, 10)
		if err != nil || len(runs) != 3 || runs[0].ID != fmt.Sprintf("%032d", 5) || runs[0].ExcludedMailboxes != 5 ||
			len(runs[0].Parts) != 1 || runs[0].Parts[0].Files != 2 {
			t.Fatalf("%+v %v", runs, err)
		}
		last, lastOK, err := s.LastBackupRuns(ctx, []string{a.ID, b.ID})
		if err != nil || last[a.ID].ID != fmt.Sprintf("%032d", 5) || lastOK[a.ID].ID != fmt.Sprintf("%032d", 3) ||
			last[b.ID] != nil || lastOK[b.ID] != nil {
			t.Fatalf("%v %v %v", last, lastOK, err)
		}

		// Removing a target removes its runs.
		if err := s.DeleteBackupTarget(ctx, a.ID); err != nil {
			t.Fatal(err)
		}
		if runs, _ := s.BackupRuns(ctx, a.ID, 10); len(runs) != 0 {
			t.Fatalf("runs left: %d", len(runs))
		}
		if err := s.DeleteBackupTarget(ctx, a.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("twice: %v", err)
		}

		// The recovery key: stored once, shown flag.
		if _, _, err := s.BackupKey(ctx); !errors.Is(err, ErrNotFound) {
			t.Fatalf("no key yet: %v", err)
		}
		if err := s.MarkBackupKeyShown(ctx); !errors.Is(err, ErrNotFound) {
			t.Fatalf("mark without key: %v", err)
		}
		if err := s.PutBackupKey(ctx, []byte("k1")); err != nil {
			t.Fatal(err)
		}
		if err := s.PutBackupKey(ctx, []byte("k2")); !errors.Is(err, ErrConflict) {
			t.Fatalf("second key: %v", err)
		}
		if k, shown, err := s.BackupKey(ctx); err != nil || string(k) != "k1" || shown {
			t.Fatalf("%q %v %v", k, shown, err)
		}
		if err := s.MarkBackupKeyShown(ctx); err != nil {
			t.Fatal(err)
		}
		if _, shown, _ := s.BackupKey(ctx); !shown {
			t.Fatal("not shown")
		}

		// A removed admin leaves the target without a creator.
		if err := s.DeleteAdmin(ctx, u.ID); err == nil {
			if got, err := s.BackupTarget(ctx, b.ID); err != nil || got.CreatedBy != "" {
				t.Fatalf("%+v %v", got, err)
			}
		}
	})
}

func TestBackupExcludedMailboxes(t *testing.T) {
	eachStore(t, func(t *testing.T, s *Store) {
		if _, err := s.CreateMailDomain(ctx, "example.com", dkim("op202611"), 0); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for i, l := range []string{"a", "b", "c"} {
			m, err := s.CreateMailbox(ctx, Mailbox{StorageID: fmt.Sprintf("%031d%d", 0, i), Domain: "example.com", LocalPart: l,
				PasswordHash: "h", QuotaBytes: 1 << 30, SendPerHour: 10, SendPerDay: 10}, 0)
			if err != nil {
				t.Fatal(err)
			}
			ids = append(ids, m.ID)
		}
		if got, err := s.BackupExcludedMailboxes(ctx); err != nil || len(got) != 0 {
			t.Fatalf("%v %v", got, err)
		}
		if err := s.SetMailboxBackupExcluded(ctx, ids[2], true); err != nil {
			t.Fatal(err)
		}
		if err := s.SetMailboxBackupExcluded(ctx, ids[0], true); err != nil {
			t.Fatal(err)
		}
		got, err := s.BackupExcludedMailboxes(ctx)
		if err != nil || len(got) != 2 || got[0] != fmt.Sprintf("%031d0", 0) || got[1] != fmt.Sprintf("%031d2", 0) {
			t.Fatalf("%v %v", got, err)
		}
	})
}
