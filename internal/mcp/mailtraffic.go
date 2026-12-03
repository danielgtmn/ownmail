package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// How much mail flowed: counts only, never addresses or content.

type mailTrafficInput struct {
	Range string `json:"range,omitempty" jsonschema:"24h (the default) or 7d"`
}

type mailTrafficCounts struct {
	Received   int64 `json:"received" jsonschema:"messages from other servers accepted, once per message"`
	Sent       int64 `json:"sent" jsonschema:"recipients delivered to other servers"`
	Rejected   int64 `json:"rejected" jsonschema:"recipients and messages turned away for good (unknown recipient, sender's DMARC policy, dangerous attachment, unreadable From, blocklisted sender)"`
	Junk       int64 `json:"junk" jsonschema:"received messages judged as junk (part of received)"`
	Bounced    int64 `json:"bounced" jsonschema:"recipients that could not be delivered and were given up on"`
	Greylisted int64 `json:"greylisted" jsonschema:"first attempts asked to come back later (greylisting); not part of rejected, most senders try again"`
	Submitted  int64 `json:"submitted" jsonschema:"messages sent by mailboxes from mail programs or the web"`
}

func trafficCountsOf(c control.MailTrafficCounts) mailTrafficCounts {
	return mailTrafficCounts{Received: c.Received, Sent: c.Sent, Rejected: c.Rejected, Junk: c.Junk,
		Bounced: c.Bounced, Greylisted: c.Greylisted, Submitted: c.Submitted}
}

type mailTrafficPoint struct {
	At string `json:"at" jsonschema:"start of the hour, RFC 3339 (UTC)"`
	mailTrafficCounts
}

type mailTrafficOutput struct {
	Range  string             `json:"range" jsonschema:"24h or 7d"`
	Step   string             `json:"step" jsonschema:"length of one point of the series (1h)"`
	Totals mailTrafficCounts  `json:"totals" jsonschema:"sums over the range"`
	Series []mailTrafficPoint `json:"series" jsonschema:"one point per hour, oldest first; the last is the current hour, still counting"`
}

func addMailTrafficTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "get_mail_traffic",
		Title: "Show how much mail flowed",
		Description: "Show how many messages the mail server received, sent, turned away, put in junk and bounced in the last " +
			"24 hours or 7 days, as totals and per hour. Only counts: no addresses, senders or content.",
		Annotations: annotations("Show how much mail flowed", true, false, true),
	}, func(ctx context.Context, c call, in mailTrafficInput) (mailTrafficOutput, error) {
		t, err := svc.MailTraffic(ctx, c.actor, in.Range)
		if err != nil {
			return mailTrafficOutput{}, err
		}
		out := mailTrafficOutput{Range: t.Range, Step: t.Step, Totals: trafficCountsOf(t.Totals), Series: make([]mailTrafficPoint, len(t.Series))}
		for i, p := range t.Series {
			out.Series[i] = mailTrafficPoint{At: p.At.UTC().Format(time.RFC3339), mailTrafficCounts: trafficCountsOf(p.MailTrafficCounts)}
		}
		return out, nil
	})
}
