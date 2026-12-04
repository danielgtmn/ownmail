package control

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// Deliverability check (#20): how mail from a domain is received elsewhere.
//
// A test message goes from ownmail-check-<token>@<domain> (signed like any
// mail of the domain, envelope sender the same address) to a checking
// service that answers automatically, by default Port25's verifier. The
// mail service keeps answers to such addresses (config.CheckReply); the
// answer whose token was sent last for the domain is the result. Tokens
// are random, so an answer cannot be made up by anyone who did not see the
// test message. The last check per domain is kept in the settings table
// (keyCheckPrefix + domain).
//
// Besides, the health page looks the server's public addresses up in the
// blocklists receivers commonly use (HealthListed).

const (
	keyCheckService = "mail_check_service"
	// keyCheckPrefix + domain holds the last check (lastCheck as JSON).
	keyCheckPrefix = "mail_check:"
	// defaultCheckService answers with SPF, DKIM, DMARC and more.
	defaultCheckService = "check-auth@verifier.port25.com"
	// checkWait is how long an answer is waited for.
	checkWait = 15 * time.Minute
	// checkAgainAfter is how soon a domain's check can be started again.
	checkAgainAfter = time.Minute
)

// States of MailDeliverability.
const (
	CheckNone     = "none"
	CheckWaiting  = "waiting"
	CheckAnswered = "answered"
	CheckNoAnswer = "no_answer"
)

// lastCheck is the last check of a domain, as stored.
type lastCheck struct {
	Token   string    `json:"token"`
	Started time.Time `json:"started"`
	Service string    `json:"service"`
}

// MailCheckReplySource is the part of the mail service's admin socket that
// returns answers to test messages; *config.Client satisfies it.
type MailCheckReplySource interface {
	CheckReplies(ctx context.Context, domain string) ([]config.CheckReply, error)
}

// MailDeliverability is the last deliverability check of a domain.
type MailDeliverability struct {
	Domain string `json:"domain"`
	// Service is the checking service the next test goes to.
	Service string `json:"service"`
	State   string `json:"state"`
	// Sender is the address the last test came from; SentTo where it went.
	Sender   string    `json:"sender,omitempty"`
	SentTo   string    `json:"sent_to,omitempty"`
	Started  time.Time `json:"started,omitzero"`
	Answered time.Time `json:"answered,omitzero"`
	// Results are what the answer lists; Text the answer itself.
	Results []MailCheckResult `json:"results"`
	Text    string            `json:"text,omitempty"`
}

// MailCheckResult is one result of an answer.
type MailCheckResult struct {
	// Name is the check as the service names it, lowercase ("spf",
	// "dkim", "dmarc", "iprev", "spamassassin", ...); Result its result
	// ("pass", "fail", "ham", ...).
	Name   string `json:"name"`
	Result string `json:"result"`
	// State is HealthOK, HealthWarning or HealthError; HealthUnknown for
	// a check OwnMail does not know.
	State string `json:"state"`
}

// checkResultState judges a result.
func checkResultState(name, result string) string {
	switch name {
	case "spf", "dkim", "dmarc":
		switch result {
		case "pass":
			return HealthOK
		case "none", "neutral":
			return HealthWarning
		}
		return HealthError
	case "spamassassin":
		switch result {
		case "ham":
			return HealthOK
		case "spam":
			return HealthError
		}
	case "iprev", "helo", "rdns":
		if result == "pass" {
			return HealthOK
		}
		return HealthWarning
	}
	if result == "pass" {
		return HealthOK
	}
	return HealthUnknown
}

func checkService(st settingsState) string {
	if st.checkService != "" {
		return st.checkService
	}
	return defaultCheckService
}

func updateCheckService(u SettingsUpdate, cur settingsState, next *settingsState, values map[string]string, changed *[]string) error {
	if u.MailCheckService == nil {
		return nil
	}
	e := strings.ToLower(strings.TrimSpace(*u.MailCheckService))
	if e == defaultCheckService {
		e = ""
	}
	if e != "" && !config.ValidAddress(e) {
		return coded(Invalid, "address_invalid", `"{address}" is not a valid e-mail address`, "address", strings.TrimSpace(*u.MailCheckService))
	}
	if e == cur.checkService {
		return nil
	}
	next.checkService, values[keyCheckService] = e, e
	if e == "" {
		*changed = append(*changed, "test messages go to the default checking service again")
	} else {
		*changed = append(*changed, "test messages go to "+e)
	}
	return nil
}

// deliverabilityState serializes starting checks.
type deliverabilityState struct {
	mu sync.Mutex
}

// MailDeliverability returns the last deliverability check of a domain.
// Readable like the domain.
func (s *Service) MailDeliverability(ctx context.Context, a Actor, domain string) (MailDeliverability, error) {
	md, err := s.visibleMailDomain(ctx, a, domain)
	if err != nil {
		return MailDeliverability{}, err
	}
	return s.deliverability(ctx, md.Domain)
}

func (s *Service) lastCheck(ctx context.Context, domain string) (lastCheck, error) {
	m, err := s.store.Settings(ctx)
	if err != nil {
		return lastCheck{}, newError(Internal, err)
	}
	var lc lastCheck
	if v := m[keyCheckPrefix+domain]; v != "" {
		if err := json.Unmarshal([]byte(v), &lc); err != nil {
			slog.Warn("ignoring the stored deliverability check", "domain", domain, "err", err)
			return lastCheck{}, nil
		}
	}
	return lc, nil
}

func (s *Service) deliverability(ctx context.Context, domain string) (MailDeliverability, error) {
	out := MailDeliverability{Domain: domain, Service: checkService(s.state()), State: CheckNone, Results: []MailCheckResult{}}
	lc, err := s.lastCheck(ctx, domain)
	if err != nil || lc.Token == "" {
		return out, err
	}
	out.Sender = config.CheckReplyPrefix + lc.Token + "@" + domain
	out.SentTo, out.Started, out.State = lc.Service, lc.Started, CheckWaiting
	if s.mail == nil {
		return MailDeliverability{}, coded(Conflict, "mail_service_down", "the mail service is not running")
	}
	src, ok := s.mail.(MailCheckReplySource)
	if !ok {
		return MailDeliverability{}, coded(Conflict, "no_check_answers", "this mail service does not keep answers of checking services")
	}
	sctx, cancel := context.WithTimeout(ctx, mailStatusTimeout)
	defer cancel()
	list, err := src.CheckReplies(sctx, domain)
	if err != nil {
		return MailDeliverability{}, coded(Unavailable, "mail_service_unreachable", "the mail service could not be reached")
	}
	i := slices.IndexFunc(list, func(r config.CheckReply) bool { return r.Token == lc.Token })
	if i < 0 {
		if s.now().Sub(lc.Started) > checkWait {
			out.State = CheckNoAnswer
		}
		return out, nil
	}
	r := list[i]
	out.State, out.Answered, out.Text = CheckAnswered, r.Received, r.Text
	for _, c := range r.Checks {
		out.Results = append(out.Results, MailCheckResult{Name: c.Name, Result: c.Result, State: checkResultState(c.Name, c.Result)})
	}
	return out, nil
}

// StartDeliverabilityCheck sends a test message from the domain to the
// checking service. Domain admins may for their domains; not with
// read-only access.
func (s *Service) StartDeliverabilityCheck(ctx context.Context, a Actor, domain string) (MailDeliverability, error) {
	md, err := s.visibleMailDomain(ctx, a, domain)
	if err != nil {
		return MailDeliverability{}, err
	}
	if err := needMailWrite(a); err != nil {
		return MailDeliverability{}, err
	}
	if !md.Active {
		return MailDeliverability{}, coded(Conflict, "domain_not_active", "{domain} does not receive mail here yet; activate it first", "domain", md.Domain)
	}
	if s.mail == nil {
		return MailDeliverability{}, coded(Conflict, "mail_service_down", "the mail service is not running")
	}
	sender, ok := s.mail.(MailSender)
	if !ok {
		return MailDeliverability{}, coded(Conflict, "no_test_messages", "this mail service cannot send test messages")
	}
	if _, ok := s.mail.(MailCheckReplySource); !ok {
		return MailDeliverability{}, coded(Conflict, "no_check_answers", "this mail service does not keep answers of checking services")
	}
	s.checks.mu.Lock()
	defer s.checks.mu.Unlock()
	prev, err := s.lastCheck(ctx, md.Domain)
	if err != nil {
		return MailDeliverability{}, err
	}
	now := s.now()
	if prev.Token != "" && now.Sub(prev.Started) < checkAgainAfter && !now.Before(prev.Started) {
		return MailDeliverability{}, coded(Conflict, "test_message_recent", "a test message was sent a moment ago; wait for its answer")
	}
	b := make([]byte, config.CheckTokenLen/2)
	rand.Read(b)
	lc := lastCheck{Token: hex.EncodeToString(b), Started: now.UTC(), Service: checkService(s.state())}
	from := config.CheckReplyPrefix + lc.Token + "@" + md.Domain
	host := s.MailHost()
	m := config.OutgoingMail{From: from, FromName: "OwnMail", To: lc.Service,
		Subject: "Deliverability check for " + md.Domain,
		Text: "This message tests how mail from " + md.Domain + " is received by other servers.\n\n" +
			"An admin of the mail server " + host + " sent it to a checking service, which answers automatically. " +
			"The answer goes back to the mail server and is shown there.\n"}
	sctx, cancel := context.WithTimeout(ctx, mailTimeout)
	err = sender.Send(sctx, m)
	cancel()
	if err != nil {
		return MailDeliverability{}, errorf(Unavailable, "the test message could not be sent: %s", sendErrorText(err))
	}
	v, err := json.Marshal(lc)
	if err != nil {
		return MailDeliverability{}, newError(Internal, err)
	}
	if err := s.store.PutSettings(ctx, map[string]string{keyCheckPrefix + md.Domain: string(v)}); err != nil {
		return MailDeliverability{}, newError(Internal, err)
	}
	s.record(ctx, a, "mail.domain.check", md.Domain, "test message sent to "+lc.Service)
	return s.deliverability(ctx, md.Domain)
}

// sendErrorText is the reason the mail service gave, without anything
// that is not meant for people.
func sendErrorText(err error) string {
	var se *config.Error
	if errors.As(err, &se) && se.Status == http.StatusBadRequest && se.Msg != "" {
		return se.Msg
	}
	return "the mail service did not accept it"
}

// forgetDeliverability drops the last check of a deleted domain.
func (s *Service) forgetDeliverability(ctx context.Context, domain string) {
	if err := s.store.PutSettings(ctx, map[string]string{keyCheckPrefix + domain: ""}); err != nil {
		slog.Warn("could not drop the deliverability check of a deleted domain", "domain", domain, "err", err)
	}
}

// ---- the server's addresses in blocklists ----

// ListedChecker is the part of the mail service's admin socket that looks
// the server's addresses up in blocklists; *config.Client satisfies it.
type ListedChecker interface {
	CheckListed(ctx context.Context, addresses []string) ([]config.ListedResult, error)
}

const (
	// listedTTL is how long a blocklist lookup is reused (lists change
	// slowly, and they limit queries); a failed one for listedErrorTTL.
	listedTTL      = 30 * time.Minute
	listedErrorTTL = time.Minute
	listedTimeout  = 8 * time.Second
)

// listedCache keeps the last lookup.
type listedCache struct {
	mu   sync.Mutex
	key  string
	list []config.ListedResult
	err  error
	at   time.Time
}

// listed looks the server's addresses up, from the cache when it is fresh.
func (s *Service) listed(ctx context.Context, addrs []string) ([]config.ListedResult, error) {
	c := &s.listedCache
	c.mu.Lock()
	defer c.mu.Unlock()
	key := strings.Join(addrs, ",")
	now := s.now()
	ttl := listedTTL
	if c.err != nil {
		ttl = listedErrorTTL
	}
	if c.key == key && !c.at.IsZero() && now.Sub(c.at) < ttl && !now.Before(c.at) {
		return c.list, c.err
	}
	lc, ok := s.mail.(ListedChecker)
	if !ok {
		return nil, coded(Conflict, "no_blocklist_lookup", "this mail service cannot look up blocklists")
	}
	sctx, cancel := context.WithTimeout(ctx, listedTimeout)
	list, err := lc.CheckListed(sctx, addrs)
	cancel()
	if err != nil && ctx.Err() != nil {
		return nil, err // the request gave up; do not keep that
	}
	c.key, c.list, c.err, c.at = key, list, err, now
	return list, err
}

// listedAddresses are the server's public addresses to look up.
func (s *Service) listedAddresses() []string {
	var out []string
	for _, ip := range s.effectiveServerIPs() {
		if ip = ip.Unmap(); isPublicUnicast(ip) {
			out = append(out, ip.String())
		}
	}
	return out[:min(len(out), config.MaxListedAddresses)]
}

// pblCodes are Spamhaus answers for addresses not meant to send mail.
var pblCodes = []string{"127.0.0.10", "127.0.0.11"}

func (s *Service) healthListed(ctx context.Context) MailHealthCheck {
	if s.mail == nil {
		return check("", HealthUnknown, noService)
	}
	addrs := s.listedAddresses()
	switch {
	case len(addrs) == 0 && len(s.effectiveServerIPs()) == 0:
		return check("", HealthUnknown, say("listed_addresses_unset", "The server's public addresses are not set, so they cannot be looked up in blocklists. Enter them in the settings."))
	case len(addrs) == 0:
		return check("", HealthUnknown, say("listed_private", "The server's addresses are not public ones, so blocklists have nothing to say about them."))
	}
	list, err := s.listed(ctx, addrs)
	if err != nil {
		return check("", HealthUnknown, say("listed_lookup_failed", "The mail service could not look the server's addresses up in blocklists; try again in a moment."))
	}
	c := check("", HealthOK, text{})
	var zones, listed, unanswered []string
	pbl := false
	for _, r := range list {
		if !slices.Contains(zones, r.Zone) {
			zones = append(zones, r.Zone)
		}
		switch r.State {
		case config.ListedYes:
			c.Found = append(c.Found, fmt.Sprintf("%s: listed in %s (%s)", r.Address, r.Zone, strings.Join(r.Codes, ", ")))
			listed = append(listed, r.Address+" in "+r.Zone)
			pbl = pbl || slices.ContainsFunc(r.Codes, func(code string) bool { return slices.Contains(pblCodes, code) })
		case config.ListedRefused, config.ListedUnknown:
			if !slices.Contains(unanswered, r.Zone) {
				unanswered = append(unanswered, r.Zone)
			}
		}
	}
	c.Expected = zones
	relay := s.state().relay != nil
	switch {
	case len(listed) > 0 && relay:
		c.setDetail(say("listed_relay", "The server's address is listed: {listings}. Mail to other servers goes through the relay, so receivers do not see this address.", "listings", strings.Join(listed, "; ")))
	case len(listed) > 0:
		c.State = HealthError
		c.setDetail(say("listed", "The server's address is listed: {listings}. Many receivers refuse mail from listed addresses. The website of each list tells why an address is listed and how to have it removed.", "listings", strings.Join(listed, "; ")))
		if pbl {
			c.setDetail(c.detail().also(say("listed_pbl", "Spamhaus lists the address as one its provider does not mean to send mail from: ask your hosting provider, or remove it from that list on the Spamhaus website.")))
		}
	case len(unanswered) == len(zones):
		c.State = HealthUnknown
		c.setDetail(say("listed_unanswered", "The blocklists did not answer this server's queries; try again later."))
	default:
		answered := slices.DeleteFunc(slices.Clone(zones), func(z string) bool { return slices.Contains(unanswered, z) })
		c.setDetail(say("listed_none", "The server's addresses are not listed in {lists}.", "lists", strings.Join(answered, ", ")))
		if len(unanswered) > 0 {
			c.setDetail(c.detail().also(say("listed_some_unanswered", "{lists} did not answer this server's queries.", "lists", strings.Join(unanswered, ", "))))
		}
	}
	return c
}

// listedProblem: server addresses listed in a blocklist, one notice per
// address, for the admins of the whole server. Not while mail goes
// through a relay: receivers do not see the addresses then. ok is false
// when the lists could not be asked.
func (s *Service) listedProblem(ctx context.Context) (list []notice, ok bool) {
	if s.state().relay != nil {
		return nil, true
	}
	addrs := s.listedAddresses()
	if len(addrs) == 0 {
		return nil, true
	}
	results, err := s.listed(ctx, addrs)
	if err != nil {
		return nil, false
	}
	zones := map[string][]string{}
	var order []string
	answered := false
	for _, r := range results {
		switch r.State {
		case config.ListedYes:
			if zones[r.Address] == nil {
				order = append(order, r.Address)
			}
			zones[r.Address] = append(zones[r.Address], r.Zone)
			answered = true
		case config.ListedNo:
			answered = true
		}
	}
	if !answered {
		// No list answered: a notice already sent is not over.
		return nil, false
	}
	for _, a := range order {
		list = append(list, notice{id: noticeListed + ":" + a,
			title: "The server's address " + a + " is on a blocklist",
			text: "The address " + a + " is listed in " + strings.Join(zones[a], ", ") + ". Many receivers refuse mail from listed addresses. " +
				"The website of each list tells why an address is listed and how to have it removed; the status page shows what the lists answered.",
			page: "#/status"})
	}
	return list, true
}

var (
	_ MailCheckReplySource = (*config.Client)(nil)
	_ ListedChecker        = (*config.Client)(nil)
)
