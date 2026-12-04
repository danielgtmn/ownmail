package storage

import (
	"context"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// quotaWarningRec exists while a mailbox was told it is nearly full (its
// id is the storage id), so a restart does not tell it again. It is
// deleted once the mailbox has room again.
type quotaWarningRec struct {
	ID string    `db:"id,id"`
	At time.Time `db:"at"`
}

// QuotaWarnings returns when each mailbox told it is nearly full was told.
func (s *Store) QuotaWarnings(ctx context.Context) (map[string]time.Time, error) {
	list, err := s.r.quotaWarnings.Find(ctx, ablage.Query{})
	if err != nil {
		return nil, err
	}
	out := make(map[string]time.Time, len(list))
	for _, w := range list {
		out[w.ID] = w.At.UTC()
	}
	return out, nil
}

// SetQuotaWarned records that a mailbox was told it is nearly full.
func (s *Store) SetQuotaWarned(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	return s.write(ctx, func(tx *repos, _ *changes) error {
		return tx.quotaWarnings.Upsert(ctx, &quotaWarningRec{ID: id, At: sec(s.now())})
	})
}

// ClearQuotaWarned forgets that a mailbox was told it is nearly full, so
// it is told again the next time it gets there.
func (s *Store) ClearQuotaWarned(ctx context.Context, id string) error {
	if err := checkID(id); err != nil {
		return err
	}
	return s.write(ctx, func(tx *repos, _ *changes) error {
		_, err := tx.quotaWarnings.DeleteWhere(ctx, ablage.Eq("id", id))
		return err
	})
}

// Usages returns what every mailbox with data stores, by storage id.
func (s *Store) Usages(ctx context.Context) (map[string]Usage, error) {
	list, err := s.r.mailboxes.Find(ctx, ablage.Query{})
	if err != nil {
		return nil, err
	}
	out := make(map[string]Usage, len(list))
	for _, m := range list {
		out[m.ID] = Usage{Bytes: m.UsedBytes, Messages: int(m.Messages)}
	}
	return out, nil
}
