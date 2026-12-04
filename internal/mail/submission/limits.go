package submission

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
	"github.com/ownlabs-dev/ownmail/internal/mail/directory"
	"github.com/ownlabs-dev/ownmail/internal/mail/storage"
)

// Abuse rules (docs/Architecture.md, "Limits and abuse").
const (
	// HitsToBlock hourly limit hits within HitWindow block a mailbox. At
	// most one hit is counted per hour, so a client retrying a refused
	// message counts once.
	HitsToBlock = 3
	HitWindow   = 24 * time.Hour
	// More than MaxNetworks different networks (IPv4 /24, IPv6 /64) with a
	// successful sign-in within NetworkWindow block a mailbox.
	MaxNetworks   = 10
	NetworkWindow = time.Hour
	// SendLogRetention: older send log entries are no longer looked at.
	SendLogRetention = 48 * time.Hour
)

// InServerFactor: the limits for all messages a mailbox sends, those to
// mailboxes on this server included, are this many times its own limits.
// Chat programs that work over e-mail (Delta Chat) send a message for
// every chat message, reaction and sync between a person's devices; most
// of it stays on the server and must not end in a block.
const InServerFactor = 10

// Limiter applies the send limits and blocks mailboxes. Counting:
//
//   - One accepted message counts 1, whatever its number of recipients
//     (the recipients per message are bounded separately by
//     config.Limits.MaxRecipients).
//   - Every message counts against the in-server limits (InServerFactor
//     times the mailbox's hourly and daily limits). Reaching them refuses
//     the message for now, but never counts towards a block.
//   - A message with at least one recipient outside this server also
//     counts against the mailbox's hourly and daily limits and the
//     domain's hourly limit. Reaching the mailbox's hourly limit counts
//     towards a block (HitsToBlock).
//   - The windows slide (the last 60 minutes, the last 24 hours) and are
//     kept in mail.db, so a restart does not reset them.
//   - The domain of the signed-in mailbox counts, not the domain of the
//     From address.
//
// It is shared by both submission ports.
type Limiter struct {
	store *storage.Store
	now   func() time.Time
	event func(config.Event)
	log   *slog.Logger
}

// NewLimiter returns a Limiter. now may be nil (time.Now); event records
// events for the panel.
func NewLimiter(store *storage.Store, now func() time.Time, event func(config.Event), log *slog.Logger) *Limiter {
	if now == nil {
		now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	if event == nil {
		event = func(config.Event) {}
	}
	return &Limiter{store: store, now: now, event: event, log: log}
}

// Kinds of limit; the values are stored in KeyNotices, keep them.
const (
	limitHour = iota
	limitDay
	limitDomain
	limitAllHour
	limitAllDay
)

// limit is one limit a message counts against, and whose it is.
type limit struct {
	storage.SendLimit
	which int
	box   config.Mailbox
	dom   string
}

// limits returns the limits a message of the boxes counts against: those
// for mail leaving the server first when outside, then those for all mail.
func (l *Limiter) limits(dir *directory.Directory, outside bool, now time.Time, boxes []config.Mailbox) []limit {
	var all []limit
	for _, box := range boxes {
		perHour := box.SendPerHour
		if perHour <= 0 {
			perHour = config.DefaultSendPerHour
		}
		perDay := box.SendPerDay
		if perDay <= 0 {
			perDay = config.DefaultSendPerDay
		}
		_, dom, _ := config.SplitAddress(box.Address)
		add := func(which int, key string, window time.Duration, max int) {
			all = append(all, limit{storage.SendLimit{Key: key, Since: now.Add(-window), Max: max}, which, box, dom})
		}
		if outside {
			domHour := config.DefaultDomainSendPerHour
			if d, ok := dir.Domain(dom); ok && d.SendPerHour > 0 {
				domHour = d.SendPerHour
			}
			add(limitHour, storage.KeySends+box.StorageID, time.Hour, perHour)
			add(limitDay, storage.KeySends+box.StorageID, 24*time.Hour, perDay)
			add(limitDomain, storage.KeyDomainSends+dom, time.Hour, domHour)
		}
		add(limitAllHour, storage.KeyAllSends+box.StorageID, time.Hour, perHour*InServerFactor)
		add(limitAllDay, storage.KeyAllSends+box.StorageID, 24*time.Hour, perDay*InServerFactor)
	}
	return all
}

// Check refuses when a limit is already reached, without counting, so a
// client learns early: at MAIL FROM for the in-server limits (outside
// false), at the first recipient outside this server for all of them. The
// limits of every box count: the signed-in mailbox and those it sends for
// (shared mailboxes).
func (l *Limiter) Check(ctx context.Context, dir *directory.Directory, outside bool, boxes ...config.Mailbox) error {
	now := l.now()
	for _, lim := range l.limits(dir, outside, now, boxes) {
		n, err := l.store.CountMarks(ctx, lim.Key, lim.Since)
		if err != nil {
			l.log.Error("submission: count sends", "err", err)
			return errLocal
		}
		if n >= lim.Max {
			l.refused(ctx, lim.box, lim.dom, lim.which, lim.Max, now)
			return errRateLimited
		}
	}
	return nil
}

// Reserve counts one message against the limits of every box (all or
// nothing; a domain counts once), or refuses it when a limit is reached.
// outside: the message has a recipient outside this server.
func (l *Limiter) Reserve(ctx context.Context, dir *directory.Directory, outside bool, boxes ...config.Mailbox) error {
	now := l.now()
	limits := l.limits(dir, outside, now, boxes)
	all := make([]storage.SendLimit, len(limits))
	for i, lim := range limits {
		all[i] = lim.SendLimit
	}
	i, err := l.store.ReserveSend(ctx, all, now)
	if err != nil {
		l.log.Error("submission: count sends", "err", err)
		return errLocal
	}
	if i >= 0 {
		l.refused(ctx, limits[i].box, limits[i].dom, limits[i].which, limits[i].Max, now)
		return errRateLimited
	}
	return nil
}

// ErrBlocked: the mailbox is blocked from sending.
var ErrBlocked error = errBlocked

// ReserveInternal counts one change that delivers into calendars of the
// organisation (G5b) against the in-server limits of every box (the
// mailbox that made the change and the calendar's owner), as Reserve does
// for a message that stays on the server. It refuses when any of the boxes
// is blocked from sending.
func (l *Limiter) ReserveInternal(ctx context.Context, dir *directory.Directory, boxes ...config.Mailbox) error {
	for _, box := range boxes {
		b, err := l.store.Blocked(ctx, box.StorageID)
		if err != nil {
			l.log.Error("submission: block state", "err", err)
			return errLocal
		}
		if b.Blocked {
			return errBlocked
		}
	}
	return l.Reserve(ctx, dir, false, boxes...)
}

func (l *Limiter) refused(ctx context.Context, box config.Mailbox, dom string, which, max int, now time.Time) {
	var detail string
	switch which {
	case limitHour:
		detail = fmt.Sprintf("reached its limit of %d messages per hour", max)
	case limitDay:
		detail = fmt.Sprintf("reached its limit of %d messages per day", max)
	case limitDomain:
		detail = fmt.Sprintf("was refused: the domain %s reached its limit of %d messages per hour", dom, max)
	case limitAllHour:
		detail = fmt.Sprintf("reached its limit of %d messages per hour, messages within this server included", max)
	case limitAllDay:
		detail = fmt.Sprintf("reached its limit of %d messages per day, messages within this server included", max)
	}
	added, _, err := l.store.MarkOnce(ctx, storage.KeyNotices+box.StorageID, fmt.Sprint(which), now.Add(-time.Hour), now)
	if err != nil {
		l.log.Error("submission: record limit", "err", err)
		return
	}
	if !added {
		return
	}
	l.log.Warn("submission: send limit reached", "storage_id", box.StorageID, "limit", which)
	l.event(config.Event{Kind: config.EventSendLimit, StorageID: box.StorageID, Address: box.Address,
		Detail: box.Address + " " + detail})
	if which != limitHour {
		return
	}
	// One hit per hour (the notice above is deduped the same way).
	if _, _, err := l.store.MarkOnce(ctx, storage.KeyHourlyHits+box.StorageID, "", now.Add(-time.Hour), now); err != nil {
		l.log.Error("submission: record limit hit", "err", err)
		return
	}
	hits, err := l.store.CountMarks(ctx, storage.KeyHourlyHits+box.StorageID, now.Add(-HitWindow))
	if err != nil {
		l.log.Error("submission: count limit hits", "err", err)
		return
	}
	if hits >= HitsToBlock {
		l.block(ctx, box, fmt.Sprintf("reached the hourly sending limit %d times within 24 hours", hits))
	}
}

// SignedIn records the network of a successful sign-in and blocks the
// mailbox when it signed in from too many networks within an hour.
func (l *Limiter) SignedIn(ctx context.Context, box config.Mailbox, ip netip.Addr) {
	if !ip.IsValid() {
		return
	}
	now := l.now()
	_, n, err := l.store.MarkOnce(ctx, storage.KeyNetworks+box.StorageID, network(ip), now.Add(-NetworkWindow), now)
	if err != nil {
		l.log.Error("submission: record sign-in network", "err", err)
		return
	}
	if n > MaxNetworks {
		l.block(ctx, box, fmt.Sprintf("signed in from %d different networks within an hour", n))
	}
}

// network is the unit sign-ins are counted in: /24 for IPv4, /64 for IPv6
// (one customer or phone network usually has at least that).
func network(ip netip.Addr) string {
	ip = ip.Unmap()
	bits := 24
	if ip.Is6() {
		bits = 64
	}
	p, err := ip.Prefix(bits)
	if err != nil {
		return ip.String()
	}
	return p.String()
}

func (l *Limiter) block(ctx context.Context, box config.Mailbox, reason string) {
	b, err := l.store.Blocked(ctx, box.StorageID)
	if err != nil {
		l.log.Error("submission: block state", "err", err)
		return
	}
	if b.Blocked {
		return
	}
	if err := l.store.SetBlocked(ctx, box.StorageID, reason); err != nil {
		l.log.Error("submission: block mailbox", "err", err)
		return
	}
	l.log.Warn("submission: mailbox blocked from sending", "storage_id", box.StorageID, "reason", reason)
	l.event(config.Event{Kind: config.EventBlocked, StorageID: box.StorageID, Address: box.Address,
		Detail: "sending was blocked for " + box.Address + ": it " + reason + "; receiving goes on"})
}

// Prune drops send log entries no rule looks at any more.
func (l *Limiter) Prune(ctx context.Context) error {
	return l.store.PruneSendLog(ctx, l.now().Add(-SendLogRetention))
}
