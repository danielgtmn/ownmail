package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Notifications by mail (issue #24): when something needs an admin,
// OwnMail mails them instead of waiting until someone opens the
// administration. A round looks at what is wrong now (the mail host's
// certificate, the disk, backups, blocked mailboxes, the domains' DNS
// records and the certificates of their own names) and compares it with
// what was reported before (store.Notice):
//
//   - a problem that is new is mailed at once;
//   - one that lasts is mailed again after noticeRemindAfter;
//   - one that is over is forgotten, without a mail, so it is mailed again
//     when it comes back.
//
// What one round finds for one admin goes out as one mail, from
// no-reply@<mail host> (the mail service accepts that sender; the mail
// host's SPF record covers it). Problems of the whole server go to the
// admins who manage the whole server, problems of a domain also to the
// admins of that domain; an admin who turned the mails off gets none. A
// problem stays unreported (and is tried again next round) while there is
// no mail host name or no mail service, or while sending failed to
// everyone it was for.

// noticeTick is how often RunNotifications looks; a backup that ended or
// a mailbox that was blocked makes it look at once. noticeDNSEvery is how
// often a domain's DNS records are looked up. Variables for tests.
var (
	noticeTick     = time.Hour
	noticeDNSEvery = 6 * time.Hour
)

const (
	// noticeRemindAfter: a problem that lasts is mailed again after this.
	noticeRemindAfter = 7 * 24 * time.Hour
	// noticeSender is the local part of the sender at the mail host.
	noticeSender = "no-reply"
	// noticeDiskMargin: the disk counts as nearly full below this many
	// times the free space the mail service needs to accept mail.
	noticeDiskMargin = 2
	// noticeDNSBadChecks: DNS records are reported once this many checks
	// in a row found some missing or wrong, so a change on its way through
	// the nameservers is not.
	noticeDNSBadChecks = 2
)

// IDs of notices; backups add ":<target id>", blocked mailboxes
// ":<storage id>", the DNS records, the own name's certificate and the
// TLS reports of a domain ":<domain>", a server address in a blocklist
// ":<address>".
const (
	noticeCertificate    = "certificate"
	noticeDisk           = "disk"
	noticeBackupFailed   = "backup-failed"
	noticeBackupOverdue  = "backup-overdue"
	noticeBlocked        = "blocked"
	noticeDNS            = "dns"
	noticeOwnCertificate = "own-certificate"
	noticeListed         = "listed"
)

// MailSender is the part of the mail service's admin socket that sends a
// message of OwnMail itself; *config.Client satisfies it.
type MailSender interface {
	Send(ctx context.Context, m config.OutgoingMail) error
}

// notifier wakes RunNotifications and keeps what the DNS checks found.
type notifier struct {
	wake chan struct{}
	// mu serializes rounds and guards dns.
	mu sync.Mutex
	// dns is the newest DNS check of each active domain.
	dns map[string]*dnsWatch
}

// dnsWatch is what the DNS checks of a domain found: bad counts the checks
// in a row that found records missing or wrong, wrong lists them.
type dnsWatch struct {
	checkedAt time.Time
	bad       int
	wrong     []string
}

func newNotifier() *notifier {
	return &notifier{wake: make(chan struct{}, 1), dns: map[string]*dnsWatch{}}
}

// poke makes RunNotifications look at once (one pending wake-up is enough).
func (n *notifier) poke() {
	if n == nil {
		return
	}
	select {
	case n.wake <- struct{}{}:
	default:
	}
}

// notice is one problem as an admin reads it.
type notice struct {
	id string
	// domain is the mail domain it is about; "" for the whole server.
	domain string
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
	s.notices.mu.Lock()
	defer s.notices.mu.Unlock()
	now := s.now()
	reported, err := s.store.Notices(ctx)
	if err != nil {
		return err
	}
	byID := map[string]store.Notice{}
	for _, n := range reported {
		byID[n.ID] = n
	}
	current, checked := s.currentProblems(ctx, now, byID)
	var over []string
	for _, n := range reported {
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
	done, err := s.mailNotices(ctx, due)
	if err != nil {
		return err
	}
	for _, c := range due {
		if !done[c.id] {
			continue
		}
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
func (s *Service) currentProblems(ctx context.Context, now time.Time, reported map[string]store.Notice) (list []notice, checked map[string]bool) {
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
			if n, ok := s.listedProblem(ctx); ok {
				checked[noticeListed] = true
				list = append(list, n...)
			}
			blocked, err := s.blockedProblems(ctx, st)
			if err == nil {
				checked[noticeBlocked] = true
				list = append(list, blocked...)
			} else if ctx.Err() == nil {
				slog.Warn("notifications: the mailboxes could not be read", "err", err)
			}
		} else if ctx.Err() == nil {
			slog.Warn("notifications: the mail service could not be asked about its state", "err", err)
		}
	}
	domains, err := s.store.MailDomains(ctx)
	if err == nil {
		checked[noticeOwnCertificate] = true
		list = append(list, s.ownCertificateProblems(domains, now)...)
		if dns, ok := s.dnsProblems(ctx, now, domains, reported); ok {
			checked[noticeDNS] = true
			list = append(list, dns...)
		}
		if tls, ok := s.tlsProblems(ctx, now, domains); ok {
			checked[noticeTLS] = true
			list = append(list, tls...)
		}
	} else if ctx.Err() == nil {
		slog.Warn("notifications: the mail domains could not be read", "err", err)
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

// blockedProblems: mailboxes the mail service stopped from sending (it
// does so when a mailbox behaves as if its password was stolen).
func (s *Service) blockedProblems(ctx context.Context, st config.Status) ([]notice, error) {
	if !slices.ContainsFunc(st.Mailboxes, func(m config.MailboxStatus) bool { return m.Blocked }) {
		return nil, nil
	}
	boxes, err := s.store.Mailboxes(ctx, "")
	if err != nil {
		return nil, err
	}
	byStorage := map[string]store.Mailbox{}
	for _, b := range boxes {
		byStorage[b.StorageID] = b
	}
	var list []notice
	for _, m := range st.Mailboxes {
		b, ok := byStorage[m.StorageID]
		if !m.Blocked || !ok {
			continue
		}
		addr := b.LocalPart + "@" + b.Domain
		text := "OwnMail stopped it from sending"
		if r := strings.TrimSpace(m.BlockedReason); r != "" {
			text += ": it " + r
		}
		text += ". Mail to it still arrives. If its password may have been stolen, change it; " +
			"then allow sending again on the mailbox's page."
		list = append(list, notice{id: noticeBlocked + ":" + m.StorageID, domain: b.Domain,
			title: "Sending from " + addr + " was blocked", text: text,
			page: "#/domains/" + b.Domain + "/mailboxes/" + b.LocalPart})
	}
	return list, nil
}

// ownCertificateProblems: the certificate of a domain's own name for mail
// programs expires within certWarnBefore (renewing it failed). None for a
// name that never had one: the DNS records say what is missing.
func (s *Service) ownCertificateProblems(domains []store.MailDomain, now time.Time) []notice {
	var list []notice
	for _, d := range domains {
		if !d.Active || d.ClientHost == "" {
			continue
		}
		end := s.ownCertNotAfter(d.ClientHost)
		if end.IsZero() || end.Sub(now) >= certWarnBefore {
			continue
		}
		n := notice{id: noticeOwnCertificate + ":" + d.Domain, domain: d.Domain, page: "#/domains/" + d.Domain + "/settings"}
		if left := end.Sub(now); left <= 0 {
			n.title = "The certificate of " + d.ClientHost + " has expired"
			n.text = "Mail programs of " + d.Domain + " are told to use " + s.MailHost() + " until there is a new one; " +
				"programs set up with " + d.ClientHost + " cannot connect securely."
		} else {
			n.title = fmt.Sprintf("The certificate of %s expires in %s", d.ClientHost, plural(int(left.Hours()/24), "day"))
			n.text = "It should have been renewed already. Check that " + d.ClientHost + " still points to this server; " +
				"once the certificate expires, programs set up with that name cannot connect securely."
		}
		list = append(list, n)
	}
	return list
}

// dnsProblems: active domains whose DNS records were missing or wrong in
// noticeDNSBadChecks checks in a row (each domain is looked up every
// noticeDNSEvery). A domain reported before stays reported until a check
// finds its records right, also while the first checks after a start have
// not settled yet. ok is false while there is no mail host name.
func (s *Service) dnsProblems(ctx context.Context, now time.Time, domains []store.MailDomain, reported map[string]store.Notice) (list []notice, ok bool) {
	if s.MailHost() == "" {
		return nil, false
	}
	watches := s.notices.dns
	active := map[string]bool{}
	for _, d := range domains {
		if !d.Active {
			continue
		}
		active[d.Domain] = true
		w := watches[d.Domain]
		if w == nil {
			w = &dnsWatch{}
			watches[d.Domain] = w
		}
		if w.checkedAt.IsZero() || now.Sub(w.checkedAt) >= noticeDNSEvery {
			recs, err := s.MailRecords(ctx, System, d.Domain)
			switch {
			case err == nil:
				w.checkedAt = now
				// A check whose lookups failed tells nothing unless it
				// found something wrong anyway.
				switch wrong, unknown := wrongRecords(recs); {
				case len(wrong) > 0:
					w.bad, w.wrong = w.bad+1, wrong
				case !unknown:
					w.bad, w.wrong = 0, nil
				}
			case ctx.Err() != nil:
				return nil, false
			default:
				slog.Warn("notifications: the DNS records of a domain could not be checked", "domain", d.Domain, "err", err)
			}
		}
		_, was := reported[noticeDNS+":"+d.Domain]
		if w.bad < noticeDNSBadChecks && !(was && (w.bad > 0 || w.checkedAt.IsZero())) {
			continue
		}
		text := "Some records at the domain's DNS provider are missing or have another value than this server needs"
		if len(w.wrong) > 0 {
			text += ":\n"
			for _, r := range w.wrong {
				text += "  - " + r + "\n"
			}
		} else {
			text += ".\n"
		}
		text += "Until they are right, mail to or from the domain may not arrive or may be taken for spam. " +
			"The domain's page lists the values to enter."
		list = append(list, notice{id: noticeDNS + ":" + d.Domain, domain: d.Domain,
			title: "DNS records of " + d.Domain + " need attention", text: text, page: "#/domains/" + d.Domain + "/dns"})
	}
	for d := range watches {
		if !active[d] {
			delete(watches, d)
		}
	}
	return list, true
}

// wrongRecords names the records a domain needs that are missing or
// different; unknown tells whether a lookup failed. Optional records do
// not count, nor those of the mail host itself (the status page shows
// them).
func wrongRecords(recs MailRecords) (wrong []string, unknown bool) {
	for _, r := range recs.Records {
		if r.Optional || strings.HasPrefix(r.Kind, "mail-host") {
			continue
		}
		switch r.Status {
		case RecordMissing:
			wrong = append(wrong, r.Type+" record "+r.FQDN+": missing")
		case RecordDifferent:
			wrong = append(wrong, r.Type+" record "+r.FQDN+": another value")
		case RecordUnknown:
			unknown = true
		}
	}
	return wrong, unknown
}

// mailNotices mails each admin the notices that concern them: all to the
// admins of the whole server, those of their domains to the admins of
// some domains; none to an admin who turned the mails off. done tells for
// each notice whether it counts as mailed: someone got it, or there was
// nobody to send it to. A notice whose every mail failed is tried again
// next round; nothing counts as mailed while there is no mail host name or
// no mail service.
func (s *Service) mailNotices(ctx context.Context, due []notice) (done map[string]bool, err error) {
	done = map[string]bool{}
	sender, ok := s.mail.(MailSender)
	host := s.MailHost()
	if !ok || host == "" {
		return done, nil
	}
	admins, err := s.store.Admins(ctx)
	if err != nil {
		return nil, err
	}
	var some []string
	for _, a := range admins {
		if a.DomainsOnly {
			some = append(some, a.ID)
		}
	}
	domainsOf, err := s.store.AdminDomains(ctx, some...)
	if err != nil {
		return nil, err
	}
	meant := map[string]int{} // notice id → admins it is for
	sent := map[string]bool{}
	var errs []error
	for _, a := range admins {
		if a.NoNotices {
			continue
		}
		var mine []notice
		for _, n := range due {
			if !a.DomainsOnly || n.domain != "" && slices.Contains(domainsOf[a.ID], n.domain) {
				mine = append(mine, n)
				meant[n.id]++
			}
		}
		if len(mine) == 0 {
			continue
		}
		m := noticeMail(host, a, mine)
		sctx, cancel := context.WithTimeout(ctx, mailTimeout)
		err := sender.Send(sctx, m)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("to %s: %w", a.Email, err))
			continue
		}
		titles := make([]string, len(mine))
		for i, n := range mine {
			titles[i] = n.title
			sent[n.id] = true
		}
		s.record(ctx, System, "notice.sent", a.Email, strings.Join(titles, "; "))
	}
	if err := errors.Join(errs...); err != nil {
		slog.Warn("a notice could not be mailed to every admin", "err", err)
	}
	for _, n := range due {
		done[n.id] = sent[n.id] || meant[n.id] == 0
	}
	return done, nil
}

// noticeMail is the mail of the notices to admin a.
func noticeMail(host string, a store.Admin, due []notice) config.OutgoingMail {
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
	var domains []string
	for _, n := range due {
		b.WriteString(n.title + "\n" + strings.Repeat("-", len([]rune(n.title))) + "\n")
		b.WriteString(n.text + "\n")
		if n.page != "" {
			b.WriteString("https://" + host + "/admin/" + n.page + "\n")
		}
		b.WriteString("\n")
		if n.domain != "" && !slices.Contains(domains, n.domain) {
			domains = append(domains, n.domain)
		}
	}
	what := host
	if a.DomainsOnly {
		what = strings.Join(domains, ", ") + " on " + host
	}
	b.WriteString("You get this mail because you manage " + what + ". " +
		"While a problem lasts, you are reminded once a week. " +
		"To get no more of these mails, turn them off here:\n" +
		"https://" + host + "/admin/" + noticesPage + "\n")
	return config.OutgoingMail{From: noticeSender + "@" + host, To: a.Email, FromName: "OwnMail", Subject: subject, Text: b.String()}
}

// noticesPage is where an admin turns the mails off (after /admin/).
const noticesPage = "#/admins/notices"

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
