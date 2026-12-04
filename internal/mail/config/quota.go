package config

// A mailbox is nearly full at NearlyFullPercent of its quota. It is told
// once by mail (internal/mail/server, quotawarn.go) and told again only
// after it had room again, below RoomAgainPercent: the gap keeps a mailbox
// that hovers around the mark (one message in, one deleted) from being
// told over and over.
const (
	NearlyFullPercent = 90
	RoomAgainPercent  = 85
)

// NearlyFull tells whether a mailbox storing used bytes of its quota is
// nearly full. Without a quota (0) a mailbox is never full.
func NearlyFull(used, quota int64) bool {
	return quota > 0 && atPercent(used, quota, NearlyFullPercent)
}

// RoomAgain tells whether a mailbox told it is nearly full has room again,
// so it is told the next time it gets there. Without a quota it always
// has.
func RoomAgain(used, quota int64) bool {
	return quota <= 0 || !atPercent(used, quota, RoomAgainPercent)
}

// atPercent tells whether used is at least pct percent of quota, without
// overflowing for quotas near the int64 limit.
func atPercent(used, quota int64, pct int64) bool {
	if used >= quota {
		return true
	}
	// used < quota here, so quota-used does not overflow.
	return quota-used <= quota/100*(100-pct)+quota%100*(100-pct)/100
}
