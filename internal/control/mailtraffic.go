package control

import (
	"context"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// MailTrafficSource is the part of the mail service's admin socket that
// reports how much mail flowed (hourly counts); *config.Client satisfies
// it.
type MailTrafficSource interface {
	Traffic(ctx context.Context) ([]config.TrafficHour, error)
}

// Ranges of MailTraffic.
const (
	TrafficRange24h = "24h"
	TrafficRange7d  = "7d"
)

// MailTrafficCounts are counts of mail over some time. Only numbers: the
// mail service keeps no addresses, senders or content for them.
type MailTrafficCounts struct {
	// Received: messages from other servers accepted (once per message).
	Received int64 `json:"received"`
	// Sent: recipients delivered to other servers.
	Sent int64 `json:"sent"`
	// Rejected: recipients and messages refused for good.
	Rejected int64 `json:"rejected"`
	// Junk: received messages judged as junk (part of Received).
	Junk int64 `json:"junk"`
	// Bounced: recipients given up on.
	Bounced int64 `json:"bounced"`
	// Greylisted: first attempts asked to come back later (not part of
	// Rejected; most senders try again and are then counted as received).
	Greylisted int64 `json:"greylisted"`
	// Submitted: messages accepted from mail programs and the web.
	Submitted int64 `json:"submitted"`
}

func (c *MailTrafficCounts) add(h config.TrafficHour) {
	c.Received += h.Received
	c.Sent += h.Sent
	c.Rejected += h.Rejected
	c.Junk += h.Junk
	c.Bounced += h.Bounced
	c.Greylisted += h.Greylisted
	c.Submitted += h.Submitted
}

// MailTrafficPoint are the counts of one hour starting at At.
type MailTrafficPoint struct {
	At time.Time `json:"at"`
	MailTrafficCounts
}

// MailTraffic is how much mail flowed in a range: hourly points, oldest
// first, the last one the current hour (still counting).
type MailTraffic struct {
	Range  string             `json:"range"`
	Step   string             `json:"step"`
	Totals MailTrafficCounts  `json:"totals"`
	Series []MailTrafficPoint `json:"series"`
}

// MailTraffic reports the hourly mail counts of the last 24 hours or 7
// days (rng "24h" or "7d"; "" means 24h). Readable with access "read",
// only by admins who manage the whole server: the counts are the server's,
// across all domains.
func (s *Service) MailTraffic(ctx context.Context, a Actor, rng string) (MailTraffic, error) {
	if err := needAdminRead(a); err != nil {
		return MailTraffic{}, err
	}
	hours := 0
	switch rng {
	case "", TrafficRange24h:
		rng, hours = TrafficRange24h, 24
	case TrafficRange7d:
		hours = 7 * 24
	default:
		return MailTraffic{}, errorf(Invalid, "range must be 24h or 7d")
	}
	if s.mail == nil {
		return MailTraffic{}, coded(Conflict, "mail_service_down", "the mail service is not running")
	}
	src, ok := s.mail.(MailTrafficSource)
	if !ok {
		return MailTraffic{}, coded(Conflict, "no_traffic_counts", "this mail service does not count its mail")
	}
	sctx, cancel := context.WithTimeout(ctx, mailStatusTimeout)
	defer cancel()
	list, err := src.Traffic(sctx)
	if err != nil {
		return MailTraffic{}, coded(Unavailable, "mail_service_unreachable", "the mail service could not be reached")
	}
	last := s.now().UTC().Truncate(time.Hour)
	first := last.Add(-time.Duration(hours-1) * time.Hour)
	out := MailTraffic{Range: rng, Step: "1h", Series: make([]MailTrafficPoint, hours)}
	for i := range out.Series {
		out.Series[i].At = first.Add(time.Duration(i) * time.Hour)
	}
	for _, h := range list {
		at := h.At.UTC().Truncate(time.Hour)
		if at.Before(first) || at.After(last) {
			continue
		}
		i := int(at.Sub(first) / time.Hour)
		out.Series[i].add(h)
		out.Totals.add(h)
	}
	return out, nil
}

var _ MailTrafficSource = (*config.Client)(nil)
