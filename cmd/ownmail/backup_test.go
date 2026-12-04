package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ownlabs-dev/panzerschrank"

	"github.com/ownlabs-dev/ownmail/internal/backup"
	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

const testStorageID = "0123456789abcdef0123456789abcdef"

// clearBackupEnv keeps the environment of the machine out of the tests.
func clearBackupEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"OWNMAIL_DATA", recoveryKeyEnv, "OWNMAIL_BACKUP_TYPE", "OWNMAIL_BACKUP_DIR"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
}

// testDataDir is a data directory as ownmail serve leaves it: the
// database, the secret key, a mailbox with one message, a certificate.
func testDataDir(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	data := t.TempDir()
	st, err := store.Open(filepath.Join(data, backup.DBFile))
	if err != nil {
		t.Fatal(err)
	}
	st.Close()
	if _, err := panzerschrank.OpenKeyFile(filepath.Join(data, panzerschrank.KeyFile)); err != nil {
		t.Fatal(err)
	}
	ms, err := storage.Open(filepath.Join(data, backup.MailDir), storage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ms.Append(ctx, testStorageID, storage.Inbox, strings.NewReader("Subject: hello\r\n\r\nbody\r\n"), storage.AppendOptions{}); err != nil {
		t.Fatal(err)
	}
	ms.Close()
	os.MkdirAll(filepath.Join(data, backup.TLSDir), 0o700)
	if err := os.WriteFile(filepath.Join(data, backup.TLSDir, "cert.pem"), []byte("certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

// testTarget writes the settings of a local target and returns their file.
func testTarget(t *testing.T) string {
	t.Helper()
	b, _ := json.Marshal(map[string]string{"type": "local", "dir": t.TempDir()})
	file := filepath.Join(t.TempDir(), "target.json")
	if err := os.WriteFile(file, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func runTarget(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := backupTarget(context.Background(), args, &out, &errOut)
	return out.String(), errOut.String(), err
}

// shownKey is the recovery key init printed.
func shownKey(t *testing.T, out string) string {
	t.Helper()
	_, after, ok := strings.Cut(out, "Recovery key:")
	if !ok {
		t.Fatalf("no recovery key in %q", out)
	}
	return strings.Fields(after)[0]
}

func TestBackupArchive(t *testing.T) {
	clearBackupEnv(t)
	data := testDataDir(t)
	out := filepath.Join(t.TempDir(), "b.tar.gz")
	var o, e bytes.Buffer
	if err := run([]string{"backup", "-data", data, "-out", out}, &o, &e); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(out); err != nil || fi.Mode().Perm() != 0o600 || fi.Size() == 0 {
		t.Fatalf("%v %v", fi, err)
	}
	// Never over an existing file, and only from a data directory.
	if err := run([]string{"backup", "-data", data, "-out", out}, &o, &e); err == nil {
		t.Error("an existing archive was overwritten")
	}
	if err := run([]string{"backup", "-data", t.TempDir(), "-out", out + "2"}, &o, &e); err == nil || !strings.Contains(err.Error(), "no OwnMail data") {
		t.Errorf("err = %v", err)
	}
	if err := run([]string{"backup", "-data", data}, &o, &e); err == nil {
		t.Error("no -out accepted")
	}
}

// The whole way: init, run, list, check, prune, then restore into a new
// directory gives the same data back.
func TestBackupTargetAndRestoreRoundTrip(t *testing.T) {
	clearBackupEnv(t)
	data := testDataDir(t)
	tf := testTarget(t)
	keyFile := filepath.Join(data, recoveryKeyFile)

	out, _, err := runTarget(t, "init", "-data", data, "-target", tf)
	if err != nil {
		t.Fatal(err)
	}
	key := shownKey(t, out)
	if fi, err := os.Stat(keyFile); err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(keyFile); bytes.Contains(b, []byte(key)) {
		t.Fatal("the key file holds the key in the clear")
	}
	if got, err := storedRecoveryKey(keyFile, data); err != nil || got.Reveal() != key {
		t.Fatalf("stored key: %v", err)
	}
	// A second init refuses: the key file is there.
	if _, _, err := runTarget(t, "init", "-data", data, "-target", tf); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("second init: %v", err)
	}

	out, errOut, err := runTarget(t, "run", "-data", data, "-target", tf)
	if err != nil {
		t.Fatal(err, errOut)
	}
	id := strings.TrimSpace(out)
	if id == "" || !strings.Contains(errOut, "Backup "+id+" done") {
		t.Fatalf("run: %q %q", out, errOut)
	}
	if fi, err := os.Stat(filepath.Join(data, backupCacheDir)); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Errorf("cache: %v %v", fi, err)
	}
	out, _, err = runTarget(t, "list", "-data", data, "-target", tf)
	if err != nil || !strings.Contains(out, id) || !strings.Contains(out, "ownmail.db secret.key mail tls") {
		t.Fatalf("list: %q %v", out, err)
	}
	if _, errOut, err := runTarget(t, "check", "-data", data, "-target", tf, "-read-data"); err != nil || !strings.Contains(errOut, "No problems") {
		t.Fatalf("check: %q %v", errOut, err)
	}
	if out, _, err := runTarget(t, "prune", "-data", data, "-target", tf, "-dry-run"); err != nil || out != "" {
		t.Fatalf("prune: %q %v", out, err)
	}

	// Restore into a new directory, with the key on standard input.
	restored := filepath.Join(t.TempDir(), "restored")
	var o, e bytes.Buffer
	if err := runRestore([]string{"-data", restored, "-target", tf, "-snapshot", "latest"}, strings.NewReader(key+"\n"), &o, &e); err != nil {
		t.Fatal(err, e.String())
	}
	for _, p := range []string{panzerschrank.KeyFile, "tls/cert.pem"} {
		want, _ := os.ReadFile(filepath.Join(data, p))
		got, err := os.ReadFile(filepath.Join(restored, p))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s differs: %v", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(restored, backup.MailDir, backup.RestoredMarker)); err != nil {
		t.Errorf("no restored marker: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restored, backupCacheDir)); err == nil {
		t.Error("the cache was restored")
	}
	st, err := store.Open(filepath.Join(restored, backup.DBFile))
	if err != nil {
		t.Fatalf("restored database: %v", err)
	}
	st.Close()
	ms, err := storage.Open(filepath.Join(restored, backup.MailDir), storage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	if _, err := ms.Reconcile(context.Background()); err != nil {
		t.Fatal(err)
	}
	_, msgs, err := ms.Select(context.Background(), testStorageID, storage.Inbox)
	if err != nil || len(msgs) != 1 {
		t.Fatalf("restored INBOX: %d messages, %v", len(msgs), err)
	}
	f, err := ms.Open(msgs[0])
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if !strings.Contains(string(b), "body") {
		t.Fatalf("restored message %q", b)
	}

	// Restoring again into the same directory is refused, naming what is
	// in the way; with -move-aside it goes through.
	err = runRestore([]string{"-data", restored, "-target", tf, "-snapshot", id}, strings.NewReader(key+"\n"), &o, &e)
	if err == nil || !strings.Contains(err.Error(), "ownmail.db") || !strings.Contains(err.Error(), "-move-aside") {
		t.Fatalf("restore over data: %v", err)
	}
	t.Setenv(recoveryKeyEnv, key)
	e.Reset()
	if err := runRestore([]string{"-data", restored, "-target", tf, "-snapshot", id, "-move-aside"}, strings.NewReader(""), &o, &e); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.String(), "Moved aside:") {
		t.Errorf("stderr %q", e.String())
	}
	os.Unsetenv(recoveryKeyEnv)

	// A wrong key does not open the target.
	other := repo.NewRecoveryKey().Reveal()
	if err := runRestore([]string{"-data", t.TempDir(), "-target", tf, "-list"}, strings.NewReader(other+"\n"), &o, &e); err == nil {
		t.Error("a wrong key was taken")
	}

	// forget removes the backup.
	if _, _, err := runTarget(t, "forget", "-data", data, "-target", tf, id); err != nil {
		t.Fatal(err)
	}
	if _, errOut, err := runTarget(t, "list", "-data", data, "-target", tf); err != nil || !strings.Contains(errOut, "No backups") {
		t.Fatalf("list after forget: %q %v", errOut, err)
	}
}

func TestBackupTargetRunParts(t *testing.T) {
	clearBackupEnv(t)
	data := testDataDir(t)
	tf := testTarget(t)
	if _, _, err := runTarget(t, "init", "-data", data, "-target", tf, "-cache", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runTarget(t, "run", "-data", data, "-target", tf, "-parts", "certificates", "-cache", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(data, backupCacheDir)); err == nil {
		t.Error("-cache \"\" made a cache")
	}
	out, _, err := runTarget(t, "list", "-data", data, "-target", tf, "-cache", "")
	if err != nil || !strings.Contains(out, "ownmail.db secret.key tls") || strings.Contains(out, " mail") {
		t.Fatalf("list: %q %v", out, err)
	}
	for _, args := range [][]string{
		{"-parts", "sites"},
		{"-exclude-mailbox", "../x"},
	} {
		if _, _, err := runTarget(t, append([]string{"run", "-data", data, "-target", tf}, args...)...); err == nil {
			t.Errorf("%q accepted", args)
		}
	}
	if _, _, err := runTarget(t, "run", "-data", data, "-target", tf, "-exclude-mailbox", testStorageID); err != nil {
		t.Fatal(err)
	}
}

func TestBackupTargetCommandLine(t *testing.T) {
	clearBackupEnv(t)
	data := testDataDir(t)
	tf := testTarget(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{nil, "needs a command"},
		{[]string{"nope"}, "unknown backup-target command"},
		{[]string{"list", "-data", data, "-target", tf}, "backup-target init"},
		{[]string{"forget", "-data", data, "-target", tf}, "forget needs"},
		{[]string{"list", "-data", data, "-target", tf, "extra"}, "unexpected argument"},
		{[]string{"list", "-data", data, "-target", filepath.Join(data, "missing.json")}, "target settings"},
		{[]string{"prune", "-data", data, "-target", tf, "-keep-daily", "-1"}, "negative"},
		{[]string{"init", "-data", t.TempDir(), "-target", tf}, "start ownmail serve once"},
	} {
		if _, _, err := runTarget(t, c.args...); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err = %v, want %q", c.args, err, c.want)
		}
	}
	// A key file of another server's secret key does not open.
	if _, _, err := runTarget(t, "init", "-data", data, "-target", tf); err != nil {
		t.Fatal(err)
	}
	other := testDataDir(t)
	os.Rename(filepath.Join(data, recoveryKeyFile), filepath.Join(other, recoveryKeyFile))
	os.Remove(filepath.Join(other, panzerschrank.KeyFile))
	panzerschrank.OpenKeyFile(filepath.Join(other, panzerschrank.KeyFile))
	if _, _, err := runTarget(t, "list", "-data", other, "-target", tf); err == nil || !strings.Contains(err.Error(), "does not open") {
		t.Errorf("foreign key file: %v", err)
	}
	// The environment's recovery key wins over the file.
	t.Setenv(recoveryKeyEnv, "not a key")
	if _, _, err := runTarget(t, "list", "-data", other, "-target", tf); err == nil || !strings.Contains(err.Error(), recoveryKeyEnv) {
		t.Errorf("bad env key: %v", err)
	}
}

// init on a target that is set up already forgets its new key file.
func TestBackupTargetInitOnUsedTarget(t *testing.T) {
	clearBackupEnv(t)
	tf := testTarget(t)
	a, b := testDataDir(t), testDataDir(t)
	if _, _, err := runTarget(t, "init", "-data", a, "-target", tf); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runTarget(t, "init", "-data", b, "-target", tf); err == nil {
		t.Fatal("init on a set-up target")
	}
	if _, err := os.Stat(filepath.Join(b, recoveryKeyFile)); err == nil {
		t.Error("the key file of a failed init stayed")
	}
}

func TestRestoreCommandLine(t *testing.T) {
	clearBackupEnv(t)
	tf := testTarget(t)
	var o, e bytes.Buffer
	for _, c := range []struct {
		args  []string
		stdin string
		want  string
	}{
		{[]string{"-target", tf}, "", "either -list or -snapshot"},
		{[]string{"-target", tf, "-list", "-snapshot", "latest"}, "", "either -list or -snapshot"},
		{[]string{"-target", tf, "-list", "x"}, "", "unexpected argument"},
		{[]string{"-data", t.TempDir(), "-target", tf, "-list"}, "\n", "no recovery key"},
		{[]string{"-data", t.TempDir(), "-target", tf, "-list", "-recovery-key-file", t.TempDir()}, "", "not a file"},
	} {
		if err := runRestore(c.args, strings.NewReader(c.stdin), &o, &e); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: err = %v, want %q", c.args, err, c.want)
		}
	}
}

// A restore refuses while ownmail serve runs on the directory.
func TestRestoreRefusesWhileServeRuns(t *testing.T) {
	clearBackupEnv(t)
	// Short: a socket's path is limited to about 100 bytes.
	data, err := os.MkdirTemp("", "om")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(data)
	os.MkdirAll(filepath.Join(data, runDir), 0o700)
	l, err := net.Listen("unix", filepath.Join(data, runDir, adminSock))
	if err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	err = runRestore([]string{"-data", data, "-target", testTarget(t), "-snapshot", "latest"}, strings.NewReader(""), &o, &e)
	if err == nil || !strings.Contains(err.Error(), "serve is running") {
		t.Fatalf("err = %v", err)
	}
	// A socket nobody answers on (left by a crash) does not count.
	l.Close()
	if serveRunning(data) {
		t.Error("a closed socket counts as running")
	}
}

// A snapshot made by a different program is refused with a hint.
func TestRestoreRefusesOtherServerSnapshot(t *testing.T) {
	clearBackupEnv(t)
	other := t.TempDir()
	os.WriteFile(filepath.Join(other, backup.OtherServerDBFile), []byte("panel"), 0o600)
	// Back up another server's data directory with the parts it has.
	tf := testTarget(t)
	data := testDataDir(t)
	out, _, err := runTarget(t, "init", "-data", data, "-target", tf)
	if err != nil {
		t.Fatal(err)
	}
	key := shownKey(t, out)
	if err := backupOtherServer(t, tf, key, other); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	dest := filepath.Join(t.TempDir(), "d")
	err = runRestore([]string{"-data", dest, "-target", tf, "-snapshot", "latest"}, strings.NewReader(key+"\n"), &o, &e)
	if err == nil || !strings.Contains(err.Error(), "made by a different program") || !strings.Contains(err.Error(), "one by one") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("the data directory was created")
	}
}

// backupOtherServer writes a snapshot with the parts another server's
// backups in the same format have (its database, secret.key, mail) to the
// target.
func backupOtherServer(t *testing.T, targetFile, key, dir string) error {
	ctx := context.Background()
	cfg, err := loadTarget(targetFile)
	if err != nil {
		return err
	}
	st, err := cfg.Open(ctx)
	if err != nil {
		return err
	}
	defer st.Close()
	k, err := repo.ParseRecoveryKey(key)
	if err != nil {
		return err
	}
	r, err := repo.Open(ctx, st, k, repo.Options{})
	if err != nil {
		return err
	}
	file := func(name string) func(io.Writer) error {
		return func(w io.Writer) error {
			f, err := os.Open(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(w, f)
			return err
		}
	}
	os.WriteFile(filepath.Join(dir, panzerschrank.KeyFile), []byte("k"), 0o600)
	os.MkdirAll(filepath.Join(dir, backup.MailDir), 0o700)
	os.WriteFile(filepath.Join(dir, backup.MailDir, "mail.db"), []byte("x"), 0o600)
	_, err = r.Backup(ctx, []repo.Part{
		{Name: backup.OtherServerDBFile, File: file(backup.OtherServerDBFile)},
		{Name: panzerschrank.KeyFile, File: file(panzerschrank.KeyFile)},
		{Name: backup.MailDir, Tar: func(w io.Writer) error {
			return backup.WriteTree(w, filepath.Join(dir, backup.MailDir), backup.MailDir)
		}},
	}, repo.BackupOptions{})
	return err
}

// The command line leaves out the mailboxes the administration left out of
// backups, like the scheduled backups do.
func TestBackupCommandsHonourExcludedMailboxes(t *testing.T) {
	clearBackupEnv(t)
	ctx := context.Background()
	data := testDataDir(t)
	st, err := store.Open(filepath.Join(data, backup.DBFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateMailDomain(ctx, "example.com", store.DKIMKey{Selector: "s1", PrivateKey: []byte("sealed"), PublicKey: "MIIB", State: store.DKIMActive}, 0); err != nil {
		t.Fatal(err)
	}
	m, err := st.CreateMailbox(ctx, store.Mailbox{StorageID: testStorageID, Domain: "example.com", LocalPart: "info"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetMailboxBackupExcluded(ctx, m.ID, true); err != nil {
		t.Fatal(err)
	}
	st.Close()
	msgDir := "mail/messages/" + testStorageID

	out := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := run([]string{"backup", "-data", data, "-out", out}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(out)
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(hdr.Name, msgDir) {
			t.Fatalf("archive holds %s of a mailbox left out", hdr.Name)
		}
	}

	targetFile := testTarget(t)
	initOut, _, err := runTarget(t, "init", "-data", data, "-target", targetFile)
	if err != nil {
		t.Fatal(err)
	}
	key := shownKey(t, initOut)
	if _, stderr, err := runTarget(t, "run", "-data", data, "-target", targetFile); err != nil || !strings.Contains(stderr, "Leaving out 1 mailboxes") {
		t.Fatalf("run: %v %s", err, stderr)
	}
	restored := filepath.Join(t.TempDir(), "r")
	if err := runRestore([]string{"-data", restored, "-target", targetFile, "-snapshot", "latest"}, strings.NewReader(key+"\n"), io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(restored, msgDir)); !os.IsNotExist(err) {
		t.Fatalf("restored the mail of a mailbox left out: %v", err)
	}
}

// The data directory's lock keeps restore away while serve holds it, and
// serve away while it is held.
func TestDataDirLock(t *testing.T) {
	clearBackupEnv(t)
	data := t.TempDir()
	lock, err := lockDataDir(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockDataDir(data); !errors.Is(err, errDataDirInUse) {
		t.Fatalf("second lock: %v", err)
	}
	tf := testTarget(t)
	err = runRestore([]string{"-data", data, "-target", tf, "-snapshot", "latest"}, strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "stop it first") {
		t.Fatalf("restore while locked: %v", err)
	}
	lock.Close()
	again, err := lockDataDir(data)
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	again.Close()
}
