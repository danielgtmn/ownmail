package control

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/lang"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// noticeWorld: the mail world with an admin of the whole server
// (ops@example.org) and one of bobsite.example.com only.
type noticeWorld struct {
	*mailWorld
	t            *testing.T
	opsID, domID string
}

func newNoticeWorld(t *testing.T) *noticeWorld {
	t.Helper()
	w := &noticeWorld{mailWorld: newMailWorld(t), t: t}
	ctx := context.Background()
	ops, err := w.svc.CreateAdmin(ctx, admin, "Ops@Example.org", newPassword(), all)
	if err != nil {
		t.Fatal(err)
	}
	dom, err := w.svc.CreateAdmin(ctx, admin, "dom@example.org", newPassword(), AdminAccess{Domains: []string{"bobsite.example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	w.opsID, w.domID = ops.ID, dom.ID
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

// actor is the admin with id, signed in the way via says.
func (w *noticeWorld) actor(id, via string) Actor {
	w.t.Helper()
	ad, err := w.svc.store.Admin(context.Background(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	a, err := w.svc.adminActor(context.Background(), ad, via)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

// byRecipient maps the mails to their recipients.
func byRecipient(mails []config.OutgoingMail) map[string]config.OutgoingMail {
	out := map[string]config.OutgoingMail{}
	for _, m := range mails {
		out[m.To] = m
	}
	return out
}

// TestNoticesOfBlockedMailboxes: a blocked mailbox is mailed to the
// admins of the whole server and to those of its domain; an admin who
// turned the mails off gets none, and with everyone off it counts as told.
func TestNoticesOfBlockedMailboxes(t *testing.T) {
	w := newNoticeWorld(t)
	ctx := context.Background()
	boxes, err := w.svc.store.MailboxesByID(ctx, w.bobBox, w.rootBox)
	if err != nil || len(boxes) != 2 {
		t.Fatalf("mailboxes %+v %v", boxes, err)
	}
	bobStorage, rootStorage := boxes[0].StorageID, boxes[1].StorageID
	block := func(ids ...string) {
		w.mail.set(func(f *fakeMail) {
			f.usage = nil
			for _, id := range ids {
				f.usage = append(f.usage, config.MailboxStatus{StorageID: id, Blocked: true, BlockedReason: "sent to 120 recipients within an hour"})
			}
		})
	}

	block(bobStorage)
	got := byRecipient(w.round())
	if len(got) != 2 {
		t.Fatalf("want mails to ops and dom, got %+v", got)
	}
	for _, to := range []string{"ops@example.org", "dom@example.org"} {
		m := got[to]
		if m.Subject != "Sending from info@bobsite.example.com was blocked" ||
			!strings.Contains(m.Text, "OwnMail stopped it from sending: it sent to 120 recipients within an hour. Mail to it still arrives.") ||
			!strings.Contains(m.Text, "https://"+testMailHost+"/admin/#/domains/bobsite.example.com/mailboxes/info") ||
			!strings.Contains(m.Text, "https://"+testMailHost+"/admin/#/admins/notices") {
			t.Fatalf("mail to %s: %+v", to, m)
		}
	}
	if !strings.Contains(got["dom@example.org"].Text, "because you manage bobsite.example.com on "+testMailHost+".") ||
		!strings.Contains(got["ops@example.org"].Text, "because you manage "+testMailHost+".") {
		t.Fatalf("why: %q / %q", got["dom@example.org"].Text, got["ops@example.org"].Text)
	}

	// A mailbox of another domain: only the admin of the whole server.
	block(bobStorage, rootStorage)
	got = byRecipient(w.round())
	if len(got) != 1 || got["ops@example.org"].Subject != "Sending from root@rootsite.example.com was blocked" {
		t.Fatalf("mails %+v", got)
	}

	// Allowed to send again: over.
	block()
	w.round()
	if ids := w.reported(); len(ids) != 0 {
		t.Fatalf("reported %v", ids)
	}

	// dom turns the mails off; with a token that is refused.
	dom := w.actor(w.domID, ViaSession)
	if _, err := w.svc.SetNotices(ctx, Actor{UserID: dom.UserID, Name: dom.Name, Admin: true, Via: ViaToken}, false); KindOf(err) != Forbidden {
		t.Fatalf("with a token: %v", err)
	}
	if v, err := w.svc.SetNotices(ctx, dom, false); err != nil || v.Notices {
		t.Fatalf("off: %+v %v", v, err)
	}
	acts, _ := w.svc.store.Activities(ctx, 1)
	if len(acts) != 1 || acts[0].Action != "admin.notices" || acts[0].Target != "dom@example.org" || acts[0].Detail != "off" {
		t.Fatalf("activity %+v", acts)
	}
	block(bobStorage)
	got = byRecipient(w.round())
	if len(got) != 1 || got["ops@example.org"].To == "" {
		t.Fatalf("mails %+v", got)
	}

	// Everyone off: nobody is mailed, and it is not tried again.
	if _, err := w.svc.SetNotices(ctx, w.actor(w.opsID, ViaSession), false); err != nil {
		t.Fatal(err)
	}
	block(bobStorage, rootStorage)
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed %+v", got)
	}
	if ids := w.reported(); len(ids) != 2 {
		t.Fatalf("reported %v", ids)
	}
}

// TestNoticesOfDNSRecords: records missing in two checks in a row are
// mailed, to the admins of the domain too; a start in between does not
// mail them again; once they are right, they are over.
func TestNoticesOfDNSRecords(t *testing.T) {
	w := newNoticeWorld(t)
	ctx := context.Background()
	d := newFakeDNS()
	w.svc.resolver, w.svc.mx = d, d
	start := w.now

	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed after one check: %+v", got)
	}
	w.now = start.Add(time.Hour)
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed before the next check: %+v", got)
	}
	w.now = start.Add(noticeDNSEvery)
	got := byRecipient(w.round())
	if len(got) != 2 {
		t.Fatalf("mails %+v", got)
	}
	ops, dom := got["ops@example.org"], got["dom@example.org"]
	if ops.Subject != "2 things on "+testMailHost+" need your attention" ||
		!strings.Contains(ops.Text, "DNS records of rootsite.example.com need attention") ||
		dom.Subject != "DNS records of bobsite.example.com need attention" ||
		!strings.Contains(dom.Text, "  - MX record bobsite.example.com: missing\n") ||
		!strings.Contains(dom.Text, "https://"+testMailHost+"/admin/#/domains/bobsite.example.com/dns") ||
		strings.Contains(dom.Text, "rootsite") {
		t.Fatalf("ops %q\ndom %q", ops.Text, dom.Text)
	}

	// A start forgets the checks; what was reported stays, without a mail.
	w.svc.notices = newNotifier()
	w.now = start.Add(noticeDNSEvery + time.Minute)
	if got := w.round(); len(got) != 0 || len(w.reported()) != 2 {
		t.Fatalf("after a start: mailed %+v, reported %v", got, w.reported())
	}

	recs, err := w.svc.MailRecords(ctx, System, "bobsite.example.com")
	if err != nil {
		t.Fatal(err)
	}
	needed := func(fn func(MailRecord)) {
		for _, r := range recs.Records {
			if !r.Optional && !strings.HasPrefix(r.Kind, "mail-host") {
				fn(r)
			}
		}
	}

	// A check whose lookups all fail changes nothing.
	needed(func(r MailRecord) { d.fail(r.FQDN, errors.New("timeout")) })
	w.now = start.Add(2*noticeDNSEvery + time.Minute)
	if w.round(); len(w.reported()) != 2 || w.svc.notices.dns["bobsite.example.com"].bad != 1 {
		t.Fatalf("reported %v, watch %+v", w.reported(), w.svc.notices.dns["bobsite.example.com"])
	}
	needed(func(r MailRecord) { d.fail(r.FQDN, nil) })

	// bobsite gets its records.
	for _, r := range recs.Records {
		if !r.Optional && !strings.HasPrefix(r.Kind, "mail-host") {
			d.put(r.FQDN, r.Type, r.Want)
		}
	}
	w.now = start.Add(3*noticeDNSEvery + time.Minute)
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed %+v", got)
	}
	if ids := w.reported(); len(ids) != 1 || ids[0] != noticeDNS+":rootsite.example.com" {
		t.Fatalf("reported %v", ids)
	}
}

func TestWrongRecords(t *testing.T) {
	recs := MailRecords{Records: []MailRecord{
		{Kind: MailRecordMX, Type: "MX", FQDN: "a.org", Status: RecordMissing},
		{Kind: MailRecordDKIM, Type: "TXT", FQDN: "s._domainkey.a.org", Status: RecordDifferent},
		{Kind: MailRecordDMARC, Type: "TXT", FQDN: "_dmarc.a.org", Status: RecordOK},
		{Kind: MailRecordAutoconfig, Type: "CNAME", FQDN: "autoconfig.a.org", Status: RecordMissing, Optional: true},
		{Kind: MailRecordHostSPF, Type: "TXT", FQDN: "mail.host", Status: RecordMissing},
		{Kind: MailRecordSPF, Type: "TXT", FQDN: "a.org", Status: RecordUnknown},
	}}
	wrong, unknown := wrongRecords(recs)
	want := []wrongRecord{{typ: "MX", name: "a.org", missing: true}, {typ: "TXT", name: "s._domainkey.a.org"}}
	if !slices.Equal(wrong, want) || !unknown {
		t.Fatalf("%v %v", wrong, unknown)
	}
}

// TestNoticesOfOwnNames: the certificate of a domain's own name for mail
// programs that is about to end is mailed, to the domain's admins too.
func TestNoticesOfOwnNames(t *testing.T) {
	w := newNoticeWorld(t)
	ctx := context.Background()
	if _, err := w.svc.SetMailDomainClientHost(ctx, admin, "bobsite.example.com", "mail.bobsite.example.com", ClientHostCNAME); err != nil {
		t.Fatal(err)
	}
	own := &ownCert{certs: []config.Certificate{{CertPEM: "x"}}, notAfter: w.now.Add(60 * 24 * time.Hour)}
	w.svc.certs = &mailCerts{own: map[string]*ownCert{"mail.bobsite.example.com": own}}
	if got := w.round(); len(got) != 0 {
		t.Fatalf("mailed a certificate valid for 60 days: %+v", got)
	}
	own.notAfter = w.now.Add(5 * 24 * time.Hour)
	got := byRecipient(w.round())
	if len(got) != 2 || got["dom@example.org"].Subject != "The certificate of mail.bobsite.example.com expires in 5 days" ||
		!strings.Contains(got["dom@example.org"].Text, "#/domains/bobsite.example.com/settings") {
		t.Fatalf("mails %+v", got)
	}
	own.notAfter = w.now.Add(90 * 24 * time.Hour)
	if w.round(); len(w.reported()) != 0 {
		t.Fatalf("reported %v", w.reported())
	}
}

// TestNoticesInTheAdminsLanguage: each admin gets the mail in the language
// they chose in the web interface; the activity log keeps English.
func TestNoticesInTheAdminsLanguage(t *testing.T) {
	if err := noticeTexts.Check(); err != nil {
		t.Fatal(err)
	}
	w := newNoticeWorld(t)
	if _, err := w.svc.store.SetAdminLanguage(context.Background(), w.domID, "de"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.store.SetAdminLanguage(context.Background(), w.opsID, "de"); err != nil {
		t.Fatal(err)
	}
	start := w.now
	w.mail.set(func(f *fakeMail) {
		f.certExpires = start.Add(3 * 24 * time.Hour)
		f.diskFree = int64p(1536 << 20)
	})
	got := w.round()
	if len(got) != 1 {
		t.Fatalf("mails %+v", got)
	}
	m := got[0]
	if m.Subject != "2 Dinge auf "+testMailHost+" brauchen deine Aufmerksamkeit" {
		t.Fatalf("subject %q", m.Subject)
	}
	for _, want := range []string{
		"Hallo,\n\neinige Dinge auf " + testMailHost + " brauchen deine Aufmerksamkeit.",
		"Das Zertifikat von " + testMailHost + " läuft in 3 Tagen ab",
		"Nur 1,5 GB sind frei. Unter 1 GB lehnt der Server neue Mails ab.",
		"Du bekommst diese Mail, weil du " + testMailHost + " verwaltest.",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("text lacks %q:\n%s", want, m.Text)
		}
	}
	acts, _ := w.svc.store.Activities(context.Background(), 5)
	if len(acts) == 0 || acts[0].Detail != "The certificate of "+testMailHost+" expires in 3 days; The server's disk is nearly full" {
		t.Fatalf("activity %+v", acts)
	}
	w.now = start.Add(7*24*time.Hour + time.Minute)
	if got := w.round(); len(got) != 1 || !strings.Contains(got[0].Text, "Das ist seit dem 25. November 2026 so.") {
		t.Fatalf("reminder %+v", got)
	}
}

// TestBackupReasonsInGerman: every stored reason of a failed backup has its
// German words for the mails about problems.
func TestBackupReasonsInGerman(t *testing.T) {
	for code, p := range targetProblems {
		if got := backupReason(p.msg)(lang.German); got == p.msg || got == "" {
			t.Errorf("%s: no German for %q", code, p.msg)
		}
	}
	for _, msg := range []string{backupRunMessage(codeUnknown, ""), backupRunMessage(codePruneFailed, ""), backupRunMessage(codePruneFailed, codeFull)} {
		if got := backupReason(msg)(lang.German); got == msg {
			t.Errorf("no German for %q", msg)
		}
	}
	if got := backupReason("something else")(lang.German); got != "something else" {
		t.Errorf("unknown reason %q", got)
	}
	if got := backupReason(backupRunMessage(codeUnknown, ""))(lang.English); got != backupRunMessage(codeUnknown, "") {
		t.Errorf("English %q", got)
	}
}
