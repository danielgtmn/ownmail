package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Notifications by mail (issue #24): when something needs an admin,
// OwnMail mails them instead of waiting until someone opens the
// administration. A round looks at what is wrong now (the mail host's
// certificate, the disk, backups) and compares it with what was reported
// before (store.Notice):
//
//   - a problem that is new is mailed at once;
//   - one that lasts is mailed again after noticeRemindAfter;
//   - one that is over is forgotten, without a mail, so it is mailed again
//     when it comes back.
//
// What one round finds for one admin goes out as one mail, from
// no-reply@<mail host> (the mail service accepts that sender; the mail
// host's SPF record covers it). Problems of the whole server go to the
// admins who manage the whole server. A problem stays unreported (and is
// tried again next round) while there is no mail host name, no mail
// service or no admin could be mailed.

// noticeTick is how often RunNotifications looks; a backup that ended
// makes it look at once. A variable for tests.
var noticeTick = time.Hour

const (
	// noticeRemindAfter: a problem that lasts is mailed again after this.
	noticeRemindAfter = 7 * 24 * time.Hour
	// noticeSender is the local part of the sender at the mail host.
	noticeSender = "no-reply"
	// noticeDiskMargin: the disk counts as nearly full below this many
	// times the free space the mail service needs to accept mail.
	noticeDiskMargin = 2
)

// IDs of notices; backups add ":<target id>".
const (
	noticeCertificate   = "certificate"
	noticeDisk          = "disk"
	noticeBackupFailed  = "backup-failed"
	noticeBackupOverdue = "backup-overdue"
)

// MailSender is the part of the mail service's admin socket that sends a
// message of OwnMail itself; *config.Client satisfies it.
type MailSender interface {
	Send(ctx context.Context, m config.OutgoingMail) error
}

// notifier wakes RunNotifications.
type notifier struct {
	wake chan struct{}
}

func newNotifier() *notifier { return &notifier{wake: make(chan struct{}, 1)} }

// poke makes RunNotifications look at once (one pending wake-up is enough).
func (n *notifier) poke() {
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// notice is one problem as an admin reads it.
type notice struct {
	id string
	// title is one line; alone in a mail it is the subject.
	title string
	// text says what it means and what to do.
	text string
	// page is the place in the administration (after /admin/), "" for none.
	page string
}

// RunNotifications mails admins about problems until ctx ends.
func (s *Service) RunNotifications(ctx context.Context) {
	tick := time.NewTicker(noticeTick)
	defer tick.Stop()
	for {
		if err := s.notifyRound(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("notifying admins by mail failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		case <-s.notices.wake:
		}
	}
}

// notifyRound looks at what is wrong now and mails what is due.
func (s *Service) notifyRound(ctx context.Context) error {
	now := s.now()
	current, checked := s.currentProblems(ctx, now)
	reported, err := s.store.Notices(ctx)
	if err != nil {
		return err
	}
	byID := map[string]store.Notice{}
	var over []string
	for _, n := range reported {
		byID[n.ID] = n
		if !slices.ContainsFunc(current, func(c notice) bool { return c.id == n.ID }) && checked[noticeKind(n.ID)] {
			over = append(over, n.ID)
		}
	}
	if err := s.store.DeleteNotices(ctx, over); err != nil {
		return err
	}
	var due []notice
	for _, c := range current {
		if n, ok := byID[c.id]; ok {
			if now.Sub(n.SentAt) < noticeRemindAfter {
				continue
			}
			c.text += fmt.Sprintf("\n\nThis has been the case since %s.", n.Since.UTC().Format("2 January 2006"))
		}
		due = append(due, c)
	}
	if len(due) == 0 {
		return nil
	}
	sent, err := s.mailNotices(ctx, due)
	if err != nil || !sent {
		return err
	}
	for _, c := range due {
		since := now
		if n, ok := byID[c.id]; ok {
			since = n.Since
		}
		if err := s.store.PutNotice(ctx, store.Notice{ID: c.id, Since: since, SentAt: now}); err != nil {
			return err
		}
	}
	return nil
}

// noticeKind is the kind of problem a notice id names.
func noticeKind(id string) string {
	kind, _, _ := strings.Cut(id, ":")
	return kind
}

// currentProblems lists what is wrong now. checked tells which kinds could
// be looked at: a notice of a kind that could not (the mail service did
// not answer) is not over just because it is missing.
func (s *Service) currentProblems(ctx context.Context, now time.Time) (list []notice, checked map[string]bool) {
	checked = map[string]bool{}
	if s.mail != nil {
		sctx, cancel := context.WithTimeout(ctx, mailTimeout)
		st, err := s.mail.Status(sctx)
		cancel()
		if err == nil {
			checked[noticeCertificate], checked[noticeDisk] = true, true
			if n, ok := certificateNotice(s.MailHost(), st.CertificateExpires, now); ok {
				list = append(list, n)
			}
			if n, ok := diskNotice(st); ok {
				list = append(list, n)
			}
		} else if ctx.Err() == nil {
			slog.Warn("notifications: the mail service could not be asked about its state", "err", err)
		}
	}
	backups, err := s.backupProblems(ctx, now)
	if err == nil {
		checked[noticeBackupFailed], checked[noticeBackupOverdue] = true, true
		list = append(list, backups...)
	} else if ctx.Err() == nil {
		slog.Warn("notifications: the backup targets could not be read", "err", err)
	}
	return list, checked
}

// certificateNotice: the mail host's certificate expires within
// certWarnBefore, which means renewing it failed (it is renewed well
// before that). None while there is no certificate yet: the status page
// says so, and one is requested once the name points here.
func certificateNotice(host string, expires, now time.Time) (notice, bool) {
	if expires.IsZero() {
		return notice{}, false
	}
	left := expires.Sub(now)
	if left >= certWarnBefore {
		return notice{}, false
	}
	n := notice{id: noticeCertificate, page: "#/status"}
	what := "the mail server"
	if host != "" {
		what = host
	}
	if left <= 0 {
		n.title = "The certificate of " + what + " has expired"
		n.text = "Mail programs cannot connect securely any more, and other servers may stop delivering mail. " +
			"The status page shows what stands in the way of a new certificate."
	} else {
		days := int(left.Hours() / 24)
		n.title = fmt.Sprintf("The certificate of %s expires in %s", what, plural(days, "day"))
		n.text = "It should have been renewed already. Once it expires, mail programs cannot connect securely. " +
			"The status page shows what stands in the way of a new certificate."
	}
	return n, true
}

// diskNotice: the disk where the mail service keeps mail is nearly full.
func diskNotice(st config.Status) (notice, bool) {
	if st.DiskFreeBytes == nil || st.DiskMinFreeBytes <= 0 {
		return notice{}, false
	}
	free, need := *st.DiskFreeBytes, st.DiskMinFreeBytes
	if free >= noticeDiskMargin*need {
		return notice{}, false
	}
	n := notice{id: noticeDisk, page: "#/status"}
	if free < need {
		n.title = "The server's disk is full: new mail is refused"
		n.text = fmt.Sprintf("Only %s are free; the server needs at least %s to accept mail. "+
			"Other servers keep trying for a few days, then they give up and the mail is lost. "+
			"Free space on the server or give it a larger disk.", formatBytes(free), formatBytes(need))
	} else {
		n.title = "The server's disk is nearly full"
		n.text = fmt.Sprintf("Only %s are free. Below %s the server refuses new mail. "+
			"Free space on the server or give it a larger disk.", formatBytes(free), formatBytes(need))
	}
	return n, true
}

// backupProblems: backup targets whose newest backup failed, and those
// without a backup that worked for longer than their alert days.
func (s *Service) backupProblems(ctx context.Context, now time.Time) ([]notice, error) {
	targets, err := s.store.BackupTargets(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, t := range targets {
		if !t.RestoreOnly {
			ids = append(ids, t.ID)
		}
	}
	last, lastOK, err := s.store.LastBackupRuns(ctx, ids)
	if err != nil {
		return nil, err
	}
	stopped := backupRunMessage(codeStopped, "")
	var list []notice
	for _, t := range targets {
		if t.RestoreOnly {
			continue
		}
		page := "#/backups/" + t.ID
		// A backup cut off because the server stopped runs again when it
		// is back: not a failure to tell anyone about.
		if r := last[t.ID]; r != nil && r.Status == store.BackupFailed && r.Error != stopped {
			text := "The newest backup did not work"
			if r.Error != "" {
				text += ": " + r.Error
			}
			text += ". Until a backup works, the server's data is not backed up to this place."
			list = append(list, notice{id: noticeBackupFailed + ":" + t.ID, title: "A backup to " + t.Name + " failed", text: text, page: page})
		}
		if backupOverdue(t, lastOK[t.ID], now) {
			text := fmt.Sprintf("No backup to this place has worked for more than %s.", plural(t.AlertDays, "day"))
			if ok := lastOK[t.ID]; ok != nil {
				text += " The last one that worked was on " + ok.FinishedAt.UTC().Format("2 January 2006") + "."
			} else {
				text += " None has worked yet."
			}
			list = append(list, notice{id: noticeBackupOverdue + ":" + t.ID, title: "No backup to " + t.Name + " for " + plural(t.AlertDays, "day"), text: text, page: page})
		}
	}
	return list, nil
}

// mailNotices mails the notices to every admin who manages the whole
// server. sent is false when nobody could be mailed, so the notices stay
// due; an admin who could not be mailed is only logged.
func (s *Service) mailNotices(ctx context.Context, due []notice) (sent bool, err error) {
	sender, ok := s.mail.(MailSender)
	host := s.MailHost()
	if !ok || host == "" {
		return false, nil
	}
	admins, err := s.store.Admins(ctx)
	if err != nil {
		return false, err
	}
	m := noticeMail(host, due)
	var errs []error
	for _, a := range admins {
		if a.DomainsOnly {
			continue
		}
		m.To = a.Email
		sctx, cancel := context.WithTimeout(ctx, mailTimeout)
		err := sender.Send(sctx, m)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("to %s: %w", a.Email, err))
			continue
		}
		sent = true
		titles := make([]string, len(due))
		for i, n := range due {
			titles[i] = n.title
		}
		s.record(ctx, System, "notice.sent", a.Email, strings.Join(titles, "; "))
	}
	if err := errors.Join(errs...); err != nil {
		slog.Warn("a notice could not be mailed to every admin", "err", err)
	}
	return sent, nil
}

// noticeMail is the mail of the notices (without the recipient).
func noticeMail(host string, due []notice) config.OutgoingMail {
	subject := due[0].title
	if len(due) > 1 {
		subject = fmt.Sprintf("%d things on %s need your attention", len(due), host)
	}
	var b strings.Builder
	b.WriteString("Hello,\n\n")
	if len(due) == 1 {
		b.WriteString("something on " + host + " needs your attention.\n\n")
	} else {
		b.WriteString("some things on " + host + " need your attention.\n\n")
	}
	for _, n := range due {
		b.WriteString(n.title + "\n" + strings.Repeat("-", len([]rune(n.title))) + "\n")
		b.WriteString(n.text + "\n")
		if n.page != "" {
			b.WriteString("https://" + host + "/admin/" + n.page + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString("You get this mail because you manage " + host + ". " +
		"While a problem lasts, you are reminded once a week.\n")
	return config.OutgoingMail{From: noticeSender + "@" + host, FromName: "OwnMail", Subject: subject, Text: b.String()}
}

// plural is "1 day" or "3 days".
func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// formatBytes is a size for people: "512 MB", "1.5 GB".
func formatBytes(n int64) string {
	const mb, gb = 1 << 20, 1 << 30
	switch {
	case n >= gb:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/gb), ".0") + " GB"
	case n >= mb:
		return fmt.Sprintf("%d MB", n/mb)
	default:
		return fmt.Sprintf("%d KB", n/1024)
	}
}
