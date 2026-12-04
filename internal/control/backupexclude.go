package control

import (
	"context"
	"strconv"

	"github.com/ownlabs-dev/ownmail/internal/backup"
)

// Mailboxes left out of every backup (#9). Whoever
// may manage a mailbox may leave it out: its messages, calendars and
// contacts (by its storage id) are not in backups made from then on.
// Backups made before stay as they are.

// SetMailboxBackupExcluded sets whether a mailbox's mail, calendars and
// contacts are left out of every backup, and returns the mailbox.
func (s *Service) SetMailboxBackupExcluded(ctx context.Context, a Actor, id string, excluded bool) (Mailbox, error) {
	m, err := s.visibleMailbox(ctx, a, id)
	if err != nil {
		return Mailbox{}, err
	}
	if err := needMailWrite(a); err != nil {
		return Mailbox{}, err
	}
	// Leaving a mailbox out loses its mail in every later backup, and so,
	// once older ones are pruned, everywhere: never with an access token.
	// Taking it in again is harmless.
	if excluded {
		if err := needPerson(a, "leaving a mailbox out of backups"); err != nil {
			return Mailbox{}, err
		}
	}
	if m.BackupExcluded != excluded {
		b := s.backups
		b.mu.Lock()
		if excluded {
			list, err := s.store.BackupExcludedMailboxes(ctx)
			if err != nil {
				b.mu.Unlock()
				return Mailbox{}, storeError(err)
			}
			if len(list) >= maxExcludedMailboxes {
				b.mu.Unlock()
				return Mailbox{}, coded(Conflict, "backup_exclude_limit", "{count} mailboxes are left out of backups already, the most there can be; take one in again first", "count", strconv.Itoa(len(list)))
			}
		}
		if err := s.store.SetMailboxBackupExcluded(ctx, m.ID, excluded); err != nil {
			b.mu.Unlock()
			return Mailbox{}, storeError(err)
		}
		b.mu.Unlock()
		s.record(ctx, a, "mailbox.backup_excluded", m.LocalPart+"@"+m.Domain, exclusionDetail(excluded))
		m.BackupExcluded = excluded
	}
	return s.mailboxWithSharing(ctx, m, s.mailUsage(ctx))
}

// maxExcludedMailboxes is how many mailboxes can be left out (a variable
// for tests).
var maxExcludedMailboxes = backup.MaxExcludedMailboxes

// backsUpMail tells whether a target backs up mail (restore-only targets
// do not count). False when the targets can't be read.
func (s *Service) backsUpMail(ctx context.Context) bool {
	if s.secrets == nil || s.backups.dataDir == "" {
		return false
	}
	list, err := s.store.BackupTargets(ctx)
	if err != nil {
		return false
	}
	for _, t := range list {
		if !t.RestoreOnly && backup.HasPart(targetParts(t), backup.PartMail) {
			return true
		}
	}
	return false
}

// offerMailboxExclusion sets BackupExclusionOffered on the views: the
// switch that leaves a mailbox out of backups is offered when a target
// backs up mail, or the mailbox is left out already (so it can be taken
// in again). One look at the targets for all of them.
func (s *Service) offerMailboxExclusion(ctx context.Context, views []Mailbox) {
	if len(views) == 0 {
		return
	}
	mail := s.backsUpMail(ctx)
	for i := range views {
		views[i].BackupExclusionOffered = mail || views[i].BackupExcluded
	}
}

func exclusionDetail(excluded bool) string {
	if excluded {
		return "on: left out of backups from now on"
	}
	return "off: backed up again from now on"
}
