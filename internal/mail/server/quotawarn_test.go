package server

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/lang"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/mailtest"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// newQuiet opens a server on data without listeners and without running
// it, so a test drives checkQuotas itself.
func newQuiet(t *testing.T, data string) *Server {
	t.Helper()
	srv, err := New(Options{
		DataDir:     data,
		AdminSocket: filepath.Join(socketDir(t), "admin.sock"),
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
		FreeBytes:   func() (int64, error) { return 10 << 30, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv
}

func nearlyFullMails(t *testing.T, st *storage.Store, id string) int {
	t.Helper()
	n := 0
	for _, m := range readInbox(t, st, id) {
		if strings.Contains(m, "Subject: "+nearlyFullTexts.Text(lang.English, "subject")) {
			n++
		}
	}
	return n
}

// TestNearlyFullOnce: a mailbox at 90 % of its quota gets one mail, not
// again on the next check or after a restart; once it has room again and
// gets nearly full again, it gets another. Mailboxes without a quota and
// below the mark get none.
func TestNearlyFullOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	data := t.TempDir()
	srv := newQuiet(t, data)
	cfg := testConfig(t)
	cfg.Mailboxes[0].QuotaBytes = 10000
	cfg.Mailboxes = append(cfg.Mailboxes,
		config.Mailbox{StorageID: idBob, Address: "bob@example.org", PasswordHash: mailtest.Hash},                                   // no quota
		config.Mailbox{StorageID: mailtest.ID('c'), Address: "carol@example.org", PasswordHash: mailtest.Hash, QuotaBytes: 1 << 20}) // far from full
	if err := srv.Load(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	big := "Subject: big\r\n\r\n" + strings.Repeat("x", 9020) + "\r\n"
	for _, id := range []string{idAlice, idBob, mailtest.ID('c')} {
		if _, err := srv.store.Append(ctx, id, storage.Inbox, strings.NewReader(big), storage.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	check := func(s *Server) {
		t.Helper()
		if err := s.checkQuotas(ctx); err != nil {
			t.Fatal(err)
		}
	}
	check(srv)
	if n := nearlyFullMails(t, srv.store, idAlice); n != 1 {
		t.Fatalf("alice got %d warnings, want 1", n)
	}
	msg := readInbox(t, srv.store, idAlice)[1]
	for _, want := range []string{"From: \"OwnMail\" <no-reply@mail.example.net>", "To: <alice@example.org>", "Auto-Submitted: auto-generated", "https://mail.example.net/"} {
		if !strings.Contains(msg, want) {
			t.Errorf("warning lacks %q:\n%s", want, msg)
		}
	}
	if n := nearlyFullMails(t, srv.store, idBob); n != 0 {
		t.Errorf("bob (no quota) got %d warnings", n)
	}
	if n := nearlyFullMails(t, srv.store, mailtest.ID('c')); n != 0 {
		t.Errorf("carol (far from full) got %d warnings", n)
	}

	check(srv)
	if n := nearlyFullMails(t, srv.store, idAlice); n != 1 {
		t.Fatalf("after a second check alice has %d warnings, want 1", n)
	}

	// A restart remembers it.
	if err := srv.shutdown(); err != nil {
		t.Fatal(err)
	}
	srv = newQuiet(t, data)
	defer srv.shutdown()
	check(srv)
	if n := nearlyFullMails(t, srv.store, idAlice); n != 1 {
		t.Fatalf("after a restart alice has %d warnings, want 1", n)
	}

	// Room again (a larger quota), then nearly full again: told again.
	cfg.Mailboxes[0].QuotaBytes = 100000
	if err := srv.Load(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	check(srv)
	if w, _ := srv.store.QuotaWarnings(ctx); len(w) != 0 {
		t.Fatalf("still marked as told with room again: %v", w)
	}
	cfg.Mailboxes[0].QuotaBytes = 11000 // still over 90 %, with room for the mail
	if err := srv.Load(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	check(srv)
	if n := nearlyFullMails(t, srv.store, idAlice); n != 2 {
		t.Fatalf("nearly full again: alice has %d warnings, want 2", n)
	}
}

// TestNearlyFullNoRoom: a mailbox full to the last byte cannot take the
// mail; it is not marked as told, so it gets the mail once it has room.
func TestNearlyFullNoRoom(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	srv := newQuiet(t, t.TempDir())
	defer srv.shutdown()
	cfg := testConfig(t)
	cfg.Mailboxes[0].QuotaBytes = 9200
	if err := srv.Load(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	msg := "Subject: big\r\n\r\n" + strings.Repeat("x", 9180) + "\r\n"
	if _, err := srv.store.Append(ctx, idAlice, storage.Inbox, strings.NewReader(msg), storage.AppendOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := srv.checkQuotas(ctx); err != nil {
		t.Fatal(err)
	}
	if w, _ := srv.store.QuotaWarnings(ctx); len(w) != 0 {
		t.Fatalf("marked as told without the mail: %v", w)
	}
	cfg.Mailboxes[0].QuotaBytes = 10150 // still over 90 %, with room for the mail
	if err := srv.Load(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if err := srv.checkQuotas(ctx); err != nil {
		t.Fatal(err)
	}
	if n := nearlyFullMails(t, srv.store, idAlice); n != 1 {
		t.Fatalf("alice got %d warnings, want 1", n)
	}
}

func TestFormatSize(t *testing.T) {
	t.Parallel()
	for n, want := range map[int64]string{500: "1 KB", 9200: "9 KB", 5 << 20: "5 MB", 1536 << 10: "1.5 MB", 2 << 30: "2 GB", 2560 << 20: "2.5 GB"} {
		if got := formatSize(n); got != want {
			t.Errorf("formatSize(%d) = %q, want %q", n, got, want)
		}
	}
}

// TestNearlyFullInTheMailboxLanguage: the warning is in the language the
// person chose in the mailbox area, with sizes written that way.
func TestNearlyFullInTheMailboxLanguage(t *testing.T) {
	if err := nearlyFullTexts.Check(); err != nil {
		t.Fatal(err)
	}
	raw, err := nearlyFullMessage(lang.German, "mail.example.net", "alice@example.org", 1932735284, 2<<30, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	body, _ := io.ReadAll(msg.Body)
	text := string(body)
	if enc := msg.Header.Get("Content-Transfer-Encoding"); strings.EqualFold(enc, "quoted-printable") {
		b, _ := io.ReadAll(quotedprintable.NewReader(strings.NewReader(text)))
		text = string(b)
	}
	if subject != "Dein Postfach ist fast voll" {
		t.Errorf("subject %q", subject)
	}
	if !strings.Contains(text, "Dein Postfach alice@example.org belegt 1,8 GB von 2 GB (90 %).") {
		t.Errorf("text:\n%s", text)
	}
}
