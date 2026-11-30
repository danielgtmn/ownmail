package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/danielgtmn/ablage"
)

// Admin is a person who manages the server. AuthUserID is the admin's
// sesam user, which holds the password and the sessions; "" only for an
// admin from before sesam that has not been moved yet.
type Admin struct {
	ID         string
	Email      string
	AuthUserID string
	CreatedAt  time.Time
	PasswordAt time.Time
}

var errAdminNotFound = notFoundf("admin not found")

func adminOf(r adminRow) Admin {
	a := Admin{ID: r.ID, Email: r.Email, CreatedAt: r.CreatedAt, PasswordAt: r.PasswordAt}
	if r.AuthUserID != nil {
		a.AuthUserID = *r.AuthUserID
	}
	return a
}

// NormalizeEmail is how admin addresses are stored and compared.
func NormalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// CountAdmins returns how many admins there are.
func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	n, err := s.r.admins.Count(ctx, ablage.All)
	return int(n), err
}

// CreateAdmin stores a new admin signing in as the sesam user authUserID.
// With firstOnly it refuses when an admin exists already, in the same
// transaction (first-run setup).
func (s *Store) CreateAdmin(ctx context.Context, email, authUserID string, firstOnly bool) (Admin, error) {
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
		row := adminRow{Email: NormalizeEmail(email), AuthUserID: &authUserID, CreatedAt: now, PasswordAt: now}
		if err := r.admins.Create(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrReference) {
				return errAuthUserNotFound
			}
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

// AdminByAuthUserID returns the admin who signs in as the sesam user id.
func (s *Store) AdminByAuthUserID(ctx context.Context, id string) (Admin, error) {
	if id == "" {
		return Admin{}, errAdminNotFound
	}
	row, err := s.r.admins.First(ctx, ablage.Query{Where: ablage.Eq("auth_user_id", id)})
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

// SetAdminPasswordAt records that an admin's password was just set. The
// password itself is sesam's (internal/control).
func (s *Store) SetAdminPasswordAt(ctx context.Context, id string) error {
	return missing(s.r.admins.Patch(ctx, id, ablage.Row{"password_at": s.now()}), errAdminNotFound)
}

// DeleteAdmin removes an admin with their access tokens. The last admin
// cannot be removed. The admin's sesam user (and with it the sessions) is
// removed by the caller afterwards.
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
