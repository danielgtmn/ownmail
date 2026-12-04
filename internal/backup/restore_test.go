package backup

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/depot/local"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
)

type tfile struct {
	name, body, link string
	dir              bool
}

func tarPart(files ...tfile) func(io.Writer) error {
	return func(w io.Writer) error {
		tw := tar.NewWriter(w)
		for _, f := range files {
			hdr := &tar.Header{Name: f.name, Mode: 0o640, ModTime: time.Unix(1700000000, 0), Typeflag: tar.TypeReg, Size: int64(len(f.body))}
			switch {
			case f.dir:
				hdr.Typeflag, hdr.Size, hdr.Name, hdr.Mode = tar.TypeDir, 0, f.name+"/", 0o750
			case f.link != "":
				hdr.Typeflag, hdr.Size, hdr.Linkname = tar.TypeSymlink, 0, f.link
			}
			if err := tw.WriteHeader(hdr); err != nil {
				return err
			}
			if hdr.Typeflag == tar.TypeReg {
				io.WriteString(tw, f.body)
			}
		}
		return tw.Close()
	}
}

func filePart(body string) func(io.Writer) error {
	return func(w io.Writer) error { _, err := io.WriteString(w, body); return err }
}

// serverSnapshot is a small server as the backup to a target stores it;
// extra goes into the mail part.
func serverSnapshot(extra ...tfile) []repo.Part {
	mail := append([]tfile{
		{name: "mail", dir: true},
		{name: "mail/mail.db", body: "mail index"},
		{name: "mail/messages", dir: true},
		{name: "mail/messages/" + testStorageID, dir: true},
		{name: "mail/messages/" + testStorageID + "/m.eml", body: "Subject: hi"},
	}, extra...)
	return []repo.Part{
		{Name: DBFile, File: filePart("database")},
		{Name: SecretKeyFile, File: filePart("key")},
		{Name: MailDir, Tar: tarPart(mail...)},
		{Name: TLSDir, Tar: tarPart(tfile{name: "tls", dir: true}, tfile{name: "tls/cert.pem", body: "cert"})},
	}
}

func backupTo(t *testing.T, parts []repo.Part) (*repo.Repo, string) {
	t.Helper()
	ctx := context.Background()
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	r, err := repo.Init(ctx, s, repo.NewRecoveryKey(), repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	sum, err := r.Backup(ctx, parts, repo.BackupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return r, sum.SnapshotID
}

func readBody(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRestoreDataDirIntoNewDirectory(t *testing.T) {
	r, _ := backupTo(t, serverSnapshot(tfile{name: "mail/messages/" + testStorageID + "/cur", link: "m.eml"}))
	data := filepath.Join(t.TempDir(), "new", "data")
	rep, err := RestoreDataDir(context.Background(), r, "latest", data, RestoreDataOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rep.Parts, []string{DBFile, SecretKeyFile, MailDir, TLSDir}) || len(rep.Skipped) != 0 || rep.Snapshot == "" {
		t.Errorf("report %+v", rep)
	}
	for p, want := range map[string]string{
		DBFile: "database", SecretKeyFile: "key", "mail/mail.db": "mail index", "tls/cert.pem": "cert",
		"mail/messages/" + testStorageID + "/cur": "Subject: hi", "mail/restored": "",
	} {
		if got := readBody(t, filepath.Join(data, p)); got != want {
			t.Errorf("%s = %q, want %q", p, got, want)
		}
	}
	if fi, err := os.Stat(data); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("data directory: %v %v", fi, err)
	}
	if rep.Files != 5 || rep.Links != 1 {
		t.Errorf("summary %+v", rep.RestoreSummary)
	}
}

func TestRestoreDataDirRefusesDataInTheWay(t *testing.T) {
	r, id := backupTo(t, serverSnapshot())
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, DBFile), []byte("current"), 0o600)
	os.Mkdir(filepath.Join(data, TLSDir), 0o700)
	os.WriteFile(filepath.Join(data, "other"), []byte("x"), 0o600)
	_, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{})
	if !errors.Is(err, ErrInTheWay) || !strings.Contains(err.Error(), DBFile) || !strings.Contains(err.Error(), TLSDir) || strings.Contains(err.Error(), "other") {
		t.Fatalf("err = %v", err)
	}
	if readBody(t, filepath.Join(data, DBFile)) != "current" {
		t.Error("the database was changed")
	}
	if _, err := os.Lstat(filepath.Join(data, SecretKeyFile)); !errors.Is(err, os.ErrNotExist) {
		t.Error("something was written")
	}
}

func TestRestoreDataDirMovesAside(t *testing.T) {
	r, id := backupTo(t, serverSnapshot())
	data := t.TempDir()
	os.WriteFile(filepath.Join(data, DBFile), []byte("current"), 0o600)
	os.WriteFile(filepath.Join(data, DBFile+"-wal"), []byte("wal"), 0o600)
	os.MkdirAll(filepath.Join(data, MailDir), 0o700)
	os.WriteFile(filepath.Join(data, MailDir, "mail.db-wal"), []byte("mail wal"), 0o600)
	os.WriteFile(filepath.Join(data, "other"), []byte("x"), 0o600)
	now := func() time.Time { return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC) }
	rep, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{MoveAside: true, Now: now})
	if err != nil {
		t.Fatal(err)
	}
	stamp := ".before-restore-20260301T120000Z"
	for p, want := range map[string]string{
		DBFile + stamp: "current", DBFile + stamp + "-wal": "wal", MailDir + stamp + "/mail.db-wal": "mail wal",
		DBFile: "database", "other": "x", "mail/mail.db": "mail index",
	} {
		if got := readBody(t, filepath.Join(data, p)); got != want {
			t.Errorf("%s = %q, want %q", p, got, want)
		}
	}
	for _, p := range []string{DBFile + "-wal", "mail/mail.db-wal"} {
		if _, err := os.Lstat(filepath.Join(data, p)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there", p)
		}
	}
	if len(rep.Moved) != 3 { // the database, its journal, the mail folder
		t.Errorf("moved %q", rep.Moved)
	}
	// Moving again onto a name that exists is refused.
	os.Rename(filepath.Join(data, DBFile+stamp), filepath.Join(data, "keep"))
	os.WriteFile(filepath.Join(data, DBFile+stamp), []byte("x"), 0o600)
	if _, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{MoveAside: true, Now: now}); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Fatalf("err = %v", err)
	}
}

// Journals of a database that is not there any more are stale: they would
// be applied to the restored database.
func TestRestoreDataDirRemovesStaleJournals(t *testing.T) {
	r, id := backupTo(t, serverSnapshot())
	data := t.TempDir()
	for _, j := range dbJournals {
		os.WriteFile(filepath.Join(data, DBFile+j), []byte("stale"), 0o600)
	}
	rep, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Removed) != len(dbJournals) {
		t.Errorf("removed %q", rep.Removed)
	}
	for _, j := range dbJournals {
		if _, err := os.Lstat(filepath.Join(data, DBFile+j)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there", DBFile+j)
		}
	}
}

func TestRestoreDataDirNoMail(t *testing.T) {
	r, id := backupTo(t, serverSnapshot())
	data := t.TempDir()
	// The mail data that is there stays, with its journal.
	os.MkdirAll(filepath.Join(data, MailDir), 0o700)
	os.WriteFile(filepath.Join(data, MailDir, "mail.db-wal"), []byte("mine"), 0o600)
	rep, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{NoMail: true})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rep.Parts, []string{DBFile, SecretKeyFile, TLSDir}) || !slices.Equal(rep.Skipped, []string{MailDir}) {
		t.Errorf("report %+v", rep)
	}
	if readBody(t, filepath.Join(data, MailDir, "mail.db-wal")) != "mine" {
		t.Error("the mail data was touched")
	}
	if _, err := os.Lstat(filepath.Join(data, MailDir, "mail.db")); !errors.Is(err, os.ErrNotExist) {
		t.Error("mail was restored")
	}
}

func TestRestoreDataDirRefusesOtherServerSnapshot(t *testing.T) {
	r, id := backupTo(t, []repo.Part{
		{Name: OtherServerDBFile, File: filePart("panel database")},
		{Name: SecretKeyFile, File: filePart("key")},
		{Name: MailDir, Tar: tarPart(tfile{name: "mail", dir: true}, tfile{name: "mail/mail.db", body: "x"})},
	})
	data := filepath.Join(t.TempDir(), "data")
	_, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{})
	if !errors.Is(err, ErrOtherServerSnapshot) || !strings.Contains(err.Error(), "one by one") {
		t.Fatalf("err = %v", err)
	}
	if _, err := os.Lstat(data); !errors.Is(err, os.ErrNotExist) {
		t.Error("the data directory was created")
	}
	// A snapshot without any database is refused too.
	r, id = backupTo(t, []repo.Part{{Name: SecretKeyFile, File: filePart("key")}})
	if _, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{}); err == nil || !strings.Contains(err.Error(), "holds no") {
		t.Fatalf("err = %v", err)
	}
}

// Parts of a snapshot OwnMail does not know are left out.
func TestRestoreDataDirSkipsUnknownParts(t *testing.T) {
	parts := append(serverSnapshot(), repo.Part{Name: "sites", Tar: tarPart(tfile{name: "sites", dir: true}, tfile{name: "sites/x", body: "x"})})
	r, id := backupTo(t, parts)
	data := t.TempDir()
	rep, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rep.Skipped, []string{"sites"}) {
		t.Errorf("skipped %q", rep.Skipped)
	}
	if _, err := os.Lstat(filepath.Join(data, "sites")); !errors.Is(err, os.ErrNotExist) {
		t.Error("an unknown part was restored")
	}
}

func TestRestoreDataDirRefusesLinksOutside(t *testing.T) {
	box := "mail/messages/" + testStorageID
	for _, c := range []struct {
		name  string
		files []tfile
		want  string
	}{
		{"absolute", []tfile{{name: box + "/x", link: "/etc/passwd"}}, "outside"},
		{"to secret.key", []tfile{{name: box + "/x", link: "../../../secret.key"}}, "outside"},
		{"out of the data directory", []tfile{{name: box + "/x", link: "../../../../outside"}}, "outside"},
		{"through a link to the part", []tfile{{name: box + "/up", link: "../.."}, {name: box + "/x", link: "up/../tls"}}, "outside"},
		{"loop", []tfile{{name: box + "/l1", link: "l2"}, {name: box + "/l2", link: "l1"}}, "too many links"},
		// On a file system that ignores case, y is Y: the link to the
		// part, and secret.key would be the data directory's.
		{"through a name the backup does not have", []tfile{{name: box + "/Y", link: "../.."}, {name: box + "/x", link: "y/../secret.key"}}, "outside"},
		{"down from a name the backup does not have", []tfile{{name: box + "/Y", link: "../.."}, {name: box + "/x", link: "y/messages"}}, ""},
		{"dangling", []tfile{{name: box + "/x", link: "nothing"}}, ""},
		{"inside", []tfile{{name: box + "/x", link: "../" + testStorageID + "/m.eml"}}, ""},
		{"journal", []tfile{{name: "mail/mail.db-wal", body: "x"}}, "journal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, id := backupTo(t, serverSnapshot(c.files...))
			data := filepath.Join(t.TempDir(), "data")
			_, err := RestoreDataDir(context.Background(), r, id, data, RestoreDataOptions{})
			if c.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			if _, err := os.Lstat(data); !errors.Is(err, os.ErrNotExist) {
				t.Error("something was written")
			}
		})
	}
}

func TestRestoreDataDirChecksShape(t *testing.T) {
	for _, c := range []struct {
		name  string
		parts []repo.Part
		want  string
	}{
		{"database is a folder", []repo.Part{{Name: DBFile, Tar: tarPart(tfile{name: DBFile, dir: true})}}, "not a file"},
		{"tls is a file", []repo.Part{{Name: DBFile, File: filePart("db")}, {Name: TLSDir, File: filePart("x")}}, "not a folder"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, id := backupTo(t, c.parts)
			_, err := RestoreDataDir(context.Background(), r, id, filepath.Join(t.TempDir(), "d"), RestoreDataOptions{})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestLinkInside(t *testing.T) {
	for _, c := range []struct {
		p, link string
		want    bool
	}{
		{"mail/a/x", "b", true},
		{"mail/a/x", "../b", true},
		{"mail/a/x", "../..", false},
		{"mail/x", "..", false},
		{"mail/x", ".", true},
		{"mail/x", "/mail", false},
		{"mail/x", "", false},
		{"tls/x", "../mail/y", false},
	} {
		if got := linkInside(c.p, c.link); got != c.want {
			t.Errorf("linkInside(%q, %q) = %v", c.p, c.link, got)
		}
	}
}

func TestRestoreDataDirLatestOnEmptyTarget(t *testing.T) {
	ctx := context.Background()
	s, err := local.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := repo.Init(ctx, s, repo.NewRecoveryKey(), repo.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RestoreDataDir(ctx, r, "latest", t.TempDir(), RestoreDataOptions{}); err == nil || !strings.Contains(err.Error(), "no backups") {
		t.Fatalf("err = %v", err)
	}
}
