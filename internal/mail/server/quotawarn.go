package server

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/lang"
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// The mail a mailbox gets when it is nearly full (#82), in the language
// its person chose in the mailbox area (storage.Store.Language). One line
// per paragraph: mail programs wrap them to their width.
const nearlyFullFromName = "OwnMail"

var nearlyFullTexts = lang.Catalog{
	"subject": {
		lang.English: "Your mailbox is nearly full",
		lang.German:  "Dein Postfach ist fast voll",
	},
	"text": {
		lang.English: `Your mailbox {address} uses {used} of its {quota} ({percent} %).

When it is full, new mail to {address} is refused and goes back to the people who sent it.

To make room, delete mail you no longer need (messages with large attachments first) and empty the trash. If you need more space, ask your administrator.

You can see how much space your mailbox uses at https://{host}/

You get this message once. You get it again only after your mailbox had room again and then got nearly full once more.
`,
		lang.German: `Dein Postfach {address} belegt {used} von {quota} ({percent} %).

Wenn es voll ist, werden neue Mails an {address} abgelehnt und gehen an die Absender zurück.

Um Platz zu schaffen, lösche Mails, die du nicht mehr brauchst (zuerst Nachrichten mit großen Anhängen), und leere den Papierkorb. Wenn du mehr Platz brauchst, frag die Person, die den Server verwaltet.

Wie viel Platz dein Postfach belegt, siehst du unter https://{host}/

Du bekommst diese Nachricht einmal. Du bekommst sie erst wieder, nachdem dein Postfach wieder Platz hatte und dann erneut fast voll wurde.
`,
	},
}

// nearlyFullMessage is the mail telling a mailbox it is nearly full, in
// language t.
func nearlyFullMessage(t lang.Tag, hostname, address string, used, quota int64, now time.Time) ([]byte, error) {
	pct := min(int64(float64(used)/float64(quota)*100), 100)
	text := nearlyFullTexts.Text(t, "text", "address", address, "used", t.Size(used), "quota", t.Size(quota),
		"percent", strconv.FormatInt(pct, 10), "host", hostname)
	return buildMessage(hostname, "no-reply@"+hostname, address, &config.OutgoingMail{
		FromName: nearlyFullFromName, Subject: nearlyFullTexts.Text(t, "subject"), Text: text,
	}, now)
}

// formatSize is a size for people: "512 MB", "1.5 GB".
func formatSize(n int64) string { return lang.English.Size(n) }

// quotaCheckEvery is how often mailboxes are checked; a changed
// configuration (a lower quota) is checked at once.
const quotaCheckEvery = time.Minute

// checkQuotasSoon asks Run to check the mailboxes' quotas.
func (s *Server) checkQuotasSoon() {
	select {
	case s.quotaCheck <- struct{}{}:
	default:
	}
}

// checkQuotas tells every mailbox that got nearly full by mail, once: a
// row in quota_warnings remembers it across restarts, and is deleted when
// the mailbox has room again (config.RoomAgain) or its quota is gone
// (and with the mailbox's data, storage.DeleteMailbox).
// Mailboxes without a quota are never told. The mail goes straight into
// the inbox, past the mailbox's filters (it is about this mailbox, not
// something to forward or file away). When even it does not fit, the
// mailbox is told the next time it has room for it.
func (s *Server) checkQuotas(ctx context.Context) error {
	dir := s.Directory()
	hostname := dir.Hostname()
	warned, err := s.store.QuotaWarnings(ctx)
	if err != nil {
		return err
	}
	usages, err := s.store.Usages(ctx)
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range dir.Config().Mailboxes {
		used := usages[m.StorageID].Bytes
		_, was := warned[m.StorageID]
		switch {
		case was && config.RoomAgain(used, m.QuotaBytes):
			if err := s.store.ClearQuotaWarned(ctx, m.StorageID); err != nil {
				errs = append(errs, err)
			}
		case !was && config.NearlyFull(used, m.QuotaBytes) && hostname != "":
			language, err := s.store.Language(ctx, m.StorageID)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			msg, err := nearlyFullMessage(lang.Of(language), hostname, m.Address, used, m.QuotaBytes, time.Now())
			if err != nil {
				errs = append(errs, err)
				continue
			}
			_, err = s.store.Append(ctx, m.StorageID, storage.Inbox, strings.NewReader(string(msg)), storage.AppendOptions{})
			if errors.Is(err, storage.ErrOverQuota) {
				continue // full to the last byte: try again when it has room
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", m.Address, err))
				continue
			}
			if err := s.store.SetQuotaWarned(ctx, m.StorageID); err != nil {
				errs = append(errs, err)
				continue
			}
			s.log.Info("mail: mailbox told it is nearly full", "mailbox", m.Address, "used_bytes", used, "quota_bytes", m.QuotaBytes)
		}
	}
	return errors.Join(errs...)
}
