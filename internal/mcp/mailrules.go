package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// Out-of-office and forwarding of a mailbox, set by an administrator (for
// example for staff who left). The person's own filters are their data:
// their text and forwarding address are only shown when an administrator
// set them, and the person sees who did.

type mailboxRulesInput struct {
	ID string `json:"id" jsonschema:"mailbox id from list_mailboxes"`
}

type outOfOfficeInput struct {
	ID      string `json:"id" jsonschema:"mailbox id from list_mailboxes"`
	Subject string `json:"subject,omitempty" jsonschema:"subject of the reply; empty uses 'Auto:' and the subject of the message answered"`
	Text    string `json:"text" jsonschema:"the reply, plain text, at most 8 KB"`
	Start   string `json:"start,omitempty" jsonschema:"first day the reply is sent, YYYY-MM-DD; empty: from now"`
	End     string `json:"end,omitempty" jsonschema:"last day the reply is sent, YYYY-MM-DD; empty: until cleared"`
	Zone    string `json:"zone,omitempty" jsonschema:"time zone of start and end as +hhmm or -hhmm; empty: UTC"`
	Days    int    `json:"days,omitempty" jsonschema:"each sender gets the reply at most once in this many days, 1 to 90; default 7"`
	Replace bool   `json:"replace,omitempty" jsonschema:"set only after the person's filters were reported as written in a mail program (hand_written) and the user agreed to replace them"`
}

type forwardingInput struct {
	ID       string `json:"id" jsonschema:"mailbox id from list_mailboxes"`
	To       string `json:"to" jsonschema:"the address mail is forwarded to"`
	KeepCopy bool   `json:"keep_copy,omitempty" jsonschema:"true keeps a copy in the mailbox; false forwards only"`
	Replace  bool   `json:"replace,omitempty" jsonschema:"set only after the person's filters were reported as written in a mail program (hand_written) and the user agreed to replace them"`
}

type clearRuleInput struct {
	ID      string `json:"id" jsonschema:"mailbox id from list_mailboxes"`
	Replace bool   `json:"replace,omitempty" jsonschema:"set only after the person's filters were reported as written in a mail program and the user agreed to replace them"`
}

type mayForwardInput struct {
	ID      string `json:"id" jsonschema:"mailbox id from list_mailboxes"`
	Allowed bool   `json:"allowed" jsonschema:"true lets the mailbox's filters forward mail (the default); false stops every forwarding of it, also one the person set"`
}

type outOfOfficeInfo struct {
	Enabled bool   `json:"enabled" jsonschema:"an out-of-office reply is set"`
	On      bool   `json:"on" jsonschema:"it is being sent now (within its dates)"`
	Start   string `json:"start" jsonschema:"first day, empty if open"`
	End     string `json:"end" jsonschema:"last day, empty if open"`
	SetBy   string `json:"set_by" jsonschema:"administrator who set it; empty when the person set it themselves (then its text is not shown)"`
	SetAt   string `json:"set_at" jsonschema:"when it was set, RFC 3339 (UTC)"`
	Subject string `json:"subject,omitempty" jsonschema:"subject of the reply, only when an administrator set it"`
	Text    string `json:"text,omitempty" jsonschema:"text of the reply, only when an administrator set it"`
	Days    int    `json:"days,omitempty" jsonschema:"each sender gets it at most once in this many days, only when an administrator set it"`
}

type forwardingInfo struct {
	Enabled  bool   `json:"enabled" jsonschema:"mail is forwarded"`
	To       string `json:"to,omitempty" jsonschema:"where to, only when an administrator set it"`
	KeepCopy bool   `json:"keep_copy" jsonschema:"a copy stays in the mailbox, only when an administrator set it"`
	SetBy    string `json:"set_by" jsonschema:"administrator who set it; empty when the person set it themselves"`
	SetAt    string `json:"set_at" jsonschema:"when it was set, RFC 3339 (UTC)"`
}

type mailboxRulesOutput struct {
	OutOfOffice outOfOfficeInfo `json:"out_of_office"`
	Forwarding  forwardingInfo  `json:"forwarding"`
	HandWritten bool            `json:"hand_written" jsonschema:"the person's filters were written in a mail program; setting a reply or forwarding replaces them only with replace"`
	MayForward  bool            `json:"may_forward" jsonschema:"whether the mailbox's filters may forward mail (set_mailbox_may_forward)"`
}

func rulesOf(r control.MailboxRules) mailboxRulesOutput {
	o, f := r.OutOfOffice, r.Forwarding
	return mailboxRulesOutput{
		OutOfOffice: outOfOfficeInfo{Enabled: o.Enabled, On: o.On, Start: o.Start, End: o.End, SetBy: o.SetBy, SetAt: rfc3339(o.SetAt),
			Subject: o.Subject, Text: o.Text, Days: o.Days},
		Forwarding:  forwardingInfo{Enabled: f.Enabled, To: f.To, KeepCopy: f.KeepCopy, SetBy: f.SetBy, SetAt: rfc3339(f.SetAt)},
		HandWritten: r.HandWritten,
		MayForward:  r.MayForward,
	}
}

func addMailRulesTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "get_mailbox_rules",
		Title: "Show a mailbox's out-of-office and forwarding",
		Description: "Tell whether a mailbox has an out-of-office reply (and whether it is being sent now) and forwards mail, " +
			"with dates and who set them. Text and forwarding address are the person's and are only shown when an " +
			"administrator set them.",
		Annotations: annotations("Show a mailbox's out-of-office and forwarding", true, false, true),
	}, func(ctx context.Context, c call, in mailboxRulesInput) (mailboxRulesOutput, error) {
		r, err := svc.MailboxRulesOf(ctx, c.actor, in.ID)
		return rulesOf(r), err
	})

	add(s, &sdk.Tool{
		Name:  "set_mailbox_out_of_office",
		Title: "Set a mailbox's out-of-office reply",
		Description: "Set an automatic out-of-office reply for a mailbox, e.g. for someone on leave or who left. Senders get " +
			"it at most once per period; mailing lists, automatic mail and junk get none. The person sees that an administrator " +
			"set it, and the activity log records it. If the person's filters were written in a mail program, the call fails " +
			"until replace is set with the user's agreement.",
		Annotations: annotations("Set a mailbox's out-of-office reply", false, false, true),
	}, func(ctx context.Context, c call, in outOfOfficeInput) (mailboxRulesOutput, error) {
		r, err := svc.SetMailboxOutOfOffice(ctx, c.actor, in.ID, control.OutOfOfficeInput{
			Enabled: true, Subject: in.Subject, Text: in.Text, Start: in.Start, End: in.End, Zone: in.Zone, Days: in.Days, Replace: in.Replace,
		})
		return rulesOf(r), err
	})

	add(s, &sdk.Tool{
		Name:        "clear_mailbox_out_of_office",
		Title:       "Turn off a mailbox's out-of-office reply",
		Description: "Turn off the out-of-office reply of a mailbox. The activity log records it.",
		Annotations: annotations("Turn off a mailbox's out-of-office reply", false, true, true),
	}, func(ctx context.Context, c call, in clearRuleInput) (mailboxRulesOutput, error) {
		r, err := svc.SetMailboxOutOfOffice(ctx, c.actor, in.ID, control.OutOfOfficeInput{Enabled: false, Replace: in.Replace})
		return rulesOf(r), err
	})

	add(s, &sdk.Tool{
		Name:  "set_mailbox_forwarding",
		Title: "Forward a mailbox's mail",
		Description: "Forward all mail arriving in a mailbox to another address, with or without keeping a copy, e.g. for " +
			"someone who left. The person sees that an administrator set it, and the activity log records it. Fails while " +
			"forwarding is not allowed for the mailbox (may_forward), and, if the person's filters were written in a mail " +
			"program, until replace is set with the user's agreement.",
		Annotations: annotations("Forward a mailbox's mail", false, false, true),
	}, func(ctx context.Context, c call, in forwardingInput) (mailboxRulesOutput, error) {
		r, err := svc.SetMailboxForwarding(ctx, c.actor, in.ID, control.ForwardingInput{Enabled: true, To: in.To, KeepCopy: in.KeepCopy, Replace: in.Replace})
		return rulesOf(r), err
	})

	add(s, &sdk.Tool{
		Name:        "clear_mailbox_forwarding",
		Title:       "Stop forwarding a mailbox's mail",
		Description: "Stop forwarding the mail of a mailbox. The activity log records it.",
		Annotations: annotations("Stop forwarding a mailbox's mail", false, true, true),
	}, func(ctx context.Context, c call, in clearRuleInput) (mailboxRulesOutput, error) {
		r, err := svc.SetMailboxForwarding(ctx, c.actor, in.ID, control.ForwardingInput{Enabled: false, Replace: in.Replace})
		return rulesOf(r), err
	})

	add(s, &sdk.Tool{
		Name:  "set_mailbox_may_forward",
		Title: "Allow forwarding for a mailbox",
		Description: "Allow or forbid forwarding the mail of a mailbox anywhere (also by the person's own filters). Allowed by " +
			"default. Only call it with allowed false when the user asked for it. Returns the mailbox's rules.",
		Annotations: annotations("Allow forwarding for a mailbox", false, false, true),
	}, func(ctx context.Context, c call, in mayForwardInput) (mailboxRulesOutput, error) {
		if err := svc.SetMailboxMayForward(ctx, c.actor, in.ID, in.Allowed); err != nil {
			return mailboxRulesOutput{}, err
		}
		r, err := svc.MailboxRulesOf(ctx, c.actor, in.ID)
		return rulesOf(r), err
	})
}
