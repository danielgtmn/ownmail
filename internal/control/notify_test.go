package control

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// noticeWorld: the mail world with an admin of the whole server
// (ops@example.org) and one of bobsite.example.com only.
type noticeWorld struct {
	*mailWorld
	t *testing.T
}

func newNoticeWorld(t *testing.T) *noticeWorld {
	t.Helper()
	w := &noticeWorld{mailWorld: newMailWorld(t), t: t}
	ctx := context.Background()
	if _, err := w.svc.CreateAdmin(ctx, admin, "Ops@Example.org", newPassword(), all); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CreateAdmin(ctx, admin, "dom@example.org", newPassword(), AdminAccess{Domains: []string{"bobsite.example.com"}}); err != nil {
		t.Fatal(err)
	}
	return w
}

// round runs one round and returns the mails it sent.
func (w *noticeWorld) round() []config.OutgoingMail {
	w.t.Helper()
	w.mail.set(func(f *fakeMail) { f.sent = nil })
	if err := w.svc.notifyRound(context.Background()); err != nil {
		w.t.Fatal(err)
	}
	var out []config.OutgoingMail
	w.mail.set(func(f *fakeMail) { out = f.sent })
	return out
}

func (w *noticeWorld) reported() []string {
	w.t.Helper()
	list, err := w.svc.store.Notices(context.Background())
	if err != nil {
		w.t.Fatal(err)
	}
	var ids []string
	for _, n := range list {
		ids = append(ids, n.ID)
	}
	return ids
}

func int64p(n int64) *int64 { return &n }

// TestNoticesWhenProblemsStartLastAndEnd: a new problem is mailed at once
// to the admins of the whole server only, one mail for everything found;
// it is not mailed again until a week passed; once over it is forgotten
// without a mail and mailed again when it comes back.
func TestNoticesWhenProblemsStartLastAndEnd(t *testing.T) {
	w := newNoticeWorld(t)
	if got := w.round(); len(got) != 0 {
		t.Fatalf("nothing wrong, but mailed %+v", got)
	}

	start := w.now
	w.mail.set(func(f *fakeMail) {
		f.certExpires = start.Add(3 * 24 * time.Hour)
		f.diskFree = int64p(1536 << 20) // 1.5 GB, the service needs 1 GB
	})
	got := w.round()
	if len(got) != 1 {
		t.Fatalf("want one mail to the admin of the whole server, got %+v", got)
	}
	m := got[0]
	if m.To != "ops@example.org" || m.From != "no-reply@"+testMailHost || m.FromName != "OwnMail" ||
		m.Subject != "2 things on "+testMailHost+" need your attention" {
		t.Fatalf("mail %+v", m)
	}
	for _, want := range []string{
		"The certificate of " + testMailHost + " expires in 3 days",
		"The server's disk is nearly full",
		"Only 1.5 GB are free. Below 1 GB the server refuses new mail.",
		"https://" + testMailHost + "/admin/#/status",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, m.Text)
		}
	}
	acts, _ := w.svc.store.Activities(context.Background(), 5)
	if len(acts) == 0 || acts[0].Action != "notice.sent" || acts[0].Target != "ops@example.org" ||
		acts[0].Detail != "The certificate of "+testMailHost+" expires in 3 days; The server's disk is nearly full" {
		t.Fatalf("activity %+v", acts)
	}

	// The next rounds of the week say nothing new.
	w.now = start.Add(6 * 24 * time.Hour)
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed again within the week: %+v", got)
	}

	// After a week, a reminder; the certificate has expired by now.
	w.now = start.Add(7*24*time.Hour + time.Minute)
	got = w.round()
	if len(got) != 1 || !strings.Contains(got[0].Text, "The certificate of "+testMailHost+" has expired") ||
		!strings.Contains(got[0].Text, "This has been the case since 25 November 2026.") {
		t.Fatalf("reminder %+v", got)
	}

	// The disk gets space: forgotten, without a mail.
	w.mail.set(func(f *fakeMail) { f.diskFree = int64p(50 << 30) })
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed that a problem is over: %+v", got)
	}
	if ids := w.reported(); len(ids) != 1 || ids[0] != noticeCertificate {
		t.Fatalf("reported %v", ids)
	}

	// While the mail service does not answer, nothing it reports is over.
	w.mail.set(func(f *fakeMail) { f.statusErr = errors.New("down") })
	w.round()
	if ids := w.reported(); len(ids) != 1 {
		t.Fatalf("reported %v while the mail service was down", ids)
	}
	w.mail.set(func(f *fakeMail) { f.statusErr = nil })

	// It comes back full: mailed at once, as the only thing.
	w.mail.set(func(f *fakeMail) { f.diskFree = int64p(100 << 20) })
	got = w.round()
	if len(got) != 1 || got[0].Subject != "The server's disk is full: new mail is refused" ||
		!strings.Contains(got[0].Text, "Only 100 MB are free; the server needs at least 1 GB to accept mail.") {
		t.Fatalf("mail %+v", got)
	}
}

// TestNoticesStayDueUntilMailed: a notice that could not be mailed (no
// mail host name yet, sending failed) is tried again next round.
func TestNoticesStayDueUntilMailed(t *testing.T) {
	w := newNoticeWorld(t)
	w.mail.set(func(f *fakeMail) { f.diskFree = int64p(10 << 20) })

	w.svc.settingsMu.Lock()
	w.svc.settings.mailHost = ""
	w.svc.settingsMu.Unlock()
	if got := w.round(); len(got) != 0 || len(w.reported()) != 0 {
		t.Fatalf("without a mail host: mailed %+v, reported %v", got, w.reported())
	}
	if _, err := w.svc.UpdateSettings(context.Background(), admin, SettingsUpdate{MailHost: strp(testMailHost)}); err != nil {
		t.Fatal(err)
	}

	w.mail.set(func(f *fakeMail) { f.sendErr = errors.New("refused") })
	if w.round(); len(w.reported()) != 0 {
		t.Fatalf("reported %v though no mail went out", w.reported())
	}
	w.mail.set(func(f *fakeMail) { f.sendErr = nil })
	if got := w.round(); len(got) != 1 || len(w.reported()) != 1 {
		t.Fatalf("mailed %+v, reported %v", got, w.reported())
	}
}

// TestNoticesOfBackups: a failed backup is mailed (one cut off by a stop
// is not), and a target without a backup that worked for longer than its
// alert days.
func TestNoticesOfBackups(t *testing.T) {
	w := newNoticeWorld(t)
	ctx := context.Background()
	tg, err := w.svc.store.AddBackupTarget(ctx, store.BackupTarget{Name: "Storage Box", Kind: "sftp", RepositoryID: "r1", AlertDays: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	run := func(status, msg string) {
		t.Helper()
		// Runs end one after the other: the newest is the one with the
		// latest end (ties go by the random id).
		w.now = w.now.Add(time.Minute)
		if _, err := w.svc.store.AddBackupRun(ctx, store.BackupRun{ID: newRunID(), TargetID: tg.ID, Trigger: triggerSchedule,
			Status: status, StartedAt: w.now, FinishedAt: w.now, Error: msg}, backupKeepRuns); err != nil {
			t.Fatal(err)
		}
	}

	run(store.BackupFailed, backupRunMessage(codeStopped, ""))
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed a backup cut off by a stop: %+v", got)
	}

	run(store.BackupFailed, backupRunMessage(codeUnknown, ""))
	got := w.round()
	if len(got) != 1 || got[0].Subject != "A backup to Storage Box failed" ||
		!strings.Contains(got[0].Text, "The newest backup did not work: the backup failed; the server log has the details.") ||
		!strings.Contains(got[0].Text, "https://"+testMailHost+"/admin/#/backups/"+tg.ID) {
		t.Fatalf("mail %+v", got)
	}

	// Three days without a backup that worked.
	w.now = w.now.Add(3 * 24 * time.Hour)
	got = w.round()
	if len(got) != 1 || got[0].Subject != "No backup to Storage Box for 2 days" ||
		!strings.Contains(got[0].Text, "None has worked yet.") {
		t.Fatalf("mail %+v", got)
	}

	// A backup works: both are over.
	run(store.BackupSucceeded, "")
	if got := w.round(); len(got) != 0 || len(w.reported()) != 0 {
		t.Fatalf("mailed %+v, reported %v", got, w.reported())
	}
}

func TestNoticeWording(t *testing.T) {
	for n, want := range map[int64]string{512 << 10: "512 KB", 300 << 20: "300 MB", 1 << 30: "1 GB", 3<<30 + 300<<20: "3.3 GB"} {
		if got := formatBytes(n); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", n, got, want)
		}
	}
	if plural(1, "day") != "1 day" || plural(0, "day") != "0 days" {
		t.Error("plural")
	}
}
