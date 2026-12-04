package control

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/depot/local"
	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// restoreMail is the mail service with an import of uploaded files that
// reads the zip a restore hands it: once uploaded, the job is ready with
// the zip's folders; resumed, it is done with the messages of the chosen
// folders.
type restoreMail struct {
	*transferMail
	uploads map[string]*bytes.Buffer
}

func newRestoreMail() *restoreMail {
	return &restoreMail{transferMail: newTransferMail(&fakeMail{}), uploads: map[string]*bytes.Buffer{}}
}

func (r *restoreMail) UploadPart(_ context.Context, sid, id string, offset int64, part io.Reader, size int64) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, ok := r.jobs[id]
	if !ok || j.StorageID != sid {
		return 0, &config.Error{Status: 404, Msg: "unknown import"}
	}
	buf := r.uploads[id]
	if buf == nil {
		buf = &bytes.Buffer{}
		r.uploads[id] = buf
	}
	if int64(buf.Len()) != offset {
		return 0, &config.Error{Status: 409, Msg: "wrong offset"}
	}
	io.Copy(buf, io.LimitReader(part, size))
	if int64(buf.Len()) == j.FileSize {
		zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if err != nil {
			j.State, j.Error = config.ImportFailed, "not a zip"
		} else {
			j.State, j.Check = config.ImportReady, &config.ImportCheck{}
			for _, f := range zipManifest(zr) {
				j.Check.Folders = append(j.Check.Folders, config.ImportFolder{Remote: f.Name, Local: f.Name, Messages: f.Messages, Selected: true})
				j.Check.Messages += f.Messages
			}
		}
		r.jobs[id] = j
	}
	return int64(buf.Len()), nil
}

func (r *restoreMail) ResumeImport(_ context.Context, sid, id string, res config.ImportResume) (config.ImportJob, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resumes = append(r.resumes, res)
	j, ok := r.jobs[id]
	if !ok || j.StorageID != sid || j.State != config.ImportReady {
		return config.ImportJob{}, &config.Error{Status: 409, Msg: "not ready"}
	}
	j.State, j.Choices = config.ImportDone, res.Choices
	for _, f := range j.Check.Folders {
		if slices.Contains(res.Choices.Folders, f.Remote) {
			j.Messages += f.Messages
			j.Copied += f.Messages
		}
	}
	r.jobs[id] = j
	return j, nil
}

// upload returns the zip uploaded for the newest import of sid.
func (r *restoreMail) upload(t *testing.T, sid string) map[string]string {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	var last string
	for id, j := range r.jobs {
		if j.StorageID == sid && id > last {
			last = id
		}
	}
	buf := r.uploads[last]
	if buf == nil {
		t.Fatalf("nothing uploaded for %s", sid)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

type zipFolder struct {
	Name     string `json:"name"`
	Messages int    `json:"messages"`
}

func zipManifest(zr *zip.Reader) []zipFolder {
	for _, f := range zr.File {
		if f.Name != "manifest.json" {
			continue
		}
		rc, _ := f.Open()
		defer rc.Close()
		var m struct {
			Folders []zipFolder `json:"folders"`
		}
		json.NewDecoder(rc).Decode(&m)
		return m.Folders
	}
	return nil
}

// backupWorld is OwnMail on a data directory of its own (backups read it
// from disk) with one mail domain.
type backupWorld struct {
	t    *testing.T
	svc  *Service
	data string
	mail *restoreMail
}

const backupDomain = "example.com"

func newBackupWorld(t *testing.T) *backupWorld {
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
	rm := newRestoreMail()
	mx := &fakeMX{hosts: map[string][]string{}, errs: map[string]error{}}
	svc, err := New(context.Background(), Config{Store: st, Secrets: box, Mail: rm, Resolver: noAddrs{}, MXResolver: mx,
		Interfaces: func() ([]netip.Addr, error) { return nil, nil }, DataDir: data})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := svc.UpdateSettings(ctx, admin, SettingsUpdate{MailHost: strp(testMailHost)}); err != nil {
		t.Fatal(err)
	}
	mx.point(backupDomain, testMailHost)
	if _, err := svc.EnableMailDomain(ctx, admin, backupDomain); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "tls", "cert.pem"), []byte("not a real certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &backupWorld{t: t, svc: svc, data: data, mail: rm}
}

// mailbox adds a mailbox and returns its id and storage id.
func (w *backupWorld) mailbox(local string) (string, string) {
	w.t.Helper()
	m, err := w.svc.store.CreateMailbox(context.Background(), store.Mailbox{StorageID: newStorageID(), Domain: backupDomain, LocalPart: local,
		PasswordHash: testHash(), QuotaBytes: DefaultQuotaBytes, SendPerHour: 100, SendPerDay: 500}, 0)
	if err != nil {
		w.t.Fatal(err)
	}
	return m.ID, m.StorageID
}

// deliver puts a message into a mailbox's INBOX in the mail service's
// data of dir.
func deliver(t *testing.T, dir, sid, body string) {
	t.Helper()
	st, err := storage.Open(dir, storage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.Append(context.Background(), sid, "INBOX", strings.NewReader(body), storage.AppendOptions{Date: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

// localTarget is the settings of a new folder to back up to.
func localTarget(t *testing.T) BackupTargetSettings {
	return BackupTargetSettings{Type: "local", Dir: t.TempDir()}
}

// startBackups runs the backup loop until the test ends.
func (w *backupWorld) startBackups() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.svc.RunBackups(ctx)
	}()
	w.t.Cleanup(func() {
		cancel()
		<-done
	})
}

// waitRuns waits until the target has n runs and returns them.
func (w *backupWorld) waitRuns(id string, n int) []BackupRun {
	w.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		runs, err := w.svc.BackupRuns(context.Background(), admin, id, 0)
		if err != nil {
			w.t.Fatal(err)
		}
		if len(runs) >= n {
			return runs
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("%d runs after 30 s, want %d", len(runs), n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// waitRestore waits until the restore of a mailbox ended.
func (w *backupWorld) waitRestore(id string) MailRestore {
	w.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		v, err := w.svc.MailRestoreOf(context.Background(), admin, id)
		if err != nil {
			w.t.Fatal(err)
		}
		if v != nil && v.FinishedAt != nil {
			return *v
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("restore still under way: %+v", v)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func snapshotPaths(t *testing.T, dir string, key repo.RecoveryKey, snapshot string) []string {
	t.Helper()
	ctx := context.Background()
	st, err := local.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, err := repo.Open(ctx, st, key, repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sn, err := r.Snapshot(ctx, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for e, err := range sn.Entries(ctx) {
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Path)
	}
	return out
}

func hasPrefix(list []string, prefix string) bool {
	return slices.ContainsFunc(list, func(p string) bool { return strings.HasPrefix(p, prefix) })
}

// The whole way: a mailbox's message is backed up to a folder, the
// message is lost, and the mailbox is restored from the backup into a new
// folder through the mail service's import. A mailbox left out of backups
// is not in the backup.
func TestBackupAndRestoreMailbox(t *testing.T) {
	mailRestorePoll = 10 * time.Millisecond
	ctx := context.Background()
	w := newBackupWorld(t)
	w.startBackups()
	info, infoSID := w.mailbox("info")
	skip, skipSID := w.mailbox("skip")
	mailDir := filepath.Join(w.data, "mail")
	deliver(t, mailDir, infoSID, "Subject: keep me\r\n\r\nimportant\r\n")
	deliver(t, mailDir, skipSID, "Subject: secret\r\n\r\nnot backed up\r\n")

	// Not offered before a target backs up mail.
	if v, err := w.svc.MailboxOf(ctx, admin, skip); err != nil || v.BackupExclusionOffered {
		t.Fatalf("%+v %v", v, err)
	}
	settings := localTarget(t)
	added, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	if added.RecoveryKey == "" || added.Target.RestoreOnly || !slices.Equal(added.Target.Parts, backup.AllParts) ||
		added.Target.Schedule.Times[0] != "03:00" || added.Target.NextRun == nil || added.Target.Settings.Dir != settings.Dir {
		t.Fatalf("added %+v", added)
	}
	key, err := repo.ParseRecoveryKey(added.RecoveryKey)
	if err != nil {
		t.Fatal(err)
	}
	v, err := w.svc.SetMailboxBackupExcluded(ctx, admin, skip, true)
	if err != nil || !v.BackupExcluded || !v.BackupExclusionOffered {
		t.Fatalf("%+v %v", v, err)
	}
	if v, _ := w.svc.MailboxOf(ctx, admin, info); !v.BackupExclusionOffered || v.BackupExcluded {
		t.Fatalf("info: %+v", v)
	}
	// An access token never leaves a mailbox out (its mail would be lost
	// from every later backup).
	writer := Actor{UserID: admin.UserID, Name: admin.Name, Admin: true, Via: ViaToken, tokenName: "writer"}
	if _, err := w.svc.SetMailboxBackupExcluded(ctx, writer, info, true); KindOf(err) != Forbidden {
		t.Fatalf("token left a mailbox out: %v", err)
	}

	id := added.Target.ID
	if _, err := w.svc.RunBackupNow(ctx, admin, id); err != nil {
		t.Fatal(err)
	}
	runs := w.waitRuns(id, 1)
	r := runs[0]
	if r.Status != store.BackupSucceeded || r.Error != "" || r.Trigger != triggerManual || r.SnapshotID == "" || r.ExcludedMailboxes != 1 {
		t.Fatalf("run %+v", r)
	}
	var names []string
	for _, p := range r.Parts {
		names = append(names, p.Name)
	}
	if !slices.Equal(names, backup.AllParts) {
		t.Fatalf("parts %v", names)
	}
	paths := snapshotPaths(t, settings.Dir, key, r.SnapshotID)
	for _, want := range []string{backup.DBFile, backup.SecretKeyFile, "mail/mail.db", "tls/cert.pem", "mail/messages/" + infoSID + "/"} {
		if !hasPrefix(paths, want) {
			t.Errorf("the backup lacks %s: %v", want, paths)
		}
	}
	if hasPrefix(paths, "mail/messages/"+skipSID) {
		t.Errorf("the mailbox left out is in the backup: %v", paths)
	}
	st, err := w.svc.BackupStatus(ctx, admin)
	if err != nil || len(st.Targets) != 1 || st.Targets[0].LastSuccess == nil || st.Targets[0].Running != nil ||
		!st.RecoveryKeySet || !st.RecoveryKeyUnconfirmed || !st.Scheduled {
		t.Fatalf("status %+v %v", st, err)
	}
	snaps, err := w.svc.BackupSnapshots(ctx, admin, id)
	if err != nil || len(snaps) != 1 || snaps[0].ID != r.SnapshotID || snaps[0].Host != testMailHost || !slices.Contains(snaps[0].Parts, "mail") {
		t.Fatalf("snapshots %+v %v", snaps, err)
	}

	// The message is lost.
	os.RemoveAll(filepath.Join(mailDir, "messages", infoSID))

	list, err := w.svc.MailboxBackupList(ctx, admin, info)
	if err != nil || len(list.Backups) != 1 || list.Backups[0].Snapshot != r.SnapshotID || list.Backups[0].OtherServer || len(list.Unavailable) != 0 {
		t.Fatalf("backups of the mailbox: %+v %v", list, err)
	}
	if _, err := w.svc.RestoreMailbox(ctx, admin, info, MailRestoreInput{Target: id, Snapshot: r.SnapshotID, Folder: "INBOX"}); KindOf(err) != Invalid {
		t.Fatalf("INBOX as the new folder: %v", err)
	}
	started, err := w.svc.RestoreMailbox(ctx, admin, info, MailRestoreInput{Target: id, Snapshot: r.SnapshotID})
	if err != nil || started.State != RestoreFetching || !strings.HasPrefix(started.Folder, "Restored ") {
		t.Fatalf("%+v %v", started, err)
	}
	done := w.waitRestore(info)
	if done.State != RestoreDone || done.Copied != 1 || done.Error != "" || done.Import == nil {
		t.Fatalf("restore %+v", done)
	}
	zip := w.mail.upload(t, infoSID)
	if !strings.Contains(zip[started.Folder+"/INBOX.mbox"], "Subject: keep me") {
		t.Fatalf("the restored mail lacks the message: %v", zip)
	}
	if w.mail.resumes[len(w.mail.resumes)-1].Choices.Folders == nil {
		t.Fatal("the import was not told which folders")
	}
	if entries, _ := os.ReadDir(filepath.Join(w.data, restoreWorkDir)); len(entries) != 0 {
		t.Errorf("work folders left: %v", entries)
	}

	// The mailbox left out has no mail in the backup.
	if _, err := w.svc.RestoreMailbox(ctx, admin, skip, MailRestoreInput{Target: id, Snapshot: r.SnapshotID}); err != nil {
		t.Fatal(err)
	}
	if v := w.waitRestore(skip); v.State != RestoreFailed || !strings.Contains(v.Error, "left out of backups") {
		t.Fatalf("restore of the mailbox left out: %+v", v)
	}
}

// A target with backups of another server (in the same format) is added with
// its own recovery key, never written to, and a mailbox is found there by
// its address although its storage id differs.
func TestRestoreOnlyTarget(t *testing.T) {
	mailRestorePoll = 10 * time.Millisecond
	ctx := context.Background()
	w := newBackupWorld(t)
	info, infoSID := w.mailbox("info")

	// The other server's backup: the mailbox under another storage id.
	otherSID := newStorageID()
	otherMail := t.TempDir()
	deliver(t, otherMail, otherSID, "Subject: from elsewhere\r\n\r\nmoved\r\n")
	cfg := `{"mailboxes":[{"storage_id":"` + otherSID + `","address":"info@example.com","password_hash":"x"}]}`
	if err := os.WriteFile(filepath.Join(otherMail, backup.MailConfigFile), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ds, _ := local.New(dir)
	otherKey := repo.NewRecoveryKey()
	r, err := repo.Init(ctx, ds, otherKey, repo.Options{Host: "old.example.net"})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Backup(ctx, []repo.Part{
		{Name: backup.OtherServerDBFile, File: func(w io.Writer) error { _, err := io.WriteString(w, "SQLite format 3\x00"); return err }},
		{Name: backup.MailDir, Tar: func(w io.Writer) error { return backup.WriteMail(w, otherMail) }},
	}, repo.BackupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	before := treeOf(t, dir)

	settings := BackupTargetSettings{Type: "local", Dir: dir}
	// Without the target's key, or with another one, it is not added; as
	// one of this server's own targets it is refused.
	if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Old", Settings: settings, RestoreOnly: true}); KindOf(err) != Invalid {
		t.Fatalf("no key: %v", err)
	}
	if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Old", Settings: settings, RestoreOnly: true,
		RecoveryKey: repo.NewRecoveryKey().Reveal()}); KindOf(err) != Invalid || !strings.Contains(err.Error(), "does not open") {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Old", Settings: settings}); KindOf(err) != Conflict {
		t.Fatalf("as an own target: %v", err)
	}
	if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Empty", Settings: localTarget(t), RestoreOnly: true,
		RecoveryKey: otherKey.Reveal()}); KindOf(err) != Invalid {
		t.Fatalf("empty place: %v", err)
	}
	added, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Old", Settings: settings, RestoreOnly: true,
		RecoveryKey: otherKey.Reveal()})
	if err != nil {
		t.Fatal(err)
	}
	tv := added.Target
	if !tv.RestoreOnly || added.RecoveryKey != "" || len(tv.Parts) != 0 || len(tv.Schedule.Times) != 0 || tv.NextRun != nil || tv.Overdue {
		t.Fatalf("restore-only target %+v", added)
	}
	// Restore-only targets are never backed up to and use no server key.
	if _, err := w.svc.RunBackupNow(ctx, admin, tv.ID); KindOf(err) != Conflict {
		t.Fatalf("run: %v", err)
	}
	if _, err := w.svc.SetBackupSchedule(ctx, admin, tv.ID, BackupSchedule{Times: []string{"04:00"}}); KindOf(err) != Conflict {
		t.Fatalf("schedule: %v", err)
	}
	if st, _ := w.svc.BackupStatus(ctx, admin); st.RecoveryKeySet {
		t.Fatal("a restore-only target made a recovery key count")
	}
	if res, err := w.svc.TestBackupTarget(ctx, admin, tv.ID); err != nil || !res.OK || res.State != "ours" {
		t.Fatalf("test %+v %v", res, err)
	}
	if snaps, err := w.svc.BackupSnapshots(ctx, admin, tv.ID); err != nil || len(snaps) != 1 || snaps[0].Host != "old.example.net" {
		t.Fatalf("snapshots %+v %v", snaps, err)
	}

	list, err := w.svc.MailboxBackupList(ctx, admin, info)
	if err != nil || len(list.Backups) != 1 || !list.Backups[0].OtherServer || list.Backups[0].Snapshot != sum.SnapshotID {
		t.Fatalf("backups %+v %v", list, err)
	}
	// Another mailbox of the domain is not in that backup.
	other, _ := w.mailbox("other")
	if list, err := w.svc.MailboxBackupList(ctx, admin, other); err != nil || len(list.Backups) != 0 {
		t.Fatalf("other mailbox: %+v %v", list, err)
	}
	started, err := w.svc.RestoreMailbox(ctx, admin, info, MailRestoreInput{Target: tv.ID, Snapshot: sum.SnapshotID, Folder: "From the old server"})
	if err != nil {
		t.Fatal(err)
	}
	if v := w.waitRestore(info); v.State != RestoreDone || v.Copied != 1 {
		t.Fatalf("restore %+v", v)
	}
	zip := w.mail.upload(t, infoSID)
	if !strings.Contains(zip[started.Folder+"/INBOX.mbox"], "Subject: from elsewhere") {
		t.Fatalf("restored %v", zip)
	}
	if _, err := w.svc.RestoreMailbox(ctx, admin, other, MailRestoreInput{Target: tv.ID, Snapshot: sum.SnapshotID}); err != nil {
		t.Fatal(err)
	}
	if v := w.waitRestore(other); v.State != RestoreFailed || !strings.Contains(v.Error, "no mail of this mailbox") {
		t.Fatalf("restore of a mailbox not in the backup: %+v", v)
	}
	if after := treeOf(t, dir); !slices.Equal(before, after) {
		t.Fatalf("the target of another server was written to:\n%v\n%v", before, after)
	}
}

// treeOf lists the files below dir with their sizes.
func treeOf(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, _ := d.Info()
		out = append(out, strings.TrimPrefix(p, dir)+" "+fi.Mode().String()+" "+string(rune('0'+fi.Size()%10)))
		return nil
	})
	return out
}

func TestBackupPermissions(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	for _, a := range []Actor{nobody} {
		if _, err := w.svc.BackupStatus(ctx, a); KindOf(err) != Unauthenticated {
			t.Fatalf("status: %v", err)
		}
		if _, err := w.svc.AddBackupTarget(ctx, a, BackupTargetInput{Name: "x", Settings: localTarget(t)}); KindOf(err) != Unauthenticated {
			t.Fatalf("add: %v", err)
		}
		if _, err := w.svc.RecoveryKey(ctx, a); KindOf(err) != Unauthenticated {
			t.Fatalf("key: %v", err)
		}
	}
	// The system may not hand out the recovery key.
	if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: localTarget(t)}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.RecoveryKey(ctx, System); KindOf(err) != Forbidden {
		t.Fatalf("system: %v", err)
	}
	if err := w.svc.ConfirmRecoveryKey(ctx, System); KindOf(err) != Forbidden {
		t.Fatalf("system confirms: %v", err)
	}
}

// The recovery key is handed out with the first target and by
// RecoveryKey until it is confirmed; never after.
func TestBackupRecoveryKeyConfirm(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	if _, err := w.svc.RecoveryKey(ctx, admin); KindOf(err) != NotFound {
		t.Fatalf("no key yet: %v", err)
	}
	a1, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "One", Settings: localTarget(t)})
	if err != nil || a1.RecoveryKey == "" {
		t.Fatalf("%+v %v", a1, err)
	}
	a2, err := w.svc.AddBackupTarget(ctx, bob, BackupTargetInput{Name: "Two", Settings: localTarget(t)})
	if err != nil || a2.RecoveryKey != a1.RecoveryKey {
		t.Fatalf("second target: %v", err)
	}
	k, err := w.svc.RecoveryKey(ctx, admin)
	if err != nil || k != a1.RecoveryKey {
		t.Fatalf("%v", err)
	}
	if err := w.svc.ConfirmRecoveryKey(ctx, bob); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.ConfirmRecoveryKey(ctx, bob); err != nil {
		t.Fatalf("again: %v", err)
	}
	if _, err := w.svc.RecoveryKey(ctx, admin); KindOf(err) != NotFound {
		t.Fatalf("after confirming: %v", err)
	}
	a3, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Three", Settings: localTarget(t)})
	if err != nil || a3.RecoveryKey != "" {
		t.Fatalf("after confirming, added: %+v %v", a3, err)
	}
	st, _ := w.svc.BackupStatus(ctx, admin)
	if !st.RecoveryKeySet || st.RecoveryKeyUnconfirmed || len(st.Targets) != 3 {
		t.Fatalf("%+v", st)
	}
	acts, _ := w.svc.Activities(ctx, admin, 50)
	shown := 0
	for _, a := range acts {
		if a.Action == "backup.recovery_key_shown" {
			shown++
		}
		if strings.Contains(a.Detail, a1.RecoveryKey) {
			t.Fatalf("the key is in the activity log: %+v", a)
		}
	}
	if shown != 1 {
		t.Fatalf("shown %d times in the log", shown)
	}
}

// A target that was removed and is added again keeps its backups; settings
// that lead elsewhere are refused.
func TestBackupAddExistingPlaceAndUpdate(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	settings := localTarget(t)
	a, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	if res, err := w.svc.TestBackupSettings(ctx, admin, settings); err != nil || !res.OK || res.State != "ours" {
		t.Fatalf("test %+v %v", res, err)
	}
	if res, err := w.svc.TestBackupSettings(ctx, admin, localTarget(t)); err != nil || res.State != "empty" {
		t.Fatalf("test empty %+v %v", res, err)
	}
	if err := w.svc.RemoveBackupTarget(ctx, admin, a.Target.ID); err != nil {
		t.Fatal(err)
	}
	again, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: settings, Parts: []string{"mail"}})
	if err != nil || again.Target.RepositoryID != a.Target.RepositoryID || !slices.Equal(again.Target.Parts, []string{"server", "mail"}) {
		t.Fatalf("%+v %v", again, err)
	}
	id := again.Target.ID
	if _, err := w.svc.UpdateBackupTarget(ctx, admin, id, BackupTargetChange{Settings: ptrTo(localTarget(t))}); KindOf(err) != Conflict {
		t.Fatalf("other place: %v", err)
	}
	v, err := w.svc.UpdateBackupTarget(ctx, admin, id, BackupTargetChange{Name: ptrTo("Disk 2"), Parts: &[]string{}})
	if err != nil || v.Name != "Disk 2" || !slices.Equal(v.Parts, []string{"server"}) {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := w.svc.UpdateBackupTarget(ctx, admin, id, BackupTargetChange{Parts: &[]string{"sites"}}); KindOf(err) != Invalid {
		t.Fatalf("unknown part: %v", err)
	}
	v, err = w.svc.SetBackupSchedule(ctx, admin, id, BackupSchedule{Times: []string{"4:30", "01:00", "04:30"}, AlertAfterDays: 2})
	if err != nil || !slices.Equal(v.Schedule.Times, []string{"01:00", "04:30"}) || v.Schedule.AlertAfterDays != 2 {
		t.Fatalf("%+v %v", v, err)
	}
	if _, err := w.svc.SetBackupSchedule(ctx, admin, id, BackupSchedule{Times: []string{"25:00"}}); KindOf(err) != Invalid {
		t.Fatalf("bad time: %v", err)
	}
	if _, err := w.svc.SetBackupRetention(ctx, admin, id, BackupRetention{}); KindOf(err) != Invalid {
		t.Fatalf("keep none: %v", err)
	}
	v, err = w.svc.SetBackupRetention(ctx, admin, id, BackupRetention{Last: 1})
	if err != nil || v.Retention != (BackupRetention{Last: 1}) {
		t.Fatalf("%+v %v", v, err)
	}
	if res, err := w.svc.TestBackupTarget(ctx, admin, id); err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if v, _ := w.svc.BackupTarget(ctx, admin, id); v.CheckedAt == nil || v.CheckError != "" {
		t.Fatalf("%+v", v)
	}
}

func ptrTo[T any](v T) *T { return &v }

// Local targets must be a folder that exists outside the data directory.
func TestBackupLocalTargetPlace(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	for _, dir := range []string{"relative/dir", filepath.Join(t.TempDir(), "missing"), w.data, filepath.Join(w.data, "mail")} {
		if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "x", Settings: BackupTargetSettings{Type: "local", Dir: dir}}); KindOf(err) != Invalid {
			t.Errorf("%s: %v", dir, err)
		}
	}
	if _, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "x", Settings: BackupTargetSettings{Type: "ftp"}}); KindOf(err) != Invalid {
		t.Errorf("ftp: %v", err)
	}
}

// Backups run on their schedule: a new target waits for its first time,
// a time that passed is taken once, and old backups are pruned.
func TestBackupSchedule(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	now := time.Now()
	w.svc.now = func() time.Time { return now }
	a, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: localTarget(t),
		Schedule: &BackupSchedule{Times: []string{"03:00"}}, Retention: &BackupRetention{Last: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := w.svc.nextBackup(ctx); ok {
		t.Fatal("a new target is due at once")
	}
	// A day later 03:00 has passed.
	now = now.Add(24 * time.Hour)
	id, trigger, slot, ok := w.svc.nextBackup(ctx)
	if !ok || id != a.Target.ID || trigger != triggerSchedule || slot.Hour() != 3 {
		t.Fatalf("%s %s %v %v", id, trigger, slot, ok)
	}
	// A run cut off by a stop does not take the time: after a restart the
	// backup runs at once instead of a day later.
	stopped, stop := context.WithCancel(ctx)
	stop()
	w.svc.runBackup(stopped, id, trigger, slot)
	if again, _, _, ok := w.svc.nextBackup(ctx); !ok || again != id {
		t.Fatal("a stopped scheduled backup is not due again")
	}
	if !w.svc.runBackup(ctx, id, trigger, slot) {
		t.Fatal("not run")
	}
	if _, _, _, ok := w.svc.nextBackup(ctx); ok {
		t.Fatal("due again after it ran")
	}
	now = now.Add(24 * time.Hour)
	id, trigger, slot, _ = w.svc.nextBackup(ctx)
	w.svc.runBackup(ctx, id, trigger, slot)
	runs, err := w.svc.BackupRuns(ctx, admin, id, 0)
	if err != nil || len(runs) != 2 || runs[0].Trigger != triggerSchedule || runs[0].Pruned != 1 {
		t.Fatalf("%+v %v", runs, err)
	}
	// "Back up now" comes before what is scheduled.
	if _, err := w.svc.RunBackupNow(ctx, admin, id); err != nil {
		t.Fatal(err)
	}
	if v, _ := w.svc.BackupTarget(ctx, admin, id); !v.Requested {
		t.Fatalf("not requested: %+v", v)
	}
	if _, err := w.svc.RunBackupNow(ctx, admin, id); KindOf(err) != Conflict {
		t.Fatalf("asked twice: %v", err)
	}
	if id2, trig, _, ok := w.svc.nextBackup(ctx); !ok || id2 != id || trig != triggerManual {
		t.Fatalf("%s %s", id2, trig)
	}
	// Removing the target drops what was asked for.
	if err := w.svc.RemoveBackupTarget(ctx, admin, id); err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := w.svc.nextBackup(ctx); ok {
		t.Fatal("still asked for")
	}
}

// A backup that cannot reach its target is a failed run with words for
// people and no secrets.
func TestBackupRunFails(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	settings := localTarget(t)
	a, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: settings})
	if err != nil {
		t.Fatal(err)
	}
	// The backups there are gone.
	os.RemoveAll(settings.Dir)
	os.Mkdir(settings.Dir, 0o700)
	w.svc.runBackup(ctx, a.Target.ID, triggerManual, time.Time{})
	runs, _ := w.svc.BackupRuns(ctx, admin, a.Target.ID, 0)
	if len(runs) != 1 || runs[0].Status != store.BackupFailed || !strings.Contains(runs[0].Error, "no backups there") {
		t.Fatalf("%+v", runs)
	}
	acts, _ := w.svc.Activities(ctx, admin, 10)
	if acts[0].Action != "backup.run" || !strings.Contains(acts[0].Detail, "failed") || strings.Contains(acts[0].Detail, a.RecoveryKey) {
		t.Fatalf("%+v", acts[0])
	}
	if res, _ := w.svc.TestBackupTarget(ctx, admin, a.Target.ID); res.OK || res.Error == "" {
		t.Fatalf("test %+v", res)
	}
}

// Every problem target.Config.Validate finds has words for people.
func TestBackupSettingsProblems(t *testing.T) {
	w := newBackupWorld(t)
	cases := []BackupTargetSettings{
		{Type: "s3", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s"},
		{Type: "s3", Region: "fsn1", AccessKeyID: "a", SecretAccessKey: "s"},
		{Type: "s3", Region: "FSN 1", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s"},
		{Type: "s3", Region: "fsn1", Bucket: "b"},
		{Type: "s3", Region: "fsn1", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s", Prefix: "a b"},
		{Type: "s3", Region: "fsn1", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s", Endpoint: "https://x/y"},
		{Type: "s3", Region: "fsn1", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s", Endpoint: "http://x"},
		{Type: "s3", Region: "fsn1", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s", Endpoint: "ftp://x"},
		{Type: "sftp", User: "u", Password: "p", HostKeys: []string{"k"}},
		{Type: "sftp", Addr: "h", Password: "p", HostKeys: []string{"k"}},
		{Type: "sftp", Addr: "h", User: "u", HostKeys: []string{"k"}},
		{Type: "sftp", Addr: "h", User: "u", Password: "p"},
		{Type: "sftp", Addr: "a b", User: "u", Password: "p", HostKeys: []string{"k"}},
		{Type: "sftp", Addr: "h", User: "u", Password: "p", HostKeys: []string{"k"}, Root: "a b"},
		{Type: "local", Dir: "rel"},
	}
	for _, c := range cases {
		_, err := w.svc.backupConfigOf(c, nil)
		if KindOf(err) != Invalid || strings.Contains(err.Error(), "not complete or not valid") {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// A saved secret is kept only while the settings lead to the same place:
// changing where it signs in to without entering it again is refused, so
// the stored secret never goes to a new server or account.
func TestBackupSecretStaysWithItsPlace(t *testing.T) {
	w := newBackupWorld(t)
	s3 := BackupTargetSettings{Type: "s3", Endpoint: "https://s3.example.com", Region: "fsn1", Bucket: "b", AccessKeyID: "a", Prefix: "p"}
	oldS3, err := w.svc.backupConfigOf(func() BackupTargetSettings { c := s3; c.SecretAccessKey = "saved"; return c }(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := w.svc.backupConfigOf(func() BackupTargetSettings { c := s3; c.Prefix = "other"; return c }(), &oldS3)
	if err != nil || c.SecretAccessKey != "saved" {
		t.Fatalf("same storage, other prefix: %v %q", err, c.SecretAccessKey)
	}
	for name, change := range map[string]func(*BackupTargetSettings){
		"endpoint":      func(c *BackupTargetSettings) { c.Endpoint = "https://evil.example" },
		"region":        func(c *BackupTargetSettings) { c.Region = "nbg1" },
		"bucket":        func(c *BackupTargetSettings) { c.Bucket = "other" },
		"access key id": func(c *BackupTargetSettings) { c.AccessKeyID = "other" },
	} {
		in := s3
		change(&in)
		if _, err := w.svc.backupConfigOf(in, &oldS3); KindOf(err) != Invalid || !strings.Contains(err.Error(), "secret key again") {
			t.Errorf("s3 %s: %v", name, err)
		}
		in.SecretAccessKey = "new"
		if c, err := w.svc.backupConfigOf(in, &oldS3); err != nil || c.SecretAccessKey != "new" {
			t.Errorf("s3 %s with a new secret: %v", name, err)
		}
	}

	sftp := BackupTargetSettings{Type: "sftp", Addr: "backup.example.com:22", User: "u", HostKeys: []string{"SHA256:k"}, Root: "r"}
	for _, secret := range []BackupTargetSettings{{Password: "saved"}, {PrivateKey: "saved", PrivateKeyPassphrase: "pp"}} {
		in := sftp
		in.Password, in.PrivateKey, in.PrivateKeyPassphrase = secret.Password, secret.PrivateKey, secret.PrivateKeyPassphrase
		old, err := w.svc.backupConfigOf(in, nil)
		if err != nil {
			t.Fatal(err)
		}
		c, err := w.svc.backupConfigOf(sftp, &old)
		if err != nil || c.Password != old.Password || c.PrivateKey != old.PrivateKey || c.PrivateKeyPassphrase != old.PrivateKeyPassphrase {
			t.Fatalf("same server: %v %+v", err, c)
		}
		for name, change := range map[string]func(*BackupTargetSettings){
			"address":      func(c *BackupTargetSettings) { c.Addr = "evil.example:22" },
			"user":         func(c *BackupTargetSettings) { c.User = "other" },
			"fingerprints": func(c *BackupTargetSettings) { c.HostKeys = []string{"SHA256:evil"} },
			"folder":       func(c *BackupTargetSettings) { c.Root = "other" },
		} {
			in := sftp
			change(&in)
			if _, err := w.svc.backupConfigOf(in, &old); KindOf(err) != Invalid || !strings.Contains(err.Error(), "password or key again") {
				t.Errorf("sftp %s: %v", name, err)
			}
			in.Password = "new"
			if c, err := w.svc.backupConfigOf(in, &old); err != nil || c.Password != "new" || c.PrivateKey != "" {
				t.Errorf("sftp %s with a new password: %v %+v", name, err, c)
			}
		}
	}
}

// Access tokens see backups and may start one, but never decide where
// backups go, see the recovery key or restore mail (#9).
func TestBackupTokens(t *testing.T) {
	ctx := context.Background()
	w := newBackupWorld(t)
	added, err := w.svc.AddBackupTarget(ctx, admin, BackupTargetInput{Name: "Disk", Settings: localTarget(t)})
	if err != nil {
		t.Fatal(err)
	}
	id := added.Target.ID
	writer := Actor{UserID: admin.UserID, Name: admin.Name, Admin: true, Via: ViaToken, tokenName: "writer"}
	reader := writer
	reader.ReadOnly, reader.tokenName = true, "reader"

	for _, a := range []Actor{writer, reader} {
		if _, err := w.svc.BackupStatus(ctx, a); err != nil {
			t.Fatalf("%s status: %v", a.tokenName, err)
		}
		if _, err := w.svc.BackupRuns(ctx, a, id, 10); err != nil {
			t.Fatalf("%s runs: %v", a.tokenName, err)
		}
		if _, err := w.svc.AddBackupTarget(ctx, a, BackupTargetInput{Name: "Mine", Settings: localTarget(t)}); KindOf(err) != Forbidden {
			t.Fatalf("%s add: %v", a.tokenName, err)
		}
		if _, err := w.svc.TestBackupSettings(ctx, a, localTarget(t)); KindOf(err) != Forbidden {
			t.Fatalf("%s test settings: %v", a.tokenName, err)
		}
		s := localTarget(t)
		if _, err := w.svc.UpdateBackupTarget(ctx, a, id, BackupTargetChange{Settings: &s}); KindOf(err) != Forbidden {
			t.Fatalf("%s change settings: %v", a.tokenName, err)
		}
		if _, err := w.svc.RecoveryKey(ctx, a); err == nil {
			t.Fatalf("%s got the recovery key", a.tokenName)
		}
	}
	if _, err := w.svc.RunBackupNow(ctx, reader, id); KindOf(err) != Forbidden {
		t.Fatalf("read-only token started a backup: %v", err)
	}
	if _, err := w.svc.SetBackupSchedule(ctx, reader, id, BackupSchedule{Times: []string{"04:00"}}); KindOf(err) != Forbidden {
		t.Fatalf("read-only token changed the schedule: %v", err)
	}
	// A write token may start a backup, but nothing that decides what
	// survives: with fewer parts and keeping one backup, a run would prune
	// every backup of the mail.
	server := []string{"server"}
	name := "Renamed"
	for what, err := range map[string]error{
		"parts":     second(w.svc.UpdateBackupTarget(ctx, writer, id, BackupTargetChange{Parts: &server})),
		"rename":    second(w.svc.UpdateBackupTarget(ctx, writer, id, BackupTargetChange{Name: &name})),
		"retention": second(w.svc.SetBackupRetention(ctx, writer, id, BackupRetention{Last: 1})),
		"schedule":  second(w.svc.SetBackupSchedule(ctx, writer, id, BackupSchedule{Times: nil, AlertAfterDays: 3})),
		"remove":    w.svc.RemoveBackupTarget(ctx, writer, id),
	} {
		if KindOf(err) != Forbidden {
			t.Fatalf("write token %s: %v", what, err)
		}
	}
	got, err := w.svc.BackupTarget(ctx, admin, id)
	if err != nil || len(got.Parts) != 3 || got.Retention.Last != 0 || len(got.Schedule.Times) != 1 {
		t.Fatalf("target changed by a token: %+v %v", got, err)
	}
	if _, err := w.svc.RunBackupNow(ctx, writer, id); err != nil {
		t.Fatalf("write token run: %v", err)
	}
}
