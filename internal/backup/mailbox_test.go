package backup

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/depot/local"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

const (
	mbRestoreSID = "0123456789abcdef0123456789abcdef"
	mbOtherSID   = "fedcba9876543210fedcba9876543210"
)

// mbBackup backs the mail folder dir up to a new local target and returns
// the repository and the snapshot.
func mbBackup(t *testing.T, dir string) (*repo.Repo, string) {
	t.Helper()
	ctx := context.Background()
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r, err := repo.Init(ctx, s, repo.NewRecoveryKey(), repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Backup(ctx, []repo.Part{{Name: MailDir, Tar: func(w io.Writer) error { return WriteMail(w, dir) }}}, repo.BackupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return r, sum.SnapshotID
}

// A mailbox goes into a backup and comes out of it as a zip in the form of
// the mail service's export: every folder below the new one, flags and
// dates kept, deleted messages and other mailboxes left out, a file
// without an index entry in INBOX.
func TestRestoreMailbox(t *testing.T) {
	ctx := context.Background()
	mailDir := t.TempDir()
	st, err := storage.Open(mailDir, storage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 5, 1, 8, 30, 0, 0, time.UTC)
	add := func(sid, folder, body string, flags ...string) {
		t.Helper()
		if _, err := st.Append(ctx, sid, folder, strings.NewReader(body), storage.AppendOptions{Flags: flags, Date: date}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateFolder(ctx, mbRestoreSID, "Projects/Alpha"); err != nil {
		t.Fatal(err)
	}
	add(mbRestoreSID, "INBOX", "Subject: hello\r\n\r\nFrom here on\r\nbody\r\n", storage.FlagSeen, "$Forwarded")
	add(mbRestoreSID, "Projects/Alpha", "Subject: alpha\r\n\r\nalpha\r\n", storage.FlagFlagged)
	add(mbRestoreSID, "INBOX", "Subject: gone\r\n\r\nflagged deleted\r\n", storage.FlagDeleted)
	add(mbOtherSID, "INBOX", "Subject: not yours\r\n\r\nother mailbox\r\n")
	st.Close()
	// A message file the index does not know (arrived after its copy).
	stray := filepath.Join(mailDir, "messages", mbRestoreSID, "1700000000000000000.0123456789abcdef")
	if err := os.WriteFile(stray, []byte("Subject: stray\r\n\r\nstray\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// And something that is not a message file.
	os.WriteFile(filepath.Join(mailDir, "messages", mbRestoreSID, "notes.txt"), []byte("x"), 0o600)
	// The mail settings name the mailboxes by address.
	cfg := `{"hostname":"mail.example.net","mailboxes":[{"storage_id":"` + mbRestoreSID + `","address":"Info@Example.com"},` +
		`{"storage_id":"../bad","address":"bad@example.com"},{"storage_id":"` + mbOtherSID + `","address":"other@example.com"}]}`
	if err := os.WriteFile(filepath.Join(mailDir, MailConfigFile), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	r, snap := mbBackup(t, mailDir)

	ids, err := SnapshotMailboxes(ctx, r, snap)
	if err != nil || len(ids) != 2 || ids["info@example.com"] != mbRestoreSID || ids["other@example.com"] != mbOtherSID {
		t.Fatalf("mailboxes of the snapshot: %v %v", ids, err)
	}

	work := t.TempDir()
	var progress []MailboxProgress
	arch, err := RestoreMailbox(ctx, r, MailboxRequest{
		Snapshot: snap, StorageID: mbRestoreSID, Folder: "Restored 2026-11-28", WorkDir: work,
	}, func(p MailboxProgress) { progress = append(progress, p) })
	if err != nil {
		t.Fatal(err)
	}
	if arch.Messages != 3 || arch.Deleted != 1 || arch.Unindexed != 1 || arch.NoIndex || arch.Folders != 3 {
		t.Fatalf("archive %+v", arch)
	}
	if len(progress) == 0 || progress[len(progress)-1].Messages != 3 {
		t.Errorf("progress %+v", progress)
	}
	if filepath.Dir(filepath.Dir(arch.Zip)) != work {
		t.Fatalf("zip at %s, not in a folder in %s", arch.Zip, work)
	}

	zr, err := zip.OpenReader(arch.Zip)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	files := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = string(b)
	}
	var man struct {
		Format  string `json:"format"`
		Folders []struct {
			Name, Path, SpecialUse string
			Subscribed             bool
			Messages               int
		} `json:"folders"`
	}
	if err := json.Unmarshal([]byte(files["manifest.json"]), &man); err != nil || man.Format != "ownpanel-mail-export" {
		t.Fatalf("manifest %q: %v", files["manifest.json"], err)
	}
	byName := map[string]int{}
	for _, f := range man.Folders {
		byName[f.Name] = f.Messages
		if f.SpecialUse != "" || !f.Subscribed {
			t.Errorf("folder %+v", f)
		}
		if !strings.HasPrefix(f.Name+"/", "Restored 2026-11-28/") {
			t.Errorf("folder %q is not below the new folder", f.Name)
		}
	}
	for name, n := range map[string]int{"Restored 2026-11-28": 0, "Restored 2026-11-28/INBOX": 1, "Restored 2026-11-28/Projects/Alpha": 1,
		"Restored 2026-11-28/INBOX (2)": 1} {
		if got, ok := byName[name]; !ok || got != n {
			t.Errorf("folder %q: %d messages (present %v); manifest %+v", name, got, ok, man.Folders)
		}
	}
	inbox := files["Restored 2026-11-28/INBOX.mbox"]
	for _, want := range []string{"From MAILER-DAEMON Fri May  1 08:30:00 2026\r\n", "Status: RO\r\n", "X-Keywords: $Forwarded\r\n", ">From here on\r\n"} {
		if !strings.Contains(inbox, want) {
			t.Errorf("INBOX lacks %q:\n%s", want, inbox)
		}
	}
	if !strings.Contains(files["Restored 2026-11-28/Projects/Alpha.mbox"], "X-Status: F\r\n") {
		t.Error("the flag of the alpha message is lost")
	}
	all := strings.Join([]string{inbox, files["Restored 2026-11-28/Projects/Alpha.mbox"], files["Restored 2026-11-28/INBOX (2).mbox"]}, "")
	if strings.Contains(all, "not yours") || strings.Contains(all, "flagged deleted") || !strings.Contains(all, "Subject: stray") {
		t.Errorf("wrong messages in the zip:\n%s", all)
	}

	// Another mailbox that has no mail in the backup.
	_, err = RestoreMailbox(ctx, r, MailboxRequest{
		Snapshot: snap, StorageID: "00000000000000000000000000000001", Folder: "Restored", WorkDir: work,
	}, nil)
	if !errors.Is(err, ErrNoMailboxData) {
		t.Fatalf("mailbox without mail: %v", err)
	}
	// Bad requests are refused before anything is read.
	for _, req := range []MailboxRequest{
		{Snapshot: snap, StorageID: "../x", Folder: "Restored", WorkDir: work},
		{Snapshot: snap, StorageID: mbRestoreSID, Folder: "a/b", WorkDir: work},
		{Snapshot: snap, StorageID: mbRestoreSID, Folder: "INBOX", WorkDir: work},
		{Snapshot: snap, StorageID: mbRestoreSID, Folder: "Restored", WorkDir: "relative"},
	} {
		if _, err := RestoreMailbox(ctx, r, req, nil); err == nil {
			t.Errorf("%+v was accepted", req)
		}
	}
	// Only the folder of the first restore is left in the work folder.
	if entries, _ := os.ReadDir(work); len(entries) != 1 {
		t.Errorf("%d entries in the work folder", len(entries))
	}
}

// A snapshot without mail settings names no mailboxes; one with settings
// too large is refused.
func TestSnapshotMailboxesUntrusted(t *testing.T) {
	ctx := context.Background()
	empty := t.TempDir()
	r, snap := mbBackup(t, empty)
	if ids, err := SnapshotMailboxes(ctx, r, snap); err != nil || len(ids) != 0 {
		t.Fatalf("%v %v", ids, err)
	}
	if _, _, err := readMailConfig(strings.NewReader("not a tar stream at all, padded"+strings.Repeat("x", 600)), "mail/config.json"); err == nil {
		t.Fatal("a broken stream was read")
	}
	garbage := t.TempDir()
	os.WriteFile(filepath.Join(garbage, MailConfigFile), []byte("{not json"), 0o600)
	r, snap = mbBackup(t, garbage)
	if _, err := SnapshotMailboxes(ctx, r, snap); err == nil {
		t.Fatal("broken settings were read")
	}
}

func TestRestoredName(t *testing.T) {
	b := &mailboxBuilder{top: "Restored"}
	used := map[string]bool{"restored": true}
	check := func(in, want string, wantRenamed bool) {
		t.Helper()
		got, renamed := b.restoredName(in, used)
		if got != want || renamed != wantRenamed {
			t.Errorf("%q: got %q %v, want %q %v", in, got, renamed, want, wantRenamed)
		}
		if len(got) > maxRestoreName {
			t.Errorf("%q: %d bytes", in, len(got))
		}
		if _, err := storage.NormalizeFolderName(got); err != nil {
			t.Errorf("%q: %v", got, err)
		}
	}
	check("INBOX", "Restored/INBOX", false)
	check("INBOX", "Restored/INBOX (2)", true)
	check("inbox", "Restored/inbox (3)", true)
	check("INBOX (2)", "Restored/INBOX (2) (2)", true)
	long := strings.Repeat("ä", 200) // 400 bytes
	got, renamed := b.restoredName(long, used)
	if !renamed || len(got) > maxRestoreName || !strings.HasPrefix(got, "Restored/ää") {
		t.Errorf("long: %q %v", got, renamed)
	}
	got2, _ := b.restoredName(long, used)
	if got2 == got || !strings.HasSuffix(got2, " (2)") || len(got2) > maxRestoreName {
		t.Errorf("long again: %q", got2)
	}
	// Deep parents that leave no room: the folder goes right below.
	deep := strings.Repeat("p", 120) + "/" + strings.Repeat("q", 120) + "/leaf"
	got3, renamed := b.restoredName(deep, used)
	if !renamed || strings.Count(got3, "/") != 1 || len(got3) > maxRestoreName {
		t.Errorf("deep: %q %v", got3, renamed)
	}
	// Too many levels are joined.
	levels := make([]string, 25)
	for i := range levels {
		levels[i] = "l"
	}
	got4, _ := b.restoredName(strings.Join(levels, "/"), used)
	if n := strings.Count(got4, "/"); n != maxRestoreDepth {
		t.Errorf("depth: %d levels below in %q", n, got4)
	}
}

// More folders than spools may be open: every message still ends up in
// its folder, and only a few files are open at once.
func TestRestoreSpoolsStayFew(t *testing.T) {
	work := t.TempDir()
	idx := &storage.BackupIndex{}
	for i := range 40 {
		idx.Folders = append(idx.Folders, storage.BackupFolder{Name: fmt.Sprintf("F%02d", i)})
	}
	b := &mailboxBuilder{work: work, top: "Restored", spools: map[int]*folderSpool{}, now: time.Now, idx: idx}
	for round := range 3 {
		for i := range 40 {
			body := fmt.Appendf(nil, "Subject: %d-%d\r\n\r\nx\r\n", i, round)
			msg := &messageBody{}
			if err := msg.load(bytes.NewReader(body), int64(len(body))); err != nil {
				t.Fatal(err)
			}
			if err := b.add(i, msg, time.Now(), nil); err != nil {
				t.Fatal(err)
			}
			if b.open > maxOpenSpools {
				t.Fatalf("%d spools open", b.open)
			}
		}
	}
	if err := b.writeZip(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(b.res.Zip)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "manifest.json" {
			continue
		}
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		rc.Close()
		if n := strings.Count(string(data), "\nSubject: "); n != 3 {
			t.Errorf("%s: %d messages", f.Name, n)
		}
	}
	if b.res.Folders != 40 || b.res.Messages != 120 {
		t.Errorf("folders %d, messages %d", b.res.Folders, b.res.Messages)
	}
	entries, _ := os.ReadDir(work)
	if len(entries) != 1 {
		t.Errorf("work folder: %v", entries)
	}
}

func TestCountingWriterStops(t *testing.T) {
	calls := 0
	cw := &countingWriter{w: io.Discard, check: func(n, total int64) error {
		calls++
		if total > 10 {
			return ErrMailboxTooLarge
		}
		return nil
	}}
	if _, err := cw.Write(make([]byte, 8)); err != nil {
		t.Fatal(err)
	}
	if _, err := cw.Write(make([]byte, 8)); err != ErrMailboxTooLarge {
		t.Fatalf("err = %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d", calls)
	}
}

// A large message goes through a file, not memory, and reads back the same
// for every folder it is in.
func TestRestoreLargeMessageViaFile(t *testing.T) {
	work := t.TempDir()
	msg := &messageBody{path: filepath.Join(work, "message")}
	defer msg.close()
	big := bytes.Repeat([]byte("x"), messageInMemory+10)
	if err := msg.load(bytes.NewReader(big), int64(len(big))); err != nil {
		t.Fatal(err)
	}
	if !msg.file || cap(msg.buf) > messageInMemory {
		t.Fatalf("large message kept in memory: file=%v cap=%d", msg.file, cap(msg.buf))
	}
	for range 2 {
		got, err := io.ReadAll(msg.reader())
		if err != nil || !bytes.Equal(got, big) {
			t.Fatalf("read back %d bytes, %v", len(got), err)
		}
	}
	small := []byte("Subject: s\r\n\r\nx\r\n")
	if err := msg.load(bytes.NewReader(small), int64(len(small))); err != nil {
		t.Fatal(err)
	}
	if got, _ := io.ReadAll(msg.reader()); msg.file || !bytes.Equal(got, small) {
		t.Fatalf("small message: %q", got)
	}
	if err := msg.load(bytes.NewReader(big[:messageInMemory+5]), int64(len(big))); err == nil {
		t.Fatal("a short message was taken")
	}
}
