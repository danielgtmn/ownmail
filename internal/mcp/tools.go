package mcp

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// add registers a tool whose handler gets the authenticated call.
// Failures of internal/control become tool errors (isError, no structured
// output) the model can read; anything unexpected is logged and only
// reported generically.
func add[In, Out any](s *sdk.Server, t *sdk.Tool, fn func(ctx context.Context, c call, in In) (Out, error)) {
	sdk.AddTool(s, t, func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, Out, error) {
		var zero Out
		c, ok := callFrom(ctx)
		if !ok {
			return nil, zero, errors.New("Please sign in.")
		}
		out, err := fn(ctx, c, in)
		if err != nil {
			return nil, zero, readable(t.Name, err)
		}
		return nil, out, nil
	})
}

// plainError is a mistake in the caller's arguments found by this package.
type plainError string

func (e plainError) Error() string { return string(e) }

// readable turns an error into the sentence the model gets to see.
func readable(tool string, err error) error {
	var pe plainError
	switch {
	case errors.As(err, &pe):
		return errors.New(capitalize(pe.Error()))
	case control.KindOf(err) == control.Internal:
		slog.Error("mcp tool failed", "tool", tool, "err", err)
		return errors.New("Something went wrong on the server.")
	}
	return errors.New(capitalize(err.Error()))
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func ptr(b bool) *bool { return &b }

// annotations: readOnly tools change nothing; destructive tools remove or
// replace something that cannot simply be undone.
func annotations(title string, readOnly, destructive, idempotent bool) *sdk.ToolAnnotations {
	a := &sdk.ToolAnnotations{Title: title, ReadOnlyHint: readOnly, IdempotentHint: idempotent, OpenWorldHint: ptr(false)}
	if !readOnly {
		a.DestructiveHint = ptr(destructive)
	}
	return a
}

type noInput struct{}

func rfc3339(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

type deletedOutput struct {
	Deleted string `json:"deleted" jsonschema:"what was deleted"`
}

// sameName compares what the caller repeated to confirm with the name.
func sameName(confirm, name string) bool {
	return strings.EqualFold(strings.TrimSpace(confirm), name)
}
