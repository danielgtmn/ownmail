package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// The mail a mailbox gets when it is nearly full (#82). Its words are kept
// here in one place, in English, so they can be translated later.
const (
	nearlyFullFromName = "OwnMail"
	nearlyFullSubject  = "Your mailbox is nearly full"
	// One line per paragraph: mail programs wrap them to their width.
	nearlyFullText = `Your mailbox %[1]s uses %[2]s of its %[3]s (%[4]d %%).

When it is full, new mail to %[1]s is refused and goes back to the people who sent it.

To make room, delete mail you no longer need (messages with large attachments first) and empty the trash. If you need more space, ask your administrator.

You can see how much space your mailbox uses at https://%[5]s/

You get this message once. You get it again only after your mailbox had room again and then got nearly full once more.
`
)

// nearlyFullMessage is the mail telling a mailbox it is nearly full.
func nearlyFullMessage(hostname, address string, used, quota int64, now time.Time) ([]byte, error) {
	pct := min(int64(float64(used)/float64(quota)*100), 100)
	text := fmt.Sprintf(nearlyFullText, address, formatSize(used), formatSize(quota), pct, hostname)
	return buildMessage(hostname, "no-reply@"+hostname, address, &config.OutgoingMail{
		FromName: nearlyFullFromName, Subject: nearlyFullSubject, Text: text,
	}, now)
}

// formatSize is a size for people: "512 MB", "1.5 GB".
func formatSize(n int64) string {
	const kb, mb, gb = 1 << 10, 1 << 20, 1 << 30
	switch {
	case n >= gb:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/gb), ".0") + " GB"
	case n >= mb:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/mb), ".0") + " MB"
	default:
		return fmt.Sprintf("%d KB", (n+kb-1)/kb)
	}
}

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
			msg, err := nearlyFullMessage(hostname, m.Address, used, m.QuotaBytes, time.Now())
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
