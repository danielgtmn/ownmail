package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/ownlabs-dev/ownmail/internal/control"
)

// The version and whether a new one is out. Read only: updating is done
// in the web interface by an administrator signed in with a password,
// never through these tools.

type updateStatusOutput struct {
	Version         string `json:"version" jsonschema:"the version that runs"`
	Development     bool   `json:"development" jsonschema:"a development build, which is not offered updates"`
	LatestVersion   string `json:"latest_version,omitempty" jsonschema:"the newest published version, if known"`
	LatestNotes     string `json:"latest_notes,omitempty" jsonschema:"what changed in the newest version"`
	LatestURL       string `json:"latest_url,omitempty" jsonschema:"page of the newest version"`
	Available       bool   `json:"available" jsonschema:"a newer version than the running one is out"`
	CheckedAt       string `json:"checked_at,omitempty" jsonschema:"when the server last looked, RFC 3339 (UTC)"`
	CheckEnabled    bool   `json:"check_enabled" jsonschema:"whether the server looks for new versions every 6 hours"`
	Method          string `json:"method" jsonschema:"how this server updates: container (the update container), hook (a deploy hook) or manual (by hand)"`
	LastUpdate      string `json:"last_update,omitempty" jsonschema:"how the last update went"`
	UpdateUnderway  bool   `json:"update_under_way" jsonschema:"an update is under way"`
	UpdateByWebPage string `json:"how_to_update" jsonschema:"where an update is started"`
}

func addUpdateTools(s *sdk.Server, svc *control.Service) {
	add(s, &sdk.Tool{
		Name:  "get_update_status",
		Title: "Show the version and updates",
		Description: "Show which version of OwnMail runs, whether a newer one is out (with what changed) and how the last update went. " +
			"Updates cannot be started here: an administrator does that in the web interface under Settings, Updates.",
		Annotations: annotations("Show the version and updates", true, false, true),
	}, func(ctx context.Context, c call, _ noInput) (updateStatusOutput, error) {
		v, err := svc.Updates(ctx, c.actor)
		if err != nil {
			return updateStatusOutput{}, err
		}
		out := updateStatusOutput{Version: v.Version, Development: v.Development, Available: v.Available, CheckedAt: rfc3339(v.CheckedAt),
			CheckEnabled: v.CheckEnabled, Method: v.Method, UpdateUnderway: v.InProgress,
			UpdateByWebPage: "An administrator signed in with a password starts updates in the web interface: Settings, Updates."}
		if v.Latest != nil {
			out.LatestVersion, out.LatestNotes, out.LatestURL = v.Latest.Version, v.Latest.Notes, v.Latest.URL
		}
		if l := v.Last; l != nil {
			out.LastUpdate = l.State + ": " + l.Message
		}
		return out, nil
	})
}
