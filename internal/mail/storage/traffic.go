package storage

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/ownlabs-dev/ablage"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Mail traffic: how many messages came in, were turned away, went out and
// bounced, counted per hour. Only numbers are kept: no addresses, senders
// or content. Counting happens in memory (CountTraffic is cheap and never
// fails, so a flood of refused connections costs no writes) and is written
// to the traffic table by FlushTraffic, which the service calls every
// minute and on shutdown; Traffic reads both.

// TrafficKind is one counter.
type TrafficKind int

const (
	// TrafficReceived: a message from another server accepted (once per
	// message, not per mailbox).
	TrafficReceived TrafficKind = iota
	// TrafficJunk: a received message judged as junk (a subset of
	// TrafficReceived).
	TrafficJunk
	// TrafficRejected: a recipient or message refused for good (a 5xx
	// answer to another server).
	TrafficRejected
	// TrafficGreylisted: a first attempt asked to come back later
	// (greylisting). Counted on its own: most senders try again and the
	// message then counts as received.
	TrafficGreylisted
	// TrafficSent: a recipient delivered to another server.
	TrafficSent
	// TrafficBounced: a recipient given up on.
	TrafficBounced
	// TrafficSubmitted: a message accepted from a mail program or the web.
	TrafficSubmitted
)

// TrafficKeep is how long hourly counts are kept: a little more than the
// 7 days the longest view shows.
const TrafficKeep = 8 * 24 * time.Hour

// trafficRec is one hour; the id is the hour's start in Unix seconds.
type trafficRec struct {
	ID         string    `db:"id,id"`
	Hour       time.Time `db:"hour,index"`
	Received   int64     `db:"received"`
	Junk       int64     `db:"junk"`
	Rejected   int64     `db:"rejected"`
	Greylisted int64     `db:"greylisted"`
	Sent       int64     `db:"sent"`
	Bounced    int64     `db:"bounced"`
	Submitted  int64     `db:"submitted"`
}

// trafficCounts are the counts of one hour not written yet.
type trafficCounts struct {
	mu      sync.Mutex
	pending map[int64]*config.TrafficHour
}

func add(h *config.TrafficHour, k TrafficKind, n int64) {
	switch k {
	case TrafficReceived:
		h.Received += n
	case TrafficJunk:
		h.Junk += n
	case TrafficRejected:
		h.Rejected += n
	case TrafficGreylisted:
		h.Greylisted += n
	case TrafficSent:
		h.Sent += n
	case TrafficBounced:
		h.Bounced += n
	case TrafficSubmitted:
		h.Submitted += n
	}
}

func merge(dst *config.TrafficHour, src config.TrafficHour) {
	dst.Received += src.Received
	dst.Junk += src.Junk
	dst.Rejected += src.Rejected
	dst.Greylisted += src.Greylisted
	dst.Sent += src.Sent
	dst.Bounced += src.Bounced
	dst.Submitted += src.Submitted
}

// CountTraffic adds n to counter k of the current hour.
func (s *Store) CountTraffic(k TrafficKind, n int) {
	if s == nil || n <= 0 {
		return
	}
	hour := s.now().UTC().Truncate(time.Hour)
	s.traffic.mu.Lock()
	defer s.traffic.mu.Unlock()
	if s.traffic.pending == nil {
		s.traffic.pending = map[int64]*config.TrafficHour{}
	}
	h := s.traffic.pending[hour.Unix()]
	if h == nil {
		h = &config.TrafficHour{At: hour}
		s.traffic.pending[hour.Unix()] = h
	}
	add(h, k, int64(n))
}

// takePending removes and returns the counts not written yet.
func (s *Store) takePending() map[int64]*config.TrafficHour {
	s.traffic.mu.Lock()
	defer s.traffic.mu.Unlock()
	p := s.traffic.pending
	s.traffic.pending = nil
	return p
}

// pendingCopy returns a copy of the counts not written yet.
func (s *Store) pendingCopy() []config.TrafficHour {
	s.traffic.mu.Lock()
	defer s.traffic.mu.Unlock()
	out := make([]config.TrafficHour, 0, len(s.traffic.pending))
	for _, h := range s.traffic.pending {
		out = append(out, *h)
	}
	return out
}

// FlushTraffic writes the counts kept in memory. On failure they are kept
// for the next attempt.
func (s *Store) FlushTraffic(ctx context.Context) error {
	p := s.takePending()
	if len(p) == 0 {
		return nil
	}
	err := s.write(ctx, func(tx *repos, _ *changes) error {
		for key, h := range p {
			id := strconv.FormatInt(key, 10)
			r, err := tx.traffic.Get(ctx, id)
			if errors.Is(err, ablage.ErrNotFound) {
				r = trafficRec{ID: id, Hour: sec(h.At)}
				fill(&r, *h)
				if err := tx.traffic.Create(ctx, &r); err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			sum := hourOf(r)
			merge(&sum, *h)
			fill(&r, sum)
			if err := tx.traffic.Replace(ctx, &r); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// Put them back so they are not lost.
		s.traffic.mu.Lock()
		if s.traffic.pending == nil {
			s.traffic.pending = map[int64]*config.TrafficHour{}
		}
		for key, h := range p {
			if cur := s.traffic.pending[key]; cur != nil {
				merge(cur, *h)
			} else {
				s.traffic.pending[key] = h
			}
		}
		s.traffic.mu.Unlock()
	}
	return err
}

func fill(r *trafficRec, h config.TrafficHour) {
	r.Received, r.Junk, r.Rejected, r.Greylisted = h.Received, h.Junk, h.Rejected, h.Greylisted
	r.Sent, r.Bounced, r.Submitted = h.Sent, h.Bounced, h.Submitted
}

func hourOf(r trafficRec) config.TrafficHour {
	return config.TrafficHour{At: r.Hour.UTC(), Received: r.Received, Junk: r.Junk, Rejected: r.Rejected,
		Greylisted: r.Greylisted, Sent: r.Sent, Bounced: r.Bounced, Submitted: r.Submitted}
}

// Traffic returns the hours from since on that have any counts, oldest
// first, including the counts not written yet.
func (s *Store) Traffic(ctx context.Context, since time.Time) ([]config.TrafficHour, error) {
	since = since.UTC().Truncate(time.Hour)
	rows, err := s.r.traffic.Find(ctx, ablage.Query{Where: ablage.Gte("hour", sec(since)),
		OrderBy: []ablage.Order{ablage.Asc("hour")}})
	if err != nil {
		return nil, err
	}
	byHour := map[int64]*config.TrafficHour{}
	out := make([]config.TrafficHour, 0, len(rows)+1)
	for _, r := range rows {
		out = append(out, hourOf(r))
	}
	for i := range out {
		byHour[out[i].At.Unix()] = &out[i]
	}
	var extra []config.TrafficHour
	for _, h := range s.pendingCopy() {
		if h.At.Before(since) {
			continue
		}
		if cur := byHour[h.At.Unix()]; cur != nil {
			merge(cur, h)
		} else {
			extra = append(extra, h)
		}
	}
	if len(extra) > 0 {
		out = append(out, extra...)
		slices.SortFunc(out, func(a, b config.TrafficHour) int { return a.At.Compare(b.At) })
	}
	return out, nil
}

// PruneTraffic deletes hours older than TrafficKeep.
func (s *Store) PruneTraffic(ctx context.Context) error {
	cut := sec(s.now().Add(-TrafficKeep).UTC().Truncate(time.Hour))
	return s.write(ctx, func(tx *repos, _ *changes) error {
		_, err := tx.traffic.DeleteWhere(ctx, ablage.Lt("hour", cut))
		return err
	})
}
