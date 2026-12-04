package store

import (
	"context"
	"time"

	"github.com/ownlabs-dev/ablage"
)

// Notice is a problem the admins were told about by mail: ID names it,
// Since is when it was first reported and SentAt when the last mail about
// it went out.
type Notice struct {
	ID     string
	Since  time.Time
	SentAt time.Time
}

// Notices returns every problem reported and not over yet.
func (s *Store) Notices(ctx context.Context) ([]Notice, error) {
	rows, err := s.r.notices.Find(ctx, ablage.Query{})
	if err != nil {
		return nil, err
	}
	out := make([]Notice, len(rows))
	for i, r := range rows {
		out[i] = Notice{ID: r.ID, Since: r.Since, SentAt: r.SentAt}
	}
	return out, nil
}

// PutNotice stores that a mail about the problem n.ID went out.
func (s *Store) PutNotice(ctx context.Context, n Notice) error {
	return s.r.notices.Upsert(ctx, &noticeRow{ID: n.ID, Since: seconds(n.Since), SentAt: seconds(n.SentAt)})
}

// DeleteNotices forgets problems that are over.
func (s *Store) DeleteNotices(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.tx(ctx, func(r repos) error {
		for _, id := range ids {
			if _, err := r.notices.DeleteWhere(ctx, ablage.Eq("id", id)); err != nil {
				return err
			}
		}
		return nil
	})
}
