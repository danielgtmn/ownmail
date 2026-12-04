package control

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ownlabs-dev/ownmail/internal/mail/config"
)

// checkMail adds the deliverability check's endpoints to fakeMail.
type checkMail struct {
	*fakeMail
	replies []config.CheckReply
	listed  []config.ListedResult
	asked   [][]string
	err     error
}

func (c *checkMail) CheckReplies(_ context.Context, domain string) ([]config.CheckReply, error) {
	var out []config.CheckReply
	for _, r := range c.replies {
		if r.Domain == domain {
			out = append(out, r)
		}
	}
	return out, c.err
}

func (c *checkMail) CheckListed(_ context.Context, addrs []string) ([]config.ListedResult, error) {
	c.asked = append(c.asked, addrs)
	return c.listed, c.err
}

func TestDeliverabilityCheck(t *testing.T) {
	w := newDomWorld(t)
	ctx := context.Background()
	cm := &checkMail{fakeMail: w.mail}
	w.svc.mail = cm

	got, err := w.svc.MailDeliverability(ctx, w.dom, domOne)
	if err != nil || got.State != CheckNone || got.Service != defaultCheckService {
		t.Fatalf("before: %+v %v", got, err)
	}
	// Read-only access and other domains are refused.
	if _, err := w.svc.StartDeliverabilityCheck(ctx, w.domReader, domOne); KindOf(err) != Forbidden {
		t.Fatalf("read-only: %v", err)
	}
	if _, err := w.svc.StartDeliverabilityCheck(ctx, w.dom, "rootsite.example.com"); KindOf(err) != NotFound {
		t.Fatalf("other domain: %v", err)
	}

	got, err = w.svc.StartDeliverabilityCheck(ctx, w.dom, domOne)
	if err != nil || got.State != CheckWaiting || got.SentTo != defaultCheckService {
		t.Fatalf("start: %+v %v", got, err)
	}
	if len(cm.sent) != 1 {
		t.Fatalf("sent %+v", cm.sent)
	}
	m := cm.sent[0]
	local, dom, _ := config.SplitAddress(m.From)
	token := config.CheckToken(local)
	if token == "" || dom != domOne || m.To != defaultCheckService || got.Sender != m.From || !strings.Contains(m.Text, domOne) {
		t.Fatalf("message %+v", m)
	}
	// Again right away: refused.
	if _, err := w.svc.StartDeliverabilityCheck(ctx, w.dom, domOne); KindOf(err) != Conflict {
		t.Fatalf("again: %v", err)
	}

	// An answer with another token (made up, or an older test) is not it.
	answer := func(tok string) config.CheckReply {
		return config.CheckReply{Token: tok, Domain: domOne, Received: w.now.Add(time.Minute), From: "check-auth@verifier.test",
			Checks: []config.CheckResult{{Name: "spf", Result: "pass"}, {Name: "dkim", Result: "pass"}, {Name: "dmarc", Result: "fail"}, {Name: "x-new", Result: "odd"}},
			Text:   "SPF check: pass"}
	}
	cm.replies = []config.CheckReply{answer(strings.Repeat("0", 32))}
	if got, _ := w.svc.MailDeliverability(ctx, w.dom, domOne); got.State != CheckWaiting {
		t.Fatalf("foreign answer taken: %+v", got)
	}
	w.now = w.now.Add(checkWait + time.Minute)
	if got, _ := w.svc.MailDeliverability(ctx, w.dom, domOne); got.State != CheckNoAnswer {
		t.Fatalf("no answer: %+v", got)
	}
	cm.replies = append(cm.replies, answer(token))
	got, err = w.svc.MailDeliverability(ctx, w.dom, domOne)
	if err != nil || got.State != CheckAnswered || got.Text == "" || !got.Answered.Equal(cm.replies[1].Received) {
		t.Fatalf("answered: %+v %v", got, err)
	}
	var states []string
	for _, r := range got.Results {
		states = append(states, r.Name+"="+r.State)
	}
	if strings.Join(states, " ") != "spf=ok dkim=ok dmarc=error x-new=unknown" {
		t.Fatal(states)
	}

	// Another checking service.
	if _, err := w.svc.UpdateSettings(ctx, admin, SettingsUpdate{MailCheckService: strp(" Check@Verifier.Example ")}); err != nil {
		t.Fatal(err)
	}
	if got, err := w.svc.StartDeliverabilityCheck(ctx, w.domToken, domOne); err != nil || got.SentTo != "check@verifier.example" {
		t.Fatalf("other service: %+v %v", got, err)
	}
	if v, _ := w.svc.Settings(ctx, admin); v.MailCheckServiceDefault || v.MailCheckService != "check@verifier.example" {
		t.Fatalf("settings %+v", v)
	}
	if _, err := w.svc.UpdateSettings(ctx, admin, SettingsUpdate{MailCheckService: strp("no address")}); KindOf(err) != Invalid {
		t.Fatalf("invalid service: %v", err)
	}
	if v, _ := w.svc.UpdateSettings(ctx, admin, SettingsUpdate{MailCheckService: strp("")}); !v.MailCheckServiceDefault || v.MailCheckService != defaultCheckService {
		t.Fatalf("back to default %+v", v)
	}

	// Deleting the domain forgets the check.
	if err := w.svc.DeleteMailDomain(ctx, admin, domOne, domOne); err != nil {
		t.Fatal(err)
	}
	if m, _ := w.svc.store.Settings(ctx); m[keyCheckPrefix+domOne] != "" {
		t.Fatal("check kept after deleting the domain")
	}
}

func TestHealthListed(t *testing.T) {
	w := newMailWorld(t)
	ctx := context.Background()
	cm := &checkMail{fakeMail: w.mail}
	w.svc.mail = cm
	pub := netip.MustParseAddr("93.184.215.14")
	w.svc.serverIPs = []netip.Addr{pub, netip.MustParseAddr("192.168.1.2")}

	cm.listed = []config.ListedResult{
		{Address: pub.String(), Zone: "zen.spamhaus.org", State: config.ListedNo},
		{Address: pub.String(), Zone: "bl.spamcop.net", State: config.ListedRefused},
	}
	c := w.svc.healthListed(ctx)
	if c.State != HealthOK || !strings.Contains(c.Detail, "not listed in zen.spamhaus.org.") || !strings.Contains(c.Detail, "bl.spamcop.net did not answer") {
		t.Fatalf("clean: %+v", c)
	}
	if len(cm.asked) != 1 || !slices.Equal(cm.asked[0], []string{pub.String()}) {
		t.Fatalf("asked %v", cm.asked)
	}
	// Reused for a while.
	w.svc.healthListed(ctx)
	if len(cm.asked) != 1 {
		t.Fatal("not cached")
	}
	w.now = w.now.Add(listedTTL + time.Second)
	cm.listed = []config.ListedResult{{Address: pub.String(), Zone: "zen.spamhaus.org", State: config.ListedYes, Codes: []string{"127.0.0.11"}}}
	c = w.svc.healthListed(ctx)
	if c.State != HealthError || !strings.Contains(c.Detail, "hosting provider") || len(c.Found) != 1 {
		t.Fatalf("listed: %+v", c)
	}
	// Through a relay, the address does not matter for mail out.
	w.svc.settingsMu.Lock()
	w.svc.settings.relay = &relaySettings{Host: "relay.example.net", Port: 465}
	w.svc.settingsMu.Unlock()
	if c := w.svc.healthListed(ctx); c.State != HealthOK || !strings.Contains(c.Detail, "relay") {
		t.Fatalf("relay: %+v", c)
	}
	w.svc.serverIPs = []netip.Addr{netip.MustParseAddr("192.168.1.2")}
	if c := w.svc.healthListed(ctx); c.State != HealthUnknown {
		t.Fatalf("private only: %+v", c)
	}
}

// TestNoticeListed: a server address on a blocklist is mailed to the
// admins of the whole server, and the notice ends once it is removed.
func TestNoticeListed(t *testing.T) {
	w := newNoticeWorld(t)
	cm := &checkMail{fakeMail: w.mail}
	w.svc.mail = cm
	pub := netip.MustParseAddr("93.184.215.14")
	w.svc.serverIPs = []netip.Addr{pub}
	cm.listed = []config.ListedResult{{Address: pub.String(), Zone: "bl.spamcop.net", State: config.ListedYes, Codes: []string{"127.0.0.2"}}}
	got := w.round()
	if len(got) == 0 || !strings.Contains(got[0].Subject, "is on a blocklist") || !strings.Contains(got[0].Text, "bl.spamcop.net") {
		t.Fatalf("mailed %+v", got)
	}
	if slices.ContainsFunc(got, func(m config.OutgoingMail) bool { return m.To == "dom@example.org" }) {
		t.Fatal("a domain admin got the notice")
	}
	if r := w.reported(); !slices.Contains(r, "listed:"+pub.String()) {
		t.Fatalf("reported %v", r)
	}
	// No list answers: the notice stays.
	w.now = w.now.Add(listedTTL + time.Minute)
	cm.listed = []config.ListedResult{{Address: pub.String(), Zone: "bl.spamcop.net", State: config.ListedRefused}}
	w.round()
	if r := w.reported(); !slices.Contains(r, "listed:"+pub.String()) {
		t.Fatalf("dropped without an answer: %v", r)
	}
	w.now = w.now.Add(listedTTL + time.Minute)
	cm.listed = []config.ListedResult{{Address: pub.String(), Zone: "bl.spamcop.net", State: config.ListedNo}}
	w.round()
	if r := w.reported(); slices.Contains(r, "listed:"+pub.String()) {
		t.Fatalf("kept after removal: %v", r)
	}
}
