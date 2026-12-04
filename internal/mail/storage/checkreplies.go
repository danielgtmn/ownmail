package storage

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/ownlabs-dev/ablage"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Answers of checking services to test messages of the deliverability
// check (#20), kept for config.CheckReplyKeep and at most
// config.CheckReplyMax per domain; the answer is stored as JSON.
type checkReplyRec struct {
	Token    string `db:"token,id"`
	Domain   string `db:"domain,index"`
	Received int64  `db:"received,index"` // Unix nanoseconds, to order answers of one second
	Data     string `db:"data"`
}

// AddCheckReply stores an answer (the first one per token is kept) and
// drops old ones.
func (s *Store) AddCheckReply(ctx context.Context, r config.CheckReply) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.write(ctx, func(tx *repos, _ *changes) error {
		if _, err := tx.checkReplies.Get(ctx, r.Token); err == nil {
			return nil
		} else if !errors.Is(err, ablage.ErrNotFound) {
			return err
		}
		if err := tx.checkReplies.Create(ctx, &checkReplyRec{Token: r.Token, Domain: r.Domain, Received: r.Received.UnixNano(), Data: string(b)}); err != nil {
			return err
		}
		if _, err := tx.checkReplies.DeleteWhere(ctx, ablage.Lt("received", s.now().Add(-config.CheckReplyKeep).UnixNano())); err != nil {
			return err
		}
		rows, err := tx.checkReplies.Find(ctx, ablage.Query{Where: ablage.Eq("domain", r.Domain),
			OrderBy: []ablage.Order{ablage.Desc("received")}})
		if err != nil {
			return err
		}
		for _, old := range rows[min(len(rows), config.CheckReplyMax):] {
			if err := tx.checkReplies.Delete(ctx, old.Token); err != nil {
				return err
			}
		}
		return nil
	})
}

// CheckReplies returns the answers kept for a domain, newest first.
func (s *Store) CheckReplies(ctx context.Context, domain string) ([]config.CheckReply, error) {
	rows, err := s.r.checkReplies.Find(ctx, ablage.Query{Where: ablage.Eq("domain", domain),
		OrderBy: []ablage.Order{ablage.Desc("received")}})
	if err != nil {
		return nil, err
	}
	out := make([]config.CheckReply, 0, len(rows))
	for _, row := range rows {
		var r config.CheckReply
		if err := json.Unmarshal([]byte(row.Data), &r); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}
