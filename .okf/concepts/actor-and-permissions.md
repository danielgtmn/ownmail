---
type: Core Concept
title: Actor and permission checks
description: Every operation takes the acting Actor, and permission checks exist only in internal/control; the API only translates.
tags: [permissions, security, control]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/danielgtmn/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, "Rules that are easy to break"
    last_modified: 2026-11-30
  - id: actor-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go
  - id: control-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/control.go
    title: internal/control/control.go
---

# Rule

Permissions are checked only in `internal/control`. Every operation takes
the acting `Actor`; `internal/api` authenticates and translates, nothing
more. Never add a check in a handler instead, and never skip one because a
handler "already checked".[^agents] [^control-go]

# The Actor

| Field | Meaning |
|-------|---------|
| `UserID`, `Name` | the admin's id and e-mail address |
| `Admin` | true for every authenticated actor (one role) |
| `Via` | `session` (signed in with a password) or `system` (OwnMail itself, e.g. the sync loop) |

The zero `Actor` may do nothing. Helpers: `needAuth`, `needAdmin`,
`needAdminRead`, and `needSession` for what only a person signed in with a
password may do.[^actor-go]

# Why keep the checks with one role

The checks cost little and keep the shape of ownpanel's code the operations
came from; a second role or a way in other than a session (tokens) would
otherwise need every operation revisited. See
[One admin role](/decisions/one-admin-role.md).[^actor-go]

[^agents]: AGENTS.md, "Rules that are easy to break"
[^control-go]: internal/control/control.go
[^actor-go]: internal/control/actor.go
