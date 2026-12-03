---
type: Core Concept
title: Typed errors and the activity log
description: Control errors carry a Kind that the API maps to a status; every change becomes an activity entry without secrets.
tags: [errors, activity, api]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T12:00:00Z }
sources:
  - id: errors-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/errors.go
    title: internal/control/errors.go
  - id: api-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/api/api.go
    title: internal/api/api.go (status mapping)
  - id: control-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/control.go
    title: internal/control/control.go (record, Activities)
---

# Kinds

`internal/control` returns errors with a `Kind`: `Internal` (the zero value),
`NotFound` (also for what the actor may not see), `Invalid`, `Conflict`,
`NotSynced` (saved, but the mail service was not updated yet; the sync loop
retries, and the answer carries the code `not_applied`), `Forbidden`,
`Unauthenticated`, `Throttled`, `Unavailable`, `TooLarge`, `NoSpace`.
Callers switch on the kind, never on the text.[^errors-go]

`internal/api` maps each kind to one HTTP status and answers
`{"error": "…"}` (with a `code` where one exists). Internal details stay in
the server log.[^api-go]

# Activity

Every change writes an activity entry (actor, action, target, detail);
failures to write are logged only. Admins read the newest first
(`GET /api/activity`, at most 500). Entries name what changed, never a
secret or message content.[^control-go]

[^errors-go]: internal/control/errors.go
[^api-go]: internal/api/api.go (status mapping)
[^control-go]: internal/control/control.go (record, Activities)
