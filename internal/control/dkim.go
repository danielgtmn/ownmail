package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/store"
)

// Changing a domain's DKIM key (#18). An admin starts it; OwnMail makes a
// new key that waits (store.DKIMPending): it is published to the mail
// service but does not sign, and the list of DNS records asks for its
// record. Once that record is visible at the domain's nameservers, the new
// key signs and the old one is retired (looked at every dkimCheckEvery in
// the background, and at once when an admin opens the records). The old
// key's record should stay dkimKeepOld longer, so mail signed before still
// verifies; the records list says so, and afterwards that it can go.

const (
	// dkimCheckEvery is how often the background loop looks for the
	// record of a waiting key.
	dkimCheckEvery = 5 * time.Minute
	// dkimKeepOld is how long the record of a retired key should stay.
	dkimKeepOld = 7 * 24 * time.Hour
)

// MailDomainKeyChange is a change of a domain's DKIM key that waits for
// its DNS record.
type MailDomainKeyChange struct {
	Selector  string    `json:"selector"`
	Record    string    `json:"record"`
	StartedAt time.Time `json:"started_at"`
}

// dkimChecks remembers when each domain's waiting key was last looked up.
type dkimChecks struct {
	mu   sync.Mutex
	last map[string]time.Time
}

// due tells whether the waiting key of domain should be looked up now,
// and marks it looked up.
func (c *dkimChecks) due(domain string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.last == nil {
		c.last = map[string]time.Time{}
	}
	if t, ok := c.last[domain]; ok && now.Sub(t) < dkimCheckEvery {
		return false
	}
	c.last[domain] = now
	return true
}

// dkimRecord is the TXT value of a key.
func dkimRecord(k store.DKIMKey) string { return "v=DKIM1; k=rsa; p=" + k.PublicKey }

// keyChangeView is the waiting key of keys, nil without one.
func keyChangeView(keys []store.DKIMKey) *MailDomainKeyChange {
	for _, k := range keys {
		if k.State == store.DKIMPending {
			return &MailDomainKeyChange{Selector: k.Selector, Record: dkimRecord(k), StartedAt: k.CreatedAt}
		}
	}
	return nil
}

// newSelector is a selector for a new key of a domain that has keys:
// "op" and today's date, with a letter added when that is taken.
func (s *Service) newSelector(keys []store.DKIMKey) string {
	base := "op" + s.now().UTC().Format("20060102")
	taken := func(sel string) bool {
		return slices.ContainsFunc(keys, func(k store.DKIMKey) bool { return k.Selector == sel })
	}
	if !taken(base) {
		return base
	}
	for c := 'b'; c <= 'z'; c++ {
		if sel := base + string(c); !taken(sel) {
			return sel
		}
	}
	return base + randomString(4)
}

// StartDKIMKeyChange makes a new DKIM key for a domain that waits for its
// DNS record and returns the domain. Only one change waits at a time.
func (s *Service) StartDKIMKeyChange(ctx context.Context, a Actor, domain string) (MailDomain, error) {
	md, err := s.visibleMailDomain(ctx, a, domain)
	if err != nil {
		return MailDomain{}, err
	}
	if err := needMailWrite(a); err != nil {
		return MailDomain{}, err
	}
	keys, err := s.store.DKIMKeys(ctx, md.Domain)
	if err != nil {
		return MailDomain{}, storeError(err)
	}
	if keyChangeView(keys) != nil {
		return MailDomain{}, coded(Conflict, "dkim_new_key_waiting", "a new key waits for its DNS record already; enter it, or cancel the change")
	}
	k, err := s.newDKIMKey()
	if err != nil {
		return MailDomain{}, err
	}
	k.Selector = s.newSelector(keys)
	if _, err := s.store.AddPendingDKIMKey(ctx, md.Domain, k); err != nil {
		return MailDomain{}, storeError(err)
	}
	s.record(ctx, a, "mail.domain.dkim-change", md.Domain, "new key "+k.Selector+" waits for its DNS record")
	if err := s.mailChanged(ctx, md.Domain); err != nil {
		return MailDomain{}, err
	}
	return s.MailDomainOf(ctx, a, md.Domain)
}

// CancelDKIMKeyChange drops the key that waits for its DNS record; the
// current key keeps signing.
func (s *Service) CancelDKIMKeyChange(ctx context.Context, a Actor, domain string) (MailDomain, error) {
	md, err := s.visibleMailDomain(ctx, a, domain)
	if err != nil {
		return MailDomain{}, err
	}
	if err := needMailWrite(a); err != nil {
		return MailDomain{}, err
	}
	removed, err := s.store.DeletePendingDKIMKey(ctx, md.Domain)
	if err != nil {
		return MailDomain{}, storeError(err)
	}
	if !removed {
		return MailDomain{}, coded(NotFound, "dkim_no_new_key", "no new key waits for {domain}", "domain", md.Domain)
	}
	s.record(ctx, a, "mail.domain.dkim-change-cancel", md.Domain, "")
	if err := s.mailChanged(ctx, md.Domain); err != nil {
		return MailDomain{}, err
	}
	return s.MailDomainOf(ctx, a, md.Domain)
}

// finishDKIMKeyChange makes the waiting key of domain sign once its
// record is visible, and reports whether it did. force skips the pause
// between lookups (an admin looks at the records).
func (s *Service) finishDKIMKeyChange(ctx context.Context, domain string, force bool) (bool, error) {
	keys, err := s.store.DKIMKeys(ctx, domain)
	if err != nil {
		return false, err
	}
	var next *store.DKIMKey
	for i := range keys {
		if keys[i].State == store.DKIMPending {
			next = &keys[i]
		}
	}
	if next == nil {
		return false, nil
	}
	if !s.dkimChecks.due(domain, s.now()) && !force {
		return false, nil
	}
	lctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	found, err := s.lookupRecord(lctx, mailRecordSpec{typ: "TXT", sub: next.Selector + "._domainkey"}, domain)
	cancel()
	if err != nil {
		return false, nil // looked up again later
	}
	if !slices.ContainsFunc(found, func(v string) bool { return dkimEqual(v, dkimRecord(*next)) }) {
		return false, nil
	}
	if err := s.store.ActivateDKIMKey(ctx, domain, next.Selector, s.now()); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil // cancelled meanwhile
		}
		return false, err
	}
	s.record(ctx, System, "mail.domain.dkim-switch", domain, fmt.Sprintf("key %s signs now; keep the record of the old key for %d days", next.Selector, int(dkimKeepOld.Hours()/24)))
	if err := s.mailChanged(ctx, domain); err != nil && ctx.Err() == nil {
		slog.Warn("mail server not in sync after a DKIM key change", "domain", domain, "err", err)
	}
	return true, nil
}

// finishDKIMKeyChanges looks for the records of waiting keys of every
// active domain (the background loop).
func (s *Service) finishDKIMKeyChanges(ctx context.Context) {
	domains, err := s.store.MailDomains(ctx)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("could not list the mail domains for DKIM key changes", "err", err)
		}
		return
	}
	for _, d := range domains {
		if !d.Active {
			continue
		}
		if _, err := s.finishDKIMKeyChange(ctx, d.Domain, false); err != nil && ctx.Err() == nil {
			slog.Warn("could not finish a DKIM key change", "domain", d.Domain, "err", err)
		}
	}
}
