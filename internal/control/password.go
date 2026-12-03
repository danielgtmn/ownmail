package control

import (
	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/passwd"
)

// Password length of admins and mailboxes, in characters (internal/passwd).
const (
	minPasswordLen = passwd.MinLength
	maxPasswordLen = passwd.MaxLength
)

// validatePassword applies the rules for new passwords, shared with the
// mail service's self-service area, including the one against the form of
// app passwords.
func validatePassword(pw string) error {
	if err := config.CheckNewPassword(pw); err != nil {
		return errorf(Invalid, "%s", err.Error())
	}
	return nil
}

// Admin and mailbox passwords are hashed here.
// mailboxHashSlots bounds concurrent hashing: each one takes 64 MiB.
var mailboxHashSlots = passwd.NewSlots(4)

func hashPassword(pw string) (string, error) { return mailboxHashSlots.Hash(pw) }
