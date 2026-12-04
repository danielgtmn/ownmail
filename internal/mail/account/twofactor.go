package account

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/ownlabs-dev/sesam/v2"
	"github.com/ownlabs-dev/sesam/v2/plugins/twofactor"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/qrcode"
)

// Two-factor sign-in to the mailbox area is sesam's twofactor plugin, as
// for admins (internal/control/twofactor.go): after the password, a code
// from an authenticator app or one of ten backup codes. It only guards the
// browser sign-in here, and with it the consent page of AI programs
// (oauth), which needs a session of this area. Mail programs (IMAP, SMTP,
// calendars and contacts) sign in with the password or app passwords as
// before.
//
// The app secrets are sealed with the mail service's own key
// (Options.TwoFactorKey, <mail data>/secret.key) under the plugin's own
// purpose ("twofactor:" + sesam user id); backup codes are stored as
// hashes. Both live in sesam's auth_twofactor_* tables of mail.db.
//
// An admin turns it off for a mailbox (lost phone and backup codes)
// through the configuration: config.Mailbox.TwoFactorOffAt. Two-factor
// sign-in turned on at or before that time is reset before the mailbox
// signs in next, and before anything here shows or changes it.

// TwoFactorIssuer is the name authenticator apps show next to the account.
const TwoFactorIssuer = "OwnMail"

// PendingCookieName holds a sign-in that waits for its code.
const PendingCookieName = "__Host-ownmail_mailbox_pending"

// Error codes the web page tells apart.
const (
	codeTwoFactorRequired = "two_factor_required"
	codeInvalidCode       = "invalid_code"
	codeSignInExpired     = "sign_in_expired"
)

const (
	msgCodeNeeded     = "Enter the code from your authenticator app or one of your backup codes."
	msgInvalidCode    = "That code didn't work. Codes from the app change every 30 seconds and each one works once; backup codes work once too."
	msgSignInExpired  = "This took too long. Sign in again with your password."
	msgTwoFactorUnset = "Two-factor sign-in can't be used on this server."
)

func (h *Handler) twoFactorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /account/api/session/two-factor", h.verifySignIn)
	mux.HandleFunc("GET /account/api/two-factor", h.authed(h.twoFactorStatus))
	mux.HandleFunc("POST /account/api/two-factor/setup", h.authed(h.startTwoFactor))
	mux.HandleFunc("POST /account/api/two-factor/enable", h.authed(h.enableTwoFactor))
	mux.HandleFunc("POST /account/api/two-factor/disable", h.authed(h.disableTwoFactor))
	mux.HandleFunc("POST /account/api/two-factor/backup-codes", h.authed(h.newBackupCodes))
}

func (h *Handler) setPendingCookie(w http.ResponseWriter, token string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: PendingCookieName, Value: token, Path: "/", MaxAge: max(int(ttl/time.Second), 1),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

func (h *Handler) clearPendingCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: PendingCookieName, Value: "", Path: "/", MaxAge: -1,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode,
	})
}

// twoFactorFailed answers an error of the twofactor plugin; it reports
// whether err was one.
func (h *Handler) twoFactorFailed(w http.ResponseWriter, err error) {
	var rl *sesam.RateLimitError
	switch {
	case errors.Is(err, twofactor.ErrInvalidCode):
		writeCoded(w, http.StatusUnauthorized, codeInvalidCode, msgInvalidCode)
	case errors.Is(err, twofactor.ErrSignInExpired):
		h.clearPendingCookie(w)
		writeCoded(w, http.StatusUnauthorized, codeSignInExpired, msgSignInExpired)
	case errors.As(err, &rl), errors.Is(err, sesam.ErrRateLimited):
		writeCoded(w, http.StatusTooManyRequests, "too_many_wrong_codes", "Too many wrong codes. Try again in 15 minutes.")
	case errors.Is(err, twofactor.ErrNotEnabled):
		writeCoded(w, http.StatusConflict, "two_factor_off", "Two-factor sign-in is not on.")
	case errors.Is(err, twofactor.ErrAlreadyEnabled):
		writeCoded(w, http.StatusConflict, "two_factor_on", "Two-factor sign-in is already on.")
	case errors.Is(err, twofactor.ErrNotSetUp):
		writeCoded(w, http.StatusConflict, "two_factor_setup_first", "Start setting up two-factor sign-in first.")
	case errors.Is(err, twofactor.ErrUnavailable):
		// The cause (usually another key than before) is logged by sesam.
		writeCoded(w, http.StatusServiceUnavailable, "two_factor_unavailable", "Two-factor sign-in can't be checked right now. Ask the people who manage this server.")
	default:
		h.fail(w, err)
	}
}

// applyTwoFactorOff resets the two-factor sign-in of the mailbox if an
// admin turned it off since it was turned on (config.Mailbox.TwoFactorOffAt).
func (h *Handler) applyTwoFactorOff(ctx context.Context, m *config.Mailbox, userID string) error {
	if h.tf == nil || m.TwoFactorOffAt <= 0 {
		return nil
	}
	st := h.opts.Backend.Store()
	on, err := st.TwoFactorOnAt(ctx, m.StorageID)
	if err != nil {
		return err
	}
	enabled, err := h.tf.Enabled(ctx, userID)
	if err != nil {
		return err
	}
	if !enabled || (!on.IsZero() && on.Unix() > m.TwoFactorOffAt) {
		return nil
	}
	if err := h.tf.Reset(ctx, userID); err != nil {
		return err
	}
	if !on.IsZero() {
		if err := st.SetTwoFactorOnAt(ctx, m.StorageID, time.Time{}); err != nil {
			return err
		}
	}
	h.log.Info("mail: two-factor sign-in turned off by an admin", "mailbox", m.Address)
	return nil
}

// verifySignIn finishes a sign-in that answered 202 two_factor_required
// with a code from the app or a backup code.
func (h *Handler) verifySignIn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return
	}
	if h.tf == nil {
		writeCoded(w, http.StatusNotFound, "not_found", "Not found.")
		return
	}
	if strings.TrimSpace(in.Code) == "" {
		writeCoded(w, http.StatusBadRequest, "code_needed", msgCodeNeeded)
		return
	}
	pending := ""
	if c, err := r.Cookie(PendingCookieName); err == nil {
		pending = c.Value
	}
	if pending == "" {
		h.twoFactorFailed(w, twofactor.ErrSignInExpired)
		return
	}
	ctx := r.Context()
	u, token, sess, err := h.tf.VerifySignIn(ctx, pending, in.Code, sesam.SessionMeta{IP: clientIP(r).String(), UserAgent: r.UserAgent()})
	if err != nil {
		h.twoFactorFailed(w, err)
		return
	}
	h.clearPendingCookie(w)
	// The mailbox may have changed (or gone) while the code was typed.
	m, ok, err := h.current(ctx, u.Username)
	if err == nil && !ok {
		err = h.auth.SignOut(ctx, token)
		if err == nil {
			writeCoded(w, http.StatusUnauthorized, "wrong_credentials", "Wrong address or password.")
			return
		}
	}
	if err == nil {
		err = h.keepSessions(ctx, u.ID, sess.ID)
	}
	if err != nil {
		h.fail(w, err)
		return
	}
	h.setCookie(w, token, int(MaxAge/time.Second))
	h.writeMe(w, r, http.StatusOK, &session{id: sess.ID, userID: u.ID, mailbox: *m})
}

type twoFactorStatusView struct {
	// Available is false where the mail service has no key to seal the
	// app's secret with.
	Available       bool  `json:"available"`
	Enabled         bool  `json:"enabled"`
	BackupCodesLeft int64 `json:"backup_codes_left"`
}

// twoFactorReady answers when two-factor sign-in cannot be used or an
// admin's reset fails; it reports whether the request may go on.
func (h *Handler) twoFactorReady(w http.ResponseWriter, r *http.Request, s *session) bool {
	if h.tf == nil {
		writeCoded(w, http.StatusConflict, "two_factor_unset", msgTwoFactorUnset)
		return false
	}
	if err := h.applyTwoFactorOff(r.Context(), &s.mailbox, s.userID); err != nil {
		h.fail(w, err)
		return false
	}
	return true
}

func (h *Handler) twoFactorStatus(w http.ResponseWriter, r *http.Request, s *session) {
	if h.tf == nil {
		writeJSON(w, http.StatusOK, twoFactorStatusView{})
		return
	}
	if !h.twoFactorReady(w, r, s) {
		return
	}
	st, err := h.tf.Status(r.Context(), s.userID)
	if err != nil {
		h.twoFactorFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, twoFactorStatusView{Available: true, Enabled: st.Enabled, BackupCodesLeft: st.BackupCodesLeft})
}

type twoFactorSetupView struct {
	Secret string   `json:"secret"`
	URI    string   `json:"uri"`
	QR     []string `json:"qr"`
}

// startTwoFactor makes a new secret for the authenticator app. It is on
// only after enableTwoFactor with a code.
func (h *Handler) startTwoFactor(w http.ResponseWriter, r *http.Request, s *session) {
	if !h.twoFactorReady(w, r, s) {
		return
	}
	u, err := h.auth.User(r.Context(), s.userID)
	if err != nil {
		h.fail(w, err)
		return
	}
	// The app shows the address next to the issuer, not the storage id
	// sesam knows the mailbox by.
	u.Username, u.Email = "", s.mailbox.Address
	info, err := h.tf.Setup(r.Context(), u)
	if err != nil {
		h.twoFactorFailed(w, err)
		return
	}
	rows, err := qrcode.Rows(info.URI)
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, twoFactorSetupView{Secret: info.Secret, URI: info.URI, QR: rows})
}

// readCode reads {"code"}; false when the answer is written.
func readCode(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Code string `json:"code"`
	}
	if !decode(w, r, &in) {
		return "", false
	}
	if strings.TrimSpace(in.Code) == "" {
		writeCoded(w, http.StatusBadRequest, "code_needed", msgCodeNeeded)
		return "", false
	}
	return in.Code, true
}

type backupCodesView struct {
	Codes []string `json:"backup_codes"`
}

func (h *Handler) twoFactorEvent(s *session, kind string) {
	h.opts.Backend.RecordEvent(config.Event{At: h.opts.Now(), Kind: kind, StorageID: s.mailbox.StorageID, Address: s.mailbox.Address})
}

// enableTwoFactor turns it on with a code from the app and returns the
// backup codes, shown only here.
func (h *Handler) enableTwoFactor(w http.ResponseWriter, r *http.Request, s *session) {
	code, ok := readCode(w, r)
	if !ok || !h.twoFactorReady(w, r, s) {
		return
	}
	ctx := r.Context()
	st := h.opts.Backend.Store()
	// Recorded first: an admin's reset compares with this time, and codes
	// shown to the person must never belong to a sign-in nothing knows
	// was turned on.
	if err := st.SetTwoFactorOnAt(ctx, s.mailbox.StorageID, h.opts.Now()); err != nil {
		h.fail(w, err)
		return
	}
	codes, err := h.tf.Enable(ctx, s.userID, code)
	if err != nil {
		if !errors.Is(err, twofactor.ErrAlreadyEnabled) {
			if cerr := st.SetTwoFactorOnAt(ctx, s.mailbox.StorageID, time.Time{}); cerr != nil {
				h.log.Error("mail: two-factor sign-in record", "err", cerr)
			}
		}
		h.twoFactorFailed(w, err)
		return
	}
	h.twoFactorEvent(s, config.EventTwoFactorOn)
	writeJSON(w, http.StatusOK, backupCodesView{Codes: codes})
}

// disableTwoFactor turns it off. It needs a code from the app or a backup
// code, so a session left open is not enough.
func (h *Handler) disableTwoFactor(w http.ResponseWriter, r *http.Request, s *session) {
	code, ok := readCode(w, r)
	if !ok || !h.twoFactorReady(w, r, s) {
		return
	}
	if err := h.tf.Disable(r.Context(), s.userID, code); err != nil {
		h.twoFactorFailed(w, err)
		return
	}
	if err := h.opts.Backend.Store().SetTwoFactorOnAt(r.Context(), s.mailbox.StorageID, time.Time{}); err != nil {
		h.fail(w, err)
		return
	}
	h.twoFactorEvent(s, config.EventTwoFactorOff)
	w.WriteHeader(http.StatusNoContent)
}

// newBackupCodes replaces the backup codes after checking a code.
func (h *Handler) newBackupCodes(w http.ResponseWriter, r *http.Request, s *session) {
	code, ok := readCode(w, r)
	if !ok || !h.twoFactorReady(w, r, s) {
		return
	}
	codes, err := h.tf.RegenerateBackupCodes(r.Context(), s.userID, code)
	if err != nil {
		h.twoFactorFailed(w, err)
		return
	}
	h.twoFactorEvent(s, config.EventBackupCodes)
	writeJSON(w, http.StatusOK, backupCodesView{Codes: codes})
}
