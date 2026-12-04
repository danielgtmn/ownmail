package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ownlabs-dev/ablage"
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
	// DomainsOnly: the admin manages only their domains (AdminDomains);
	// false: everything.
	DomainsOnly bool
	// NoNotices: the admin gets no mails about problems.
	NoNotices bool
	// Language is the language of the mails to the admin ("" for English).
	Language string
}

var errAdminNotFound = notFoundf("admin not found")

func adminOf(r adminRow) Admin {
	a := Admin{ID: r.ID, Email: r.Email, CreatedAt: r.CreatedAt, PasswordAt: r.PasswordAt, DomainsOnly: r.DomainsOnly, NoNotices: r.NoNotices, Language: r.Language}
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
	return s.createAdmin(ctx, email, authUserID, firstOnly, nil)
}

// CreateDomainAdmin stores a new admin who manages only the mail domains
// (which must exist), in one transaction.
func (s *Store) CreateDomainAdmin(ctx context.Context, email, authUserID string, domains []string) (Admin, error) {
	if domains == nil {
		domains = []string{}
	}
	return s.createAdmin(ctx, email, authUserID, false, domains)
}

// createAdmin: domains nil makes an admin who manages everything.
func (s *Store) createAdmin(ctx context.Context, email, authUserID string, firstOnly bool, domains []string) (Admin, error) {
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
		row := adminRow{Email: NormalizeEmail(email), AuthUserID: &authUserID, CreatedAt: now, PasswordAt: now, DomainsOnly: domains != nil}
		if err := r.admins.Create(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrReference) {
				return errAuthUserNotFound
			}
			return dup(err, conflictf("there is an admin with the address %s already", row.Email))
		}
		if err := addAdminDomains(ctx, r, row.ID, domains); err != nil {
			return err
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

// SetAdminNoNotices turns the mails about problems off (off) or on for
// an admin.
func (s *Store) SetAdminNoNotices(ctx context.Context, id string, off bool) (Admin, error) {
	if err := s.r.admins.Patch(ctx, id, ablage.Row{"no_notices": off}); err != nil {
		return Admin{}, missing(err, errAdminNotFound)
	}
	return s.Admin(ctx, id)
}

// SetAdminLanguage sets the language of the mails to an admin.
func (s *Store) SetAdminLanguage(ctx context.Context, id, language string) (Admin, error) {
	if err := s.r.admins.Patch(ctx, id, ablage.Row{"language": language}); err != nil {
		return Admin{}, missing(err, errAdminNotFound)
	}
	return s.Admin(ctx, id)
}

// DeleteAdmin removes an admin with their access tokens and domains. The
// last admin who manages everything cannot be removed. The admin's sesam
// user (and with it the sessions) is removed by the caller afterwards.
func (s *Store) DeleteAdmin(ctx context.Context, id string) error {
	return s.tx(ctx, func(r repos) error {
		if err := keepFullAdmin(ctx, r, id); err != nil {
			return err
		}
		return missing(r.admins.Delete(ctx, id), errAdminNotFound)
	})
}

// keepFullAdmin refuses when id is the last admin who manages everything
// (from before, without DomainsOnly).
func keepFullAdmin(ctx context.Context, r repos, id string) error {
	n, err := r.admins.Count(ctx, ablage.And(ablage.Ne("id", id), ablage.Eq("domains_only", false)))
	if err != nil {
		return err
	}
	if n == 0 {
		return conflictf("the last admin who manages everything cannot be removed or limited to some domains")
	}
	return nil
}

var errAdminDomainNotFound = invalidf("e-mail is not enabled for one of the domains")

// addAdminDomains gives admin id the domains.
func addAdminDomains(ctx context.Context, r repos, id string, domains []string) error {
	for _, d := range domains {
		row := adminDomainRow{AdminID: id, Domain: d}
		if err := r.adminDomains.Create(ctx, &row); err != nil {
			if errors.Is(err, ablage.ErrReference) {
				return errAdminDomainNotFound
			}
			if err := ignoreDup(err); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetAdminDomains makes admin id manage everything (domains nil) or only
// the mail domains (which must exist). The last admin who manages
// everything keeps doing so.
func (s *Store) SetAdminDomains(ctx context.Context, id string, domains []string) (Admin, error) {
	var out Admin
	err := s.tx(ctx, func(r repos) error {
		row, err := r.admins.Get(ctx, id)
		if err != nil {
			return missing(err, errAdminNotFound)
		}
		if domains != nil && !row.DomainsOnly {
			if err := keepFullAdmin(ctx, r, id); err != nil {
				return err
			}
		}
		if _, err := r.adminDomains.DeleteWhere(ctx, ablage.Eq("admin_id", id)); err != nil {
			return err
		}
		row.DomainsOnly = domains != nil
		if err := r.admins.Patch(ctx, id, ablage.Row{"domains_only": row.DomainsOnly}); err != nil {
			return err
		}
		if err := addAdminDomains(ctx, r, id, domains); err != nil {
			return err
		}
		out = adminOf(row)
		return nil
	})
	return out, err
}

// AdminDomains returns the domains of the admins with the ids, sorted, by
// admin id; admins without domains are left out.
func (s *Store) AdminDomains(ctx context.Context, ids ...string) (map[string][]string, error) {
	out := map[string][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.r.adminDomains.Find(ctx, ablage.Query{Where: ablage.In("admin_id", ids...),
		OrderBy: []ablage.Order{ablage.Asc("domain")}})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.AdminID] = append(out[row.AdminID], row.Domain)
	}
	return out, nil
}
