package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danielgtmn/panzerschrank"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/danielgtmn/ownmail/internal/backup"
	"github.com/danielgtmn/ownmail/internal/control"
	"github.com/danielgtmn/ownmail/internal/store"
)

// newBackupEnv is an env whose service backs up a data directory, with
// one target (a folder) added by the admin. It returns the target's id and
// the recovery key handed out when it was added.
func newBackupEnv(t *testing.T) (*env, string, string) {
	t.Helper()
	data := t.TempDir()
	for _, d := range []string{"mail", "tls"} {
		if err := os.Mkdir(filepath.Join(data, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Open(filepath.Join(data, backup.DBFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	box, err := panzerschrank.OpenKeyFile(filepath.Join(data, panzerschrank.KeyFile))
	if err != nil {
		t.Fatal(err)
	}
	e := newEnvWith(t, control.Config{Store: st, Secrets: box, Mail: &fakeMail{}, DataDir: data})
	added, err := e.svc.AddBackupTarget(context.Background(), e.admin, control.BackupTargetInput{Name: "Disk",
		Settings: control.BackupTargetSettings{Type: "local", Dir: t.TempDir()}, Schedule: &control.BackupSchedule{Times: []string{}}})
	if err != nil {
		t.Fatal(err)
	}
	if added.RecoveryKey == "" {
		t.Fatal("no recovery key handed out")
	}
	return e, added.Target.ID, added.RecoveryKey
}

// startBackups runs the backup loop until the test ends.
func (e *env) startBackups(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		e.svc.RunBackups(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
}

// rawOutput runs a tool and returns its whole answer as JSON.
func rawOutput(t *testing.T, cs *sdk.ClientSession, name string, args map[string]any) string {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	b, _ := json.Marshal(res)
	return string(b)
}

func TestBackupTools(t *testing.T) {
	e, target, key := newBackupEnv(t)
	e.startBackups(t)
	ctx := context.Background()
	r := e.connect(t, e.read)
	w := e.connect(t, e.write)

	// A read-only token sees the targets, but cannot start a backup.
	st := run[backupStatusOutput](t, r, "backup_status", nil)
	if len(st.Targets) != 1 || st.Targets[0].ID != target || st.Targets[0].Type != "local" || st.Targets[0].Description == "" ||
		!st.RecoveryKeyUnconfirmed || st.Targets[0].LastRun != nil || len(st.Targets[0].Parts) == 0 {
		t.Fatalf("status: %+v", st)
	}
	if msg := failing(t, r, "run_backup_now", map[string]any{"target": target}); !strings.Contains(msg, "only read") {
		t.Fatalf("backup with read token: %s", msg)
	}
	if out := run[backupRunsOutput](t, r, "list_backup_runs", map[string]any{"target": target}); len(out.Runs) != 0 {
		t.Fatalf("runs before: %+v", out)
	}

	// A token that may change starts one.
	started := run[runBackupOutput](t, w, "run_backup_now", map[string]any{"target": target})
	if started.Target.ID != target || !(started.Target.Requested || started.Target.Running || started.Target.LastRun != nil) {
		t.Fatalf("started: %+v", started)
	}
	var runs backupRunsOutput
	deadline := time.Now().Add(30 * time.Second)
	for {
		runs = run[backupRunsOutput](t, r, "list_backup_runs", map[string]any{"target": target, "limit": 5})
		if len(runs.Runs) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no run after 30 s")
		}
		time.Sleep(20 * time.Millisecond)
	}
	got := runs.Runs[0]
	if got.Status != "succeeded" || got.Trigger != "manual" || got.SnapshotID == "" || len(got.Parts) == 0 {
		t.Fatalf("run: %+v", got)
	}
	snaps := run[backupSnapshotsOutput](t, r, "list_backup_snapshots", map[string]any{"target": target})
	if len(snaps.Snapshots) != 1 || snaps.Snapshots[0].ID != got.SnapshotID || snaps.Snapshots[0].Files == 0 {
		t.Fatalf("snapshots: %+v", snaps)
	}
	if st := run[backupStatusOutput](t, r, "backup_status", nil); st.Targets[0].LastSuccess == nil || st.Targets[0].LastSuccess.ID != got.ID {
		t.Fatalf("status after: %+v", st)
	}

	// Leaving a mailbox out needs a token that may change; repeating it
	// changes nothing.
	run[mailDomainOutput](t, w, "enable_mail_domain", map[string]any{"domain": "example.com"})
	anna := run[createdMailboxOutput](t, w, "create_mailbox", map[string]any{"domain": "example.com", "local_part": "anna"}).Mailbox
	if msg := failing(t, r, "set_mailbox_backup_excluded", map[string]any{"id": anna.ID, "excluded": true}); !strings.Contains(msg, "only read") {
		t.Fatalf("exclude with read token: %s", msg)
	}
	for range 2 {
		ex := run[mailboxBackupExclusionOutput](t, w, "set_mailbox_backup_excluded", map[string]any{"id": anna.ID, "excluded": true})
		if !ex.BackupExcluded || !ex.BackupExclusionOffered || ex.Mailbox.ID != anna.ID {
			t.Fatalf("excluded: %+v", ex)
		}
	}
	if ex := run[mailboxBackupExclusionOutput](t, w, "set_mailbox_backup_excluded", map[string]any{"id": anna.ID, "excluded": false}); ex.BackupExcluded {
		t.Fatalf("included: %+v", ex)
	}

	// No restore was started; there is none to show.
	if out := run[mailRestoreOutput](t, r, "get_mailbox_restore", map[string]any{"id": anna.ID}); out.Restore != nil {
		t.Fatalf("restore: %+v", out)
	}
	// A restore can't be started with a token, also not past the tools.
	if _, err := e.svc.RestoreMailbox(ctx, actorOf(t, e, e.write), anna.ID, control.MailRestoreInput{Target: target, Snapshot: got.SnapshotID}); control.KindOf(err) != control.Forbidden {
		t.Fatalf("restore with token: %v", err)
	}

	// Nothing a tool answers holds the recovery key.
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"backup_status", nil},
		{"list_backup_runs", map[string]any{"target": target}},
		{"list_backup_snapshots", map[string]any{"target": target}},
		{"run_backup_now", map[string]any{"target": "missing"}},
	} {
		if out := rawOutput(t, w, tc.name, tc.args); strings.Contains(out, key) || strings.Contains(strings.ToLower(out), "recovery_key\":\"") {
			t.Fatalf("%s shows the recovery key: %s", tc.name, out)
		}
	}
}

// actorOf is the actor of a token.
func actorOf(t *testing.T, e *env, token string) control.Actor {
	t.Helper()
	a, err := e.svc.TokenActor(context.Background(), token)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TestBackupToolsWithoutBackups: a server that cannot back up answers
// with an empty list and refuses to start one.
func TestBackupToolsWithoutBackups(t *testing.T) {
	e := newEnv(t)
	cs := e.connect(t, e.write)
	if st := run[backupStatusOutput](t, cs, "backup_status", nil); len(st.Targets) != 0 {
		t.Fatalf("status: %+v", st)
	}
	failing(t, cs, "run_backup_now", map[string]any{"target": "missing"})
}
