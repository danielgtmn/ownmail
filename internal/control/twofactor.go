package control

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danielgtmn/panzerschrank"
	"github.com/danielgtmn/sesam/v2/plugins/twofactor"
	"rsc.io/qr"

	"github.com/danielgtmn/ownmail/internal/store"
)

// Two-factor sign-in of admins is sesam's twofactor plugin, as in
// ownpanel: after the password, a code from an authenticator app or one of
// ten backup codes. The app secrets are sealed with secret.key
// (Config.Secrets, which seals the other secrets too), under the plugin's
// own purpose ("twofactor:" + sesam user id); backup codes are stored as
// hashes. Both live in sesam's auth_twofactor_* tables in ownmail.db.
//
// Signing in with a password then stops before a session exists: SignIn
// returns a *TwoFactorRequired whose Pending token the front door keeps in
// a short-lived cookie, and SignInTwoFactor finishes the sign-in with a
// code. Access tokens never go through sesam's sign-in, so they keep
// working without a code. Setting it up, turning it off and new backup
// codes need a password session (needSession).
//
// Recovery: ownmail admin reset-password turns two-factor sign-in off along
// with setting a new password (ResetAdminPassword).

// twoFactorIssuer is the name authenticator apps show next to the account.
const twoFactorIssuer = "OwnMail"

// Error codes of two-factor sign-in (Error.Code).
const (
	CodeTwoFactorRequired = "two_factor_required"
	CodeInvalidCode       = "invalid_code"
	CodeSignInExpired     = "sign_in_expired"
)

// TwoFactorRequired is returned by SignIn when the admin has two-factor
// sign-in on: the password was right, the code is still missing. Pending
// identifies the waiting sign-in for SignInTwoFactor; it works for TTL.
type TwoFactorRequired struct {
	Pending string
	TTL     time.Duration
}

func (e *TwoFactorRequired) Error() string {
	return "enter the code from your authenticator app or one of your backup codes"
}

// TwoFactorStatus tells whether two-factor sign-in is on for the actor.
type TwoFactorStatus struct {
	Enabled bool `json:"enabled"`
	// BackupCodesLeft is how many backup codes are still unused.
	BackupCodesLeft int64 `json:"backup_codes_left"`
}

// TwoFactorSetup is what the admin adds to an authenticator app. QR is the
// otpauth URI as a QR code: one string per row, "1" for a dark module.
type TwoFactorSetup struct {
	Secret string   `json:"secret"`
	URI    string   `json:"uri"`
	QR     []string `json:"qr"`
}

// BackupCodes are new backup codes, shown once.
type BackupCodes struct {
	Codes []string `json:"backup_codes"`
}

// newTwoFactor returns the plugin. Without Secrets (the command line,
// which only resets) it gets a throwaway key: Reset needs none, and
// setting up is refused (twoFactorSetupOff), as a secret sealed with it
// could never be read again.
func (s *Service) newTwoFactor() (*twofactor.Plugin, error) {
	box := s.secrets
	if box == nil {
		var err error
		if box, err = panzerschrank.New(panzerschrank.GenerateKey()); err != nil {
			return nil, err
		}
		s.twoFactorSetupOff = true
	}
	return twofactor.New(twofactor.Options{Box: box, Issuer: twoFactorIssuer}), nil
}

// twoFactorError turns an error of the twofactor plugin into one of
// OwnMail, with OwnMail's wording.
func twoFactorError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, twofactor.ErrInvalidCode):
		return &Error{Kind: Unauthenticated, Msg: "the code is wrong or was already used", Code: CodeInvalidCode}
	case errors.Is(err, twofactor.ErrSignInExpired):
		return &Error{Kind: Unauthenticated, Msg: "this sign-in took too long; please sign in again", Code: CodeSignInExpired}
	case errors.Is(err, twofactor.ErrNotEnabled):
		return errorf(Conflict, "two-factor sign-in is not turned on")
	case errors.Is(err, twofactor.ErrAlreadyEnabled):
		return errorf(Conflict, "two-factor sign-in is already turned on")
	case errors.Is(err, twofactor.ErrNotSetUp):
		return errorf(Conflict, "start setting up two-factor sign-in first")
	case errors.Is(err, twofactor.ErrUnavailable):
		// The cause (usually another secret.key than before) is logged by
		// sesam.
		return errorf(Unavailable, "two-factor sign-in cannot be checked right now; the reason is in the server's log")
	}
	return authError(err)
}

// SignInTwoFactor finishes a sign-in that stopped with *TwoFactorRequired:
// pending is its token, code a code from the app or a backup code. It
// returns the admin and the secret for the session cookie. Wrong codes are
// limited per admin (sesam's twofactor plugin).
func (s *Service) SignInTwoFactor(ctx context.Context, pending, code string, c Credentials) (Admin, string, error) {
	if err := needCode(code); err != nil {
		return Admin{}, "", err
	}
	if pending == "" {
		return Admin{}, "", twoFactorError(twofactor.ErrSignInExpired)
	}
	au, secret, _, err := s.tf.VerifySignIn(ctx, pending, code, c.meta())
	if err != nil {
		return Admin{}, "", twoFactorError(err)
	}
	return s.finishSignIn(ctx, au.ID, secret, "with two-factor sign-in")
}

// finishSignIn looks up the admin of a new session and records the
// sign-in.
func (s *Service) finishSignIn(ctx context.Context, authUserID, secret, detail string) (Admin, string, error) {
	a, err := s.store.AdminByAuthUserID(ctx, authUserID)
	if err != nil {
		// A sign-in user without an admin (left over by a failed delete):
		// it signs in nowhere.
		s.endSession(ctx, secret)
		if errors.Is(err, store.ErrNotFound) {
			return Admin{}, "", errWrongCredentials
		}
		return Admin{}, "", storeError(err)
	}
	s.record(ctx, Actor{Name: a.Email}, "session.create", a.Email, detail)
	v, err := s.adminViews(ctx, a)
	if err != nil {
		s.endSession(ctx, secret)
		return Admin{}, "", err
	}
	return v[0], secret, nil
}

// actorAuthUser returns the admin of a session actor and their sesam user
// id.
func (s *Service) actorAuthUser(ctx context.Context, a Actor) (store.Admin, string, error) {
	ad, err := s.store.Admin(ctx, a.UserID)
	if err != nil {
		return store.Admin{}, "", storeError(err)
	}
	id, err := authUserOf(ad)
	return ad, id, err
}

// TwoFactorStatus tells whether the actor has two-factor sign-in on and
// how many backup codes are left.
func (s *Service) TwoFactorStatus(ctx context.Context, a Actor) (TwoFactorStatus, error) {
	if err := needSession(a, "two-factor sign-in"); err != nil {
		return TwoFactorStatus{}, err
	}
	_, id, err := s.actorAuthUser(ctx, a)
	if err != nil {
		return TwoFactorStatus{}, err
	}
	st, err := s.tf.Status(ctx, id)
	if err != nil {
		return TwoFactorStatus{}, twoFactorError(err)
	}
	return TwoFactorStatus{Enabled: st.Enabled, BackupCodesLeft: st.BackupCodesLeft}, nil
}

// StartTwoFactor creates a new secret for the actor's authenticator app.
// Two-factor sign-in is on only after EnableTwoFactor with a code. Calling
// it again replaces a secret that was not confirmed.
func (s *Service) StartTwoFactor(ctx context.Context, a Actor) (TwoFactorSetup, error) {
	if err := needSession(a, "setting up two-factor sign-in"); err != nil {
		return TwoFactorSetup{}, err
	}
	if s.twoFactorSetupOff {
		return TwoFactorSetup{}, errorf(Unavailable, "two-factor sign-in cannot be set up here")
	}
	_, id, err := s.actorAuthUser(ctx, a)
	if err != nil {
		return TwoFactorSetup{}, err
	}
	au, err := s.auth.User(ctx, id)
	if err != nil {
		return TwoFactorSetup{}, newError(Internal, err)
	}
	info, err := s.tf.Setup(ctx, au)
	if err != nil {
		return TwoFactorSetup{}, twoFactorError(err)
	}
	rows, err := qrRows(info.URI)
	if err != nil {
		return TwoFactorSetup{}, newError(Internal, err)
	}
	return TwoFactorSetup{Secret: info.Secret, URI: info.URI, QR: rows}, nil
}

// EnableTwoFactor turns two-factor sign-in on with a code from the app and
// returns the backup codes. They are shown only here.
func (s *Service) EnableTwoFactor(ctx context.Context, a Actor, code string) (BackupCodes, error) {
	if err := needSession(a, "turning on two-factor sign-in"); err != nil {
		return BackupCodes{}, err
	}
	if err := needCode(code); err != nil {
		return BackupCodes{}, err
	}
	ad, id, err := s.actorAuthUser(ctx, a)
	if err != nil {
		return BackupCodes{}, err
	}
	codes, err := s.tf.Enable(ctx, id, code)
	if err != nil {
		return BackupCodes{}, twoFactorError(err)
	}
	s.record(ctx, a, "admin.two-factor-on", ad.Email, "")
	return BackupCodes{Codes: codes}, nil
}

// DisableTwoFactor turns two-factor sign-in off. It needs a code from the
// app or a backup code, so a session left open is not enough.
func (s *Service) DisableTwoFactor(ctx context.Context, a Actor, code string) error {
	if err := needSession(a, "turning off two-factor sign-in"); err != nil {
		return err
	}
	if err := needCode(code); err != nil {
		return err
	}
	ad, id, err := s.actorAuthUser(ctx, a)
	if err != nil {
		return err
	}
	if err := s.tf.Disable(ctx, id, code); err != nil {
		return twoFactorError(err)
	}
	s.record(ctx, a, "admin.two-factor-off", ad.Email, "")
	return nil
}

// NewBackupCodes replaces the actor's backup codes after checking a code.
func (s *Service) NewBackupCodes(ctx context.Context, a Actor, code string) (BackupCodes, error) {
	if err := needSession(a, "making new backup codes"); err != nil {
		return BackupCodes{}, err
	}
	if err := needCode(code); err != nil {
		return BackupCodes{}, err
	}
	ad, id, err := s.actorAuthUser(ctx, a)
	if err != nil {
		return BackupCodes{}, err
	}
	codes, err := s.tf.RegenerateBackupCodes(ctx, id, code)
	if err != nil {
		return BackupCodes{}, twoFactorError(err)
	}
	s.record(ctx, a, "admin.backup-codes", ad.Email, "")
	return BackupCodes{Codes: codes}, nil
}

// twoFactorOn tells whether a sign-in user has two-factor sign-in on.
func (s *Service) twoFactorOn(ctx context.Context, authUserID string) (bool, error) {
	if authUserID == "" {
		return false, nil
	}
	on, err := s.tf.Enabled(ctx, authUserID)
	if err != nil {
		return false, newError(Internal, err)
	}
	return on, nil
}

func needCode(code string) error {
	if strings.TrimSpace(code) == "" {
		return errorf(Invalid, "enter a code from your authenticator app or one of your backup codes")
	}
	return nil
}

// qrRows draws text as a QR code, one string per row.
func qrRows(text string) ([]string, error) {
	c, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, fmt.Errorf("QR code: %w", err)
	}
	rows := make([]string, c.Size)
	var b strings.Builder
	for y := range c.Size {
		b.Reset()
		for x := range c.Size {
			if c.Black(x, y) {
				b.WriteByte('1')
			} else {
				b.WriteByte('0')
			}
		}
		rows[y] = b.String()
	}
	return rows, nil
}
