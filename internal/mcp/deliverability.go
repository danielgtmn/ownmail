package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// The deliverability check: a test message to a checking service that
// answers with how the message was received.

type deliverabilityInput struct {
	Domain string `json:"domain" jsonschema:"the mail domain"`
}

type deliverabilityResult struct {
	Name   string `json:"name" jsonschema:"the check as the service names it: spf, dkim, dmarc, iprev, spamassassin and the like"`
	Result string `json:"result" jsonschema:"its result as the service gives it, e.g. pass, fail, ham"`
	State  string `json:"state" jsonschema:"ok, warning, error, or unknown for a check OwnMail does not judge"`
}

type deliverabilityOutput struct {
	Domain   string                 `json:"domain"`
	Service  string                 `json:"service" jsonschema:"the checking service the next test message goes to"`
	State    string                 `json:"state" jsonschema:"none (never checked), waiting (for the answer), answered, or no_answer (none came within 15 minutes)"`
	Sender   string                 `json:"sender,omitempty" jsonschema:"the address the last test message came from"`
	SentTo   string                 `json:"sent_to,omitempty" jsonschema:"where the last test message went"`
	Started  string                 `json:"started,omitempty" jsonschema:"when it was sent, RFC 3339"`
	Answered string                 `json:"answered,omitempty" jsonschema:"when the answer came, RFC 3339"`
	Results  []deliverabilityResult `json:"results" jsonschema:"what the answer says, in its order"`
	Text     string                 `json:"text,omitempty" jsonschema:"the answer itself, with details on every check"`
}

func deliverabilityOf(v control.MailDeliverability) deliverabilityOutput {
	out := deliverabilityOutput{Domain: v.Domain, Service: v.Service, State: v.State, Sender: v.Sender, SentTo: v.SentTo,
		Results: make([]deliverabilityResult, len(v.Results)), Text: v.Text}
	for i, r := range v.Results {
		out.Results[i] = deliverabilityResult{Name: r.Name, Result: r.Result, State: r.State}
	}
	if !v.Started.IsZero() {
		out.Started = v.Started.UTC().Format(time.RFC3339)
	}
	if !v.Answered.IsZero() {
		out.Answered = v.Answered.UTC().Format(time.RFC3339)
	}
	return out
}

func addDeliverabilityTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "check_deliverability",
		Title: "Check how mail from a domain is received",
		Description: "Send a test message from the domain to a checking service, which answers automatically with whether " +
			"other servers can tell the domain's mail is genuine (SPF, DKIM, DMARC) and whether it looks like spam. " +
			"The answer usually comes within a few minutes; read it with get_deliverability_check.",
		Annotations: annotations("Check how mail from a domain is received", false, false, false),
	}, func(ctx context.Context, c call, in deliverabilityInput) (deliverabilityOutput, error) {
		v, err := svc.StartDeliverabilityCheck(ctx, c.actor, in.Domain)
		return deliverabilityOf(v), err
	})

	add(s, &sdk.Tool{
		Name:        "get_deliverability_check",
		Title:       "Show the last deliverability check",
		Description: "Show the result of the domain's last deliverability check (check_deliverability): what the checking service answered.",
		Annotations: annotations("Show the last deliverability check", true, false, true),
	}, func(ctx context.Context, c call, in deliverabilityInput) (deliverabilityOutput, error) {
		v, err := svc.MailDeliverability(ctx, c.actor, in.Domain)
		return deliverabilityOf(v), err
	})
}
