package storage

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ownlabs-dev/ablage"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// TLS reports (RFC 8460) other servers sent about our domains: what they
// counted, no messages or addresses of people. Kept for
// config.TLSReportKeep; the report itself is stored as JSON.
type tlsReportRec struct {
	ID       string    `db:"id,id"`
	Received time.Time `db:"received,index"`
	Domain   string    `db:"domain,index"`
	Data     string    `db:"data"`
}

// AddTLSReports stores reports, replacing one with the same id (a report
// sent twice), and drops those older than config.TLSReportKeep.
func (s *Store) AddTLSReports(ctx context.Context, list []config.TLSReport) error {
	return s.write(ctx, func(tx *repos, _ *changes) error {
		for _, r := range list {
			b, err := json.Marshal(r)
			if err != nil {
				return err
			}
			rec := tlsReportRec{ID: r.ID, Received: sec(r.Received), Domain: r.Domain, Data: string(b)}
			_, err = tx.tlsReports.Get(ctx, r.ID)
			switch {
			case errors.Is(err, ablage.ErrNotFound):
				err = tx.tlsReports.Create(ctx, &rec)
			case err == nil:
				err = tx.tlsReports.Replace(ctx, &rec)
			}
			if err != nil {
				return err
			}
		}
		_, err := tx.tlsReports.DeleteWhere(ctx, ablage.Lt("received", sec(s.now().Add(-config.TLSReportKeep))))
		return err
	})
}

// TLSReports returns the reports received since then, oldest first.
func (s *Store) TLSReports(ctx context.Context, since time.Time) ([]config.TLSReport, error) {
	rows, err := s.r.tlsReports.Find(ctx, ablage.Query{Where: ablage.Gte("received", sec(since)),
		OrderBy: []ablage.Order{ablage.Asc("received")}})
	if err != nil {
		return nil, err
	}
	out := make([]config.TLSReport, 0, len(rows))
	for _, row := range rows {
		var r config.TLSReport
		if err := json.Unmarshal([]byte(row.Data), &r); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
