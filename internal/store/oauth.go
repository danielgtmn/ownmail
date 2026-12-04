package store

import (
	"context"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// OAuthGrant is what an admin allowed a program connected with OAuth.
type OAuthGrant struct {
	AdminID           string
	ClientID          string
	Access            string
	MayForwardOutside bool
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

var errOAuthGrantNotFound = notFoundf("program not connected")

func oauthGrantOf(r oauthGrantRow) OAuthGrant {
	return OAuthGrant{AdminID: r.AdminID, ClientID: r.ClientID, Access: r.Access, MayForwardOutside: r.MayForwardOutside,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

// PutOAuthGrant stores what an admin allowed a program, replacing what
// they allowed it before.
func (s *Store) PutOAuthGrant(ctx context.Context, g OAuthGrant) error {
	return s.tx(ctx, func(r repos) error {
		now := s.now()
		old, err := r.oauthGrants.First(ctx, ablage.Query{Where: ablage.And(ablage.Eq("admin_id", g.AdminID), ablage.Eq("client_id", g.ClientID))})
		switch {
		case errors.Is(err, ablage.ErrNotFound):
			err = r.oauthGrants.Create(ctx, &oauthGrantRow{AdminID: g.AdminID, ClientID: g.ClientID, Access: g.Access,
				MayForwardOutside: g.MayForwardOutside, CreatedAt: now, UpdatedAt: now})
			if errors.Is(err, ablage.ErrReference) {
				return errAdminNotFound
			}
			return err
		case err != nil:
			return err
		}
		return r.oauthGrants.Patch(ctx, old.ID, ablage.Row{"access": g.Access, "may_forward_outside": g.MayForwardOutside, "updated_at": now})
	})
}

// OAuthGrant returns what an admin allowed a program.
func (s *Store) OAuthGrant(ctx context.Context, adminID, clientID string) (OAuthGrant, error) {
	row, err := s.r.oauthGrants.First(ctx, ablage.Query{Where: ablage.And(ablage.Eq("admin_id", adminID), ablage.Eq("client_id", clientID))})
	if err != nil {
		return OAuthGrant{}, missing(err, errOAuthGrantNotFound)
	}
	return oauthGrantOf(row), nil
}

// OAuthGrants lists what an admin allowed programs.
func (s *Store) OAuthGrants(ctx context.Context, adminID string) ([]OAuthGrant, error) {
	rows, err := s.r.oauthGrants.Find(ctx, ablage.Query{Where: ablage.Eq("admin_id", adminID), OrderBy: byCreation})
	if err != nil {
		return nil, err
	}
	out := make([]OAuthGrant, len(rows))
	for i, r := range rows {
		out[i] = oauthGrantOf(r)
	}
	return out, nil
}

// DeleteOAuthGrant removes what an admin allowed a program (also when
// there was nothing).
func (s *Store) DeleteOAuthGrant(ctx context.Context, adminID, clientID string) error {
	_, err := s.r.oauthGrants.DeleteWhere(ctx, ablage.And(ablage.Eq("admin_id", adminID), ablage.Eq("client_id", clientID)))
	return err
}
