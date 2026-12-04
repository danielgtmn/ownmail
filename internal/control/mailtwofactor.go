package control

import (
	"context"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Two-factor sign-in of mailboxes lives in the mail service: the person
// turns it on in the mailbox area, and its secret and backup codes are in
// mail.db (internal/mail/account/twofactor.go). The mail service reports
// whether it is on (MailboxUsage.TwoFactor). An admin can only turn it
// off, for someone who lost their phone and their backup codes: the time
// goes into the configuration (config.Mailbox.TwoFactorOffAt), and
// two-factor sign-in turned on at or before it is off from the next push.
// Mail programs never needed a code, so nothing changes for them.

// TurnOffMailboxTwoFactor turns off the two-factor sign-in of a mailbox to
// the mailbox area and returns the mailbox. It needs a password session,
// like everything about an admin's own two-factor sign-in: it takes away a
// protection of the mailbox.
func (s *Service) TurnOffMailboxTwoFactor(ctx context.Context, a Actor, id string) (Mailbox, error) {
	m, err := s.visibleMailbox(ctx, a, id)
	if err != nil {
		return Mailbox{}, err
	}
	if err := needMailWrite(a); err != nil {
		return Mailbox{}, err
	}
	if err := needSession(a, "turning off a mailbox's two-factor sign-in"); err != nil {
		return Mailbox{}, err
	}
	if m.Kind != "" && m.Kind != config.KindPersonal {
		return Mailbox{}, coded(Conflict, "personal_only_two_factor", "only a person's mailbox signs in to the mailbox area")
	}
	at := s.now()
	if err := s.store.SetMailboxTwoFactorOff(ctx, m.ID, at); err != nil {
		return Mailbox{}, storeError(err)
	}
	s.record(ctx, a, "mail.mailbox.two-factor-reset", m.LocalPart+"@"+m.Domain, "")
	m.AdminTwoFactorOffAt = at
	// Pushed before the mailbox is read back, so the mail service reports
	// it off already.
	pushErr := s.mailChanged(ctx, m.Domain)
	v, err := s.mailboxWithSharing(ctx, m, s.mailUsage(ctx))
	if err != nil {
		return Mailbox{}, err
	}
	return v, pushErr
}
