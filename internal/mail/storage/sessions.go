package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Sessions of the self-service area (package account) are sesam's, in its
// auth_* tables of mail.db: a mailbox signs in as the sesam user whose
// username is its storage id. What the sessions of a mailbox were opened
// with (address and password) is kept here, so they end as soon as either
// changes.

// SignInStore is the store sesam keeps the sessions in: the writer of
// mail.db (sesam both reads and writes them). Its tables are declared in
// Open.
func (s *Store) SignInStore() ablage.Store { return s.ws }

// AccountSignIn is what the self-service sessions of a mailbox were opened
// with: the address and a fingerprint of the password hash.
type AccountSignIn struct {
	StorageID  string
	Address    string
	Credential string
}

// AccountSignIn returns what the sessions of a mailbox were opened with;
// ok is false if it has none.
func (s *Store) AccountSignIn(ctx context.Context, storageID string) (a AccountSignIn, ok bool, err error) {
	r, err := s.r.signIns.Get(ctx, storageID)
	if errors.Is(err, ablage.ErrNotFound) {
		return a, false, nil
	}
	if err != nil {
		return a, false, err
	}
	return AccountSignIn{StorageID: r.ID, Address: r.Address, Credential: r.Credential}, true, nil
}

// SetAccountSignIn records what the sessions of a mailbox are opened with
// from now on.
func (s *Store) SetAccountSignIn(ctx context.Context, a AccountSignIn) error {
	if err := checkID(a.StorageID); err != nil {
		return err
	}
	return s.write(ctx, func(tx *repos, _ *changes) error {
		n, err := tx.signIns.UpdateWhere(ctx, ablage.Eq("id", a.StorageID), ablage.Row{"address": a.Address, "credential": a.Credential})
		if err != nil || n > 0 {
			return err
		}
		return tx.signIns.Create(ctx, &accountSignInRec{ID: a.StorageID, Address: a.Address, Credential: a.Credential})
	})
}

// DeleteAccountSignIn forgets it, for a mailbox that is gone.
func (s *Store) DeleteAccountSignIn(ctx context.Context, storageID string) error {
	return s.write(ctx, func(tx *repos, _ *changes) error {
		_, err := tx.signIns.DeleteWhere(ctx, ablage.Eq("id", storageID))
		return err
	})
}

// ClearOldAccountSessions removes the sessions kept before sesam; they
// cannot be taken over (see package account) and end once.
func (s *Store) ClearOldAccountSessions(ctx context.Context) error {
	n, err := s.r.sessions.Count(ctx, ablage.All)
	if err != nil || n == 0 {
		return err
	}
	return s.write(ctx, func(tx *repos, _ *changes) error {
		_, err := tx.sessions.DeleteWhere(ctx, ablage.All)
		return err
	})
}

// AppPasswordUse is the last reported use of an app password.
type AppPasswordUse struct {
	At      time.Time
	Network string
}

// maxUseEvents bounds how many use events AppPasswordUses reads.
const maxUseEvents = 5000

// AppPasswordUses returns the last use of each app password of a mailbox
// that is still in the events (EventRetention), by app password id.
func (s *Store) AppPasswordUses(ctx context.Context, storageID string) (map[string]AppPasswordUse, error) {
	list, err := s.r.events.Find(ctx, ablage.Query{
		Where:   ablage.And(ablage.Eq("storage_id", storageID), ablage.Eq("kind", config.EventAppPasswordUsed)),
		OrderBy: []ablage.Order{ablage.Desc("seq")},
		Limit:   maxUseEvents,
	})
	if err != nil {
		return nil, err
	}
	out := map[string]AppPasswordUse{}
	for _, r := range list {
		var ch config.AccountChange
		if json.Unmarshal([]byte(r.Account), &ch) != nil || ch.AppPasswordID == "" {
			continue
		}
		if _, seen := out[ch.AppPasswordID]; !seen {
			out[ch.AppPasswordID] = AppPasswordUse{At: r.At.UTC(), Network: ch.Network}
		}
	}
	return out, nil
}
