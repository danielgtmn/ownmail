package backup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ownlabs-dev/ownmail/internal/backup/repo"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

func TestWriteMailExcept(t *testing.T) {
	ctx := context.Background()
	other := strings.Repeat("ab", 16)
	mailDir := t.TempDir()
	ms, err := storage.Open(mailDir, storage.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer ms.Close()
	for _, id := range []string{testStorageID, other} {
		if _, err := ms.Append(ctx, id, storage.Inbox, strings.NewReader("Subject: x\r\n\r\nbody\r\n"), storage.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
		// Calendars and contacts: a folder per mailbox below dav.
		d := filepath.Join(mailDir, "dav", id, "c1")
		os.MkdirAll(d, 0o700)
		os.WriteFile(filepath.Join(d, "ev1.ics"), []byte("BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n"), 0o600)
	}
	var buf bytes.Buffer
	if err := WriteMailExcept(&buf, mailDir, []string{testStorageID}); err != nil {
		t.Fatal(err)
	}
	recs := tarRecords(t, &buf)
	sawOther := map[string]bool{}
	for name, r := range recs {
		if strings.Contains(name, testStorageID) {
			t.Errorf("left-out mailbox in the stream: %s", name)
		}
		if _, ok := r[repo.PAXSkipped]; ok {
			t.Errorf("reported as left out: %s", name)
		}
		for _, d := range MailboxDirs {
			if strings.HasPrefix(name, MailDir+"/"+d+"/"+other) {
				sawOther[d] = true
			}
		}
	}
	if !sawOther["messages"] || !sawOther["dav"] || recs[MailDir+"/mail.db"] == nil {
		t.Fatalf("the other mailbox or the index is missing: %v", sawOther)
	}
}
