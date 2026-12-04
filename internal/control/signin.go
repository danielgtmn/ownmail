package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/ownlabs-dev/ablage"
	"github.com/ownlabs-dev/sesam/v2"
	"github.com/ownlabs-dev/sesam/v2/plugins/password"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Signing in is done by sesam (github.com/ownlabs-dev/sesam): its users,
// password hashes, sessions and attempt counters live in the auth_* tables
// of ownmail.db, in the same ablage store as OwnMail's own data. An admin
// (admins: id, e-mail address) points at their sesam user with
// auth_user_id; everything else (access tokens, the activity log) keeps
// using the admin's id. OwnMail calls sesam's Go API from its own handlers
// and keeps its own cookie, CSRF header and same-origin check
// (internal/api): sesam's HTTP handler is not mounted.
//
// Two-factor sign-in is sesam's twofactor plugin (twofactor.go): signIn
// turns its *StepRequiredError into a *TwoFactorRequired. OAuth for the
// admin MCP (sesam's oauthserver plugin) is added to cfg.Plugins here when
// it comes.

// noClientLimit puts sesam's own per-client limit out of reach: it would
// refuse a correct password too, which OwnMail's per-client limit must
// never do (see loginMaxPerClient); OwnMail counts per client itself.
const noClientLimit = 1 << 30

// errWrongCredentials is the answer to a wrong address or password.
var errWrongCredentials = coded(Unauthenticated, "wrong_credentials", "the e-mail address or the password is wrong")

func (c Credentials) meta() sesam.SessionMeta {
	return sesam.SessionMeta{IP: c.ClientIP, UserAgent: c.UserAgent}
}

// initSignIn sets up sesam on the store, moves admins from before sesam
// over and makes the setup code while there is no admin.
func (s *Service) initSignIn(ctx context.Context) error {
	s.signin.checks = make(chan struct{}, maxPasswordChecks)
	s.pw = password.New(password.Options{
		Identifier:           password.Email,
		DisableSignUp:        true,
		MinLength:            minPasswordLen,
		MaxLength:            maxPasswordLen,
		MaxAttemptsPerName:   loginMaxPerAddress,
		MaxAttemptsPerClient: noClientLimit,
		AttemptWindow:        loginWindow,
	})
	var err error
	if s.tf, err = s.newTwoFactor(); err != nil {
		return err
	}
	s.auth, err = sesam.New(sesam.Config{
		Store: s.store.Ablage(),
		// BaseURL, the cookie and the request header only matter for
		// sesam's own HTTP handler, which OwnMail does not use: cookies
		// and request checks are internal/api's.
		BaseURL: "http://localhost",
		Session: sesam.SessionConfig{IdleTimeout: SessionIdleTimeout, MaxLifetime: SessionLifetime},
		Now:     func() time.Time { return s.now() },
		Plugins: []sesam.Plugin{s.pw, s.tf},
	})
	if err != nil {
		return err
	}
	// The store migrated sesam's tables with its own already; this adds
	// what the plugins declared, if anything.
	if err := s.auth.Migrate(ctx); err != nil {
		return fmt.Errorf("sign-in tables: %w", err)
	}
	if err := s.moveAdminsToAuth(ctx); err != nil {
		return err
	}
	n, err := s.store.CountAdmins(ctx)
	if err != nil {
		return err
	}
	if n == 0 {
		s.signin.setupCode = newSetupCode()
	}
	return nil
}

// signIn checks the credentials with sesam's password plugin, within
// OwnMail's attempt limits (see loginMaxPerName), and starts a session.
func (s *Service) signIn(ctx context.Context, c Credentials) (sesam.User, string, error) {
	email := store.NormalizeEmail(c.Email)
	client := clientKey(c.ClientIP)
	pairKey, clientLimitKey := "ownmail:sign-in:pair:"+email+"|"+client, "ownmail:sign-in:client:"+client
	if err := s.auth.Limit(ctx, pairKey, loginMaxPerName, loginWindow); err != nil {
		return sesam.User{}, "", authError(err)
	}
	clientLimited := false
	if err := s.auth.Limit(ctx, clientLimitKey, loginMaxPerClient, loginWindow); errors.Is(err, sesam.ErrRateLimited) {
		clientLimited = true
	} else if err != nil {
		return sesam.User{}, "", newError(Internal, err)
	}
	if c.Password == "" {
		// Counted like a wrong password, without hashing anything.
		if clientLimited {
			return sesam.User{}, "", errThrottled
		}
		return sesam.User{}, "", errWrongCredentials
	}
	au, secret, _, err := s.pw.SignIn(ctx, password.Credentials{Identifier: email, Password: c.Password}, c.meta())
	if errors.Is(err, sesam.ErrInvalidCredentials) {
		if clientLimited {
			return sesam.User{}, "", errThrottled
		}
		return sesam.User{}, "", errWrongCredentials
	}
	// The password was right also when a code is still needed.
	var step *sesam.StepRequiredError
	if errors.As(err, &step) {
		err = &TwoFactorRequired{Pending: step.Token, TTL: step.TTL}
	} else if err != nil {
		return sesam.User{}, "", authError(err)
	}
	// Only this client's count for the address starts over (sesam starts
	// the one of the address over); a correct password is no failure of
	// the client.
	if err := s.auth.ResetLimit(ctx, pairKey); err != nil {
		slog.Warn("could not reset sign-in attempts", "err", err)
	}
	if err := s.auth.UndoLimit(ctx, clientLimitKey); err != nil {
		slog.Warn("could not reset sign-in attempts", "err", err)
	}
	return au, secret, err
}

// moveAdminsToAuth gives every admin from before sesam a sesam user: the
// e-mail address is taken over, the password hash is imported unchanged
// (both use the same argon2id format) and running sessions are copied
// (sesam stores the same hash of the same cookie value), so nobody has to
// sign in again and access tokens, which belong to the admin, keep
// working. Each step can be repeated, and the admin is only linked (and the
// old hash and sessions removed) at the end, so an interrupted run loses
// nothing and the next start finishes it. Afterwards sesam users that no
// admin points at (left over by an interrupted run or a failed create or
// delete) are removed.
//
// Nothing here runs inside a transaction: the store has one connection
// (see store.Open).
func (s *Service) moveAdminsToAuth(ctx context.Context) error {
	admins, err := s.store.UnmovedAdmins(ctx)
	if err != nil {
		return err
	}
	for _, a := range admins {
		if err := s.moveAdminToAuth(ctx, a); err != nil {
			// The admin stays as they are and are tried again at the next
			// start; until then they cannot sign in.
			slog.Error("could not move an admin to the new sign-in", "admin", a.Email, "err", err)
			continue
		}
		slog.Info("moved an admin to the new sign-in", "admin", a.Email)
	}
	linked, err := s.store.AuthUserIDs(ctx)
	if err != nil {
		return err
	}
	for offset := 0; ; {
		list, err := s.auth.Users(ctx, sesam.ListOptions{Limit: 100, Offset: offset})
		if err != nil {
			return err
		}
		for _, au := range list {
			if linked[au.ID] {
				offset++
				continue
			}
			if err := s.auth.DeleteUser(ctx, au.ID); err != nil {
				return err
			}
		}
		if len(list) < 100 {
			return nil
		}
	}
}

func (s *Service) moveAdminToAuth(ctx context.Context, a store.UnmovedAdmin) error {
	au, err := s.auth.UserByEmail(ctx, a.Email)
	if errors.Is(err, sesam.ErrNotFound) {
		au, err = s.auth.CreateUser(ctx, sesam.NewUser{Email: a.Email})
	}
	if err != nil {
		return err
	}
	if a.PasswordHash != "" {
		// Setting the hash ends the sesam user's sessions; they are copied
		// (again) below.
		if err := s.pw.SetPasswordHash(ctx, au.ID, a.PasswordHash); err != nil {
			if !errors.Is(err, sesam.ErrInvalidInput) {
				return err
			}
			slog.Warn("the password of an admin could not be taken over; set a new one with ownmail admin reset-password", "admin", a.Email)
		}
	}
	now := s.now()
	sessions, err := s.store.OldSessions(ctx, a.ID, now, now.Add(-SessionIdleTimeout))
	if err != nil {
		return err
	}
	for _, o := range sessions {
		// sesam's ExpiresAt is when the session ends if not used again:
		// idle timeout after the last use, at most the lifetime.
		expires := o.LastSeenAt.Add(SessionIdleTimeout)
		if o.ExpiresAt.Before(expires) {
			expires = o.ExpiresAt
		}
		err := s.auth.ImportSession(ctx, sesam.Session{
			ID: o.ID, UserID: au.ID, CreatedAt: o.CreatedAt, ExpiresAt: expires, LastSeenAt: o.LastSeenAt,
		})
		if err != nil && !errors.Is(err, ablage.ErrDuplicate) {
			return err
		}
	}
	return s.store.LinkAuthUser(ctx, a.ID, au.ID)
}

// authUserOf returns the sesam user id of an admin.
func authUserOf(a store.Admin) (string, error) {
	if a.AuthUserID == "" {
		return "", errorf(Internal, "the sign-in of %s has not been set up yet; restart OwnMail", a.Email)
	}
	return a.AuthUserID, nil
}

// dropAuthUser removes a sesam user whose admin could not be created or
// was removed. If that fails too, the next start removes it.
func (s *Service) dropAuthUser(ctx context.Context, id string) {
	if err := s.auth.DeleteUser(ctx, id); err != nil && !errors.Is(err, sesam.ErrNotFound) {
		slog.Warn("could not remove an unused sign-in user", "err", err)
	}
}

// authError turns an error of sesam into one of OwnMail, with OwnMail's
// wording.
func authError(err error) error {
	var rl *sesam.RateLimitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &rl):
		return errThrottled
	case errors.Is(err, sesam.ErrEmailTaken):
		return coded(Conflict, "admin_exists", "there is an admin with this address already")
	case errors.Is(err, sesam.ErrWrongPassword):
		return coded(Invalid, "current_password_wrong", "the current password is wrong")
	case errors.Is(err, sesam.ErrInvalidCredentials):
		return errWrongCredentials
	case errors.Is(err, sesam.ErrInvalidInput):
		return errorf(Invalid, "%s", lowerFirst(strings.TrimSuffix(err.Error(), ".")))
	}
	return newError(Internal, err)
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}
