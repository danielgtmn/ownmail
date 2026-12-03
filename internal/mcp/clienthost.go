package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// A mail domain's own name for mail programs: the same operation as
// PUT /api/mail/domains/{domain}/client-host.

type mailDomainClientHostInput struct {
	Domain string `json:"domain" jsonschema:"the mail domain, e.g. example.com"`
	Name   string `json:"name" jsonschema:"the own name for mail programs, below the domain (e.g. mail.example.com); empty removes it"`
	Record string `json:"record,omitempty" jsonschema:"how the name points to the server: cname (to the mail server's name, follows its address) or address (A/AAAA records with the server's addresses, no other name in the lookup); needed with a name"`
}

func addMailClientHostTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "set_mail_domain_client_host",
		Title: "Set a mail domain's own name for mail programs",
		Description: "Set or remove (name empty) the name mail programs of a mail domain connect to instead of the mail server's " +
			"name, e.g. mail.example.com. OwnMail gets a certificate for it once its DNS record points here; until then mail " +
			"programs keep the mail server's name (client_host_in_use). The DNS record to enter appears in get_mail_records. " +
			"The MX record stays on the mail server's name. Safe to repeat. Returns the mail domain.",
		Annotations: annotations("Set a mail domain's own name for mail programs", false, false, true),
	}, func(ctx context.Context, c call, in mailDomainClientHostInput) (mailDomainOutput, error) {
		d, err := svc.SetMailDomainClientHost(ctx, c.actor, in.Domain, in.Name, in.Record)
		return mailDomainOutput{mailDomainInfoOf(d)}, err
	})

}
