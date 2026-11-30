package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/danielgtmn/ablage"
)

// Admin is a person who manages the server. PasswordHash is an argon2id
// hash (internal/passwd); it never leaves internal/control.
type Admin struct {
	ID           string
	Email        string
	PasswordHash string
	CreatedAt    time.Time
	PasswordAt   time.Time
}

// Session is a signed-in admin. ID is the hash of the cookie value.
type Session struct {
	ID         string
	AdminID    string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

var (
	errAdminNotFound   = notFoundf("admin not found")
	errSessionNotFound = notFoundf("session not found")
)

func adminOf(r adminRow) Admin {
	return Admin{ID: r.ID, Email: r.Email, PasswordHash: r.PasswordHash, CreatedAt: r.CreatedAt, PasswordAt: r.PasswordAt}
}

// NormalizeEmail is how admin addresses are stored and compared.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// CountAdmins returns how many admins there are.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	n, err := s.r.admins.Count(ctx, ablage.All)
	return int(n), err
}

// CreateAdmin stores a new admin. With firstOnly it refuses when an admin
// exists already, in the same transaction (first-run setup).
func (s *Store) CreateAdmin(ctx context.Context, email, hash string, firstOnly bool) (Admin, error) {
	var out Admin
	err := s.tx(ctx, func(r repos) error {
		if firstOnly {
			n, err := r.admins.Count(ctx, ablage.All)
			if err != nil {
				return err
			}
			if n > 0 {
				return conflictf("the server is set up already; sign in instead")
			}
		}
		now := s.now()
		row := adminRow{Email: NormalizeEmail(email), PasswordHash: hash, CreatedAt: now, PasswordAt: now}
		if err := r.admins.Create(ctx, &row); err != nil {
			return dup(err, conflictf("there is an admin with the address %s already", row.Email))
		}
		out = adminOf(row)
		return nil
	})
	return out, err
}

// Admin returns one admin.
func (s *Store) Admin(ctx context.Context, id string) (Admin, error) {
	if id == "" {
		return Admin{}, errAdminNotFound
	}
	row, err := s.r.admins.Get(ctx, id)
	if err != nil {
		return Admin{}, missing(err, errAdminNotFound)
	}
	return adminOf(row), nil
}

// AdminByEmail returns the admin with the address.
func (s *Store) AdminByEmail(ctx context.Context, email string) (Admin, error) {
	row, err := s.r.admins.First(ctx, ablage.Query{Where: ablage.Eq("email", NormalizeEmail(email))})
	if err != nil {
		return Admin{}, missing(err, errAdminNotFound)
	}
	return adminOf(row), nil
}

// Admins returns every admin in the order they were created.
func (s *Store) Admins(ctx context.Context) ([]Admin, error) {
	rows, err := s.r.admins.Find(ctx, ablage.Query{OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]Admin, len(rows))
	for i, r := range rows {
		out[i] = adminOf(r)
	}
	return out, nil
}

// SetAdminPassword replaces an admin's password hash and ends every session
// of the admin except keepSession ("" ends all).
func (s *Store) SetAdminPassword(ctx context.Context, id, hash, keepSession string) error {
	return s.tx(ctx, func(r repos) error {
		if err := r.admins.Patch(ctx, id, ablage.Row{"password_hash": hash, "password_at": s.now()}); err != nil {
			return missing(err, errAdminNotFound)
		}
		_, err := r.sessions.DeleteWhere(ctx, ablage.And(ablage.Eq("admin_id", id), ablage.Ne("id", keepSession)))
		return err
	})
}

// DeleteAdmin removes an admin with their sessions. The last admin cannot
// be removed.
func (s *Store) DeleteAdmin(ctx context.Context, id string) error {
	return s.tx(ctx, func(r repos) error {
		n, err := r.admins.Count(ctx, ablage.Ne("id", id))
		if err != nil {
			return err
		}
		if n == 0 {
			return conflictf("the last admin cannot be removed")
		}
		return missing(r.admins.Delete(ctx, id), errAdminNotFound)
	})
}

// CreateSession stores a session.
func (s *Store) CreateSession(ctx context.Context, sess Session) error {
	row := sessionRow{ID: sess.ID, AdminID: sess.AdminID, CreatedAt: seconds(sess.CreatedAt),
		LastSeenAt: seconds(sess.LastSeenAt), ExpiresAt: seconds(sess.ExpiresAt)}
	err := s.r.sessions.Create(ctx, &row)
	if errors.Is(err, ablage.ErrReference) {
		return errAdminNotFound
	}
	return err
}

// Session returns one session.
func (s *Store) Session(ctx context.Context, id string) (Session, error) {
	if id == "" {
		return Session{}, errSessionNotFound
	}
	row, err := s.r.sessions.Get(ctx, id)
	if err != nil {
		return Session{}, missing(err, errSessionNotFound)
	}
	return Session{ID: row.ID, AdminID: row.AdminID, CreatedAt: row.CreatedAt, LastSeenAt: row.LastSeenAt, ExpiresAt: row.ExpiresAt}, nil
}

// TouchSession records a request of a session.
func (s *Store) TouchSession(ctx context.Context, id string, at time.Time) error {
	return missing(s.r.sessions.Patch(ctx, id, ablage.Row{"last_seen_at": seconds(at)}), errSessionNotFound)
}

// DeleteSession ends a session; an unknown one is no error.
func (s *Store) DeleteSession(ctx context.Context, id string) error {
	_, err := s.r.sessions.DeleteWhere(ctx, ablage.Eq("id", id))
	return err
}

// DeleteSessionsOf ends every session of an admin.
func (s *Store) DeleteSessionsOf(ctx context.Context, adminID string) error {
	_, err := s.r.sessions.DeleteWhere(ctx, ablage.Eq("admin_id", adminID))
	return err
}

// DeleteExpiredSessions removes sessions that ended before now or were idle
// since before idleSince.
func (s *Store) DeleteExpiredSessions(ctx context.Context, now, idleSince time.Time) error {
	_, err := s.r.sessions.DeleteWhere(ctx, ablage.Or(ablage.Lt("expires_at", seconds(now)), ablage.Lt("last_seen_at", seconds(idleSince))))
	return err
}
