package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// AdminToken is an admin's access token for AI programs and scripts. Hash
// is the hex SHA-256 of the token; the token itself is never stored.
type AdminToken struct {
	ID         string
	AdminID    string
	Name       string
	Hash       string
	Access     string
	CreatedAt  time.Time
	LastUsedAt *time.Time
	// ExpiresAt nil means the token never expires.
	ExpiresAt *time.Time
	// NoOutsideForwarding: see adminTokenRow.
	NoOutsideForwarding bool
}

var errTokenNotFound = notFoundf("access token not found")

func adminTokenOf(r adminTokenRow) AdminToken {
	return AdminToken{ID: r.ID, AdminID: r.AdminID, Name: r.Name, Hash: r.Hash, Access: r.Access, CreatedAt: r.CreatedAt,
		LastUsedAt: r.LastUsedAt, ExpiresAt: r.ExpiresAt, NoOutsideForwarding: r.NoOutsideForwarding}
}

// CreateAdminToken stores a new token of an admin; ID and CreatedAt are
// set here.
func (s *Store) CreateAdminToken(ctx context.Context, t AdminToken) (AdminToken, error) {
	row := adminTokenRow{AdminID: t.AdminID, Name: t.Name, Hash: t.Hash, Access: t.Access, CreatedAt: s.now(),
		ExpiresAt: secondsPtr(t.ExpiresAt), NoOutsideForwarding: t.NoOutsideForwarding}
	if err := s.r.adminTokens.Create(ctx, &row); err != nil {
		if errors.Is(err, ablage.ErrReference) {
			return AdminToken{}, errAdminNotFound
		}
		return AdminToken{}, dup(err, conflictf("this access token exists already"))
	}
	return adminTokenOf(row), nil
}

// AdminTokens lists an admin's tokens in the order they were created.
func (s *Store) AdminTokens(ctx context.Context, adminID string) ([]AdminToken, error) {
	rows, err := s.r.adminTokens.Find(ctx, ablage.Query{Where: ablage.Eq("admin_id", adminID), OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]AdminToken, len(rows))
	for i, r := range rows {
		out[i] = adminTokenOf(r)
	}
	return out, nil
}

// AdminTokenByHash returns the token with the hash.
func (s *Store) AdminTokenByHash(ctx context.Context, hash string) (AdminToken, error) {
	if hash == "" {
		return AdminToken{}, errTokenNotFound
	}
	row, err := s.r.adminTokens.First(ctx, ablage.Query{Where: ablage.Eq("hash", hash)})
	if err != nil {
		return AdminToken{}, missing(err, errTokenNotFound)
	}
	return adminTokenOf(row), nil
}

// TouchAdminToken records a use of a token.
func (s *Store) TouchAdminToken(ctx context.Context, id string, at time.Time) error {
	return missing(s.r.adminTokens.Patch(ctx, id, ablage.Row{"last_used_at": seconds(at)}), errTokenNotFound)
}

// DeleteAdminToken removes a token of an admin; a token of another admin
// is not found.
func (s *Store) DeleteAdminToken(ctx context.Context, adminID, id string) error {
	n, err := s.r.adminTokens.DeleteWhere(ctx, ablage.And(ablage.Eq("id", id), ablage.Eq("admin_id", adminID)))
	if err != nil {
		return err
	}
	if n == 0 {
		return errTokenNotFound
	}
	return nil
}
