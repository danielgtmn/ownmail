package store

import (
	"context"
	"time"

	"github.com/ownlabs-dev/ablage"
	"github.com/ownlabs-dev/sesam/v2"
)

// declareSignIn declares sesam's tables (auth_users, auth_sessions,
// auth_accounts, auth_verifications, auth_rate_limits) on st, so they are
// created and migrated with OwnMail's own and admins can reference
// auth_users. internal/control sets up sesam with its full configuration
// on the same store; declaring the same tables again there changes
// nothing. sesam.New does not touch the database. The store has no table
// prefix, which sesam needs for these names.
func declareSignIn(st ablage.Store) error {
	_, err := sesam.New(sesam.Config{Store: st, BaseURL: "http://localhost"})
	return err
}

// Ablage is the store OwnMail's data lives in, for sesam (internal/control),
// which keeps its tables next to OwnMail's.
func (s *Store) Ablage() ablage.Store { return s.st }

var errAuthUserNotFound = notFoundf("sign-in user not found")

// Moving sign-in to sesam: admins created before it have a password hash
// and sessions here and no sesam user yet. internal/control moves them
// once at start (moveAdminsToAuth); these are the reads and the final step
// it needs.

// UnmovedAdmin is an admin without a sesam user yet, with the password
// hash still kept here.
type UnmovedAdmin struct {
	ID           string
	Email        string
	PasswordHash string
}

// UnmovedAdmins lists admins that have no sesam user yet, oldest first.
func (s *Store) UnmovedAdmins(ctx context.Context) ([]UnmovedAdmin, error) {
	list, err := s.r.admins.Find(ctx, ablage.Query{Where: ablage.Null("auth_user_id"), OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	var out []UnmovedAdmin
	for _, a := range list {
		out = append(out, UnmovedAdmin{ID: a.ID, Email: a.Email, PasswordHash: a.PasswordHash})
	}
	return out, nil
}

// OldSession is a session kept here before sign-in moved. ID is the hex
// SHA-256 of the cookie value, as in sesam's auth_sessions.
type OldSession struct {
	ID         string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// OldSessions lists an admin's sessions here that have not ended at now
// (expired, or idle since before idleSince).
func (s *Store) OldSessions(ctx context.Context, adminID string, now, idleSince time.Time) ([]OldSession, error) {
	list, err := s.r.sessions.Find(ctx, ablage.Query{
		Where: ablage.And(ablage.Eq("admin_id", adminID), ablage.Gt("expires_at", seconds(now)),
			ablage.Gt("last_seen_at", seconds(idleSince))),
		OrderBy: byCreation,
	})
	if err != nil {
		return nil, err
	}
	var out []OldSession
	for _, o := range list {
		out = append(out, OldSession{ID: o.ID, CreatedAt: o.CreatedAt, LastSeenAt: o.LastSeenAt, ExpiresAt: o.ExpiresAt})
	}
	return out, nil
}

// LinkAuthUser links an admin to their sesam user, forgets the password
// hash kept here and removes the admin's sessions here (they were copied).
// It fails with ErrConflict when the admin is linked already.
func (s *Store) LinkAuthUser(ctx context.Context, id, authUserID string) error {
	return s.tx(ctx, func(r repos) error {
		n, err := r.admins.UpdateWhere(ctx, ablage.And(ablage.Eq("id", id), ablage.Null("auth_user_id")),
			ablage.Row{"auth_user_id": authUserID, "password_hash": ""})
		if err != nil {
			return err
		}
		if n == 0 {
			return conflictf("the admin is linked already")
		}
		_, err = r.sessions.DeleteWhere(ctx, ablage.Eq("admin_id", id))
		return err
	})
}

// AuthUserIDs returns the sesam user ids that admins are linked to.
func (s *Store) AuthUserIDs(ctx context.Context) (map[string]bool, error) {
	list, err := s.r.admins.Find(ctx, ablage.Query{Where: ablage.NotNull("auth_user_id")})
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, a := range list {
		out[*a.AuthUserID] = true
	}
	return out, nil
}

// AddUnmovedAdmin stores an admin as created before sign-in moved, with a
// password hash here and no sesam user. Only for tests of the move.
func (s *Store) AddUnmovedAdmin(ctx context.Context, email, passwordHash string) (Admin, error) {
	now := s.now()
	row := adminRow{Email: NormalizeEmail(email), PasswordHash: passwordHash, CreatedAt: now, PasswordAt: now}
	if err := s.r.admins.Create(ctx, &row); err != nil {
		return Admin{}, dup(err, conflictf("there is an admin with the address %s already", row.Email))
	}
	return adminOf(row), nil
}

// AddOldSession stores a session as kept before sign-in moved. Only for
// tests of the move (a database from before has them already).
func (s *Store) AddOldSession(ctx context.Context, adminID string, o OldSession) error {
	return s.r.sessions.Create(ctx, &sessionRow{ID: o.ID, AdminID: adminID, CreatedAt: seconds(o.CreatedAt),
		LastSeenAt: seconds(o.LastSeenAt), ExpiresAt: seconds(o.ExpiresAt)})
}
