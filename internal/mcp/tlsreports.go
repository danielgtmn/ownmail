package mcp

import (
	"context"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// What other servers reported about delivering encrypted to a domain.

type tlsReportsInput struct {
	Domain string `json:"domain" jsonschema:"the mail domain"`
}

type tlsReportFailure struct {
	Result  string   `json:"result" jsonschema:"what failed, e.g. certificate-expired, starttls-not-supported, sts-policy-fetch-error"`
	MX      string   `json:"mx,omitempty" jsonschema:"the receiving host the senders tried"`
	Count   int64    `json:"count" jsonschema:"failed connections"`
	Senders []string `json:"senders" jsonschema:"the organisations that reported it"`
}

type tlsReportsOutput struct {
	Days     int                `json:"days" jsonschema:"how many days back the reports are summed up"`
	Reports  int                `json:"reports" jsonschema:"number of reports"`
	Senders  []string           `json:"senders" jsonschema:"the organisations that sent reports, as they name themselves"`
	Success  int64              `json:"success" jsonschema:"connections that were encrypted"`
	Failure  int64              `json:"failure" jsonschema:"connections that could not be encrypted"`
	Failures []tlsReportFailure `json:"failures" jsonschema:"kinds of failure, the most frequent first"`
	Last     string             `json:"last,omitempty" jsonschema:"when the newest report came, RFC 3339; empty without any"`
}

func addTLSReportTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "get_tls_reports",
		Title: "Show reports about encrypted delivery",
		Description: "Show what other mail servers reported in the last 30 days about delivering mail to a domain encrypted: " +
			"how many connections were encrypted, how many failed and why. Servers send these reports once the domain's " +
			"_smtp._tls record is in place.",
		Annotations: annotations("Show reports about encrypted delivery", true, false, true),
	}, func(ctx context.Context, c call, in tlsReportsInput) (tlsReportsOutput, error) {
		r, err := svc.MailTLSReports(ctx, c.actor, in.Domain)
		if err != nil {
			return tlsReportsOutput{}, err
		}
		out := tlsReportsOutput{Days: r.Days, Reports: r.Reports, Senders: r.Orgs, Success: r.Success, Failure: r.Failure,
			Failures: make([]tlsReportFailure, len(r.Failures))}
		for i, f := range r.Failures {
			out.Failures[i] = tlsReportFailure{Result: f.Result, MX: f.MX, Count: f.Count, Senders: f.Orgs}
		}
		if !r.Last.IsZero() {
			out.Last = r.Last.UTC().Format(time.RFC3339)
		}
		return out, nil
	})
}
