---
type: Core Concept
title: Actor and permission checks
description: Every operation takes the acting Actor, and permission checks exist only in internal/control; the API only translates.
tags: [permissions, security, control]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, "Rules that are easy to break"
    last_modified: 2026-11-30
  - id: actor-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go
  - id: control-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/control.go
    title: internal/control/control.go
  - id: tokens-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/tokens.go
    title: internal/control/tokens.go
---

# Rule

Permissions are checked only in `internal/control`. Every operation takes
the acting `Actor`; `internal/api` and `internal/mcp` authenticate and
translate, nothing more. Never add a check in a handler instead, and never skip one because a
handler "already checked".[^agents] [^control-go]

# The Actor

| Field | Meaning |
|-------|---------|
| `UserID`, `Name` | the admin's id and e-mail address |
| `Admin` | the admin manages the whole server; false for an admin of some domains, whose domains the actor carries (`seesDomain`) |
| `ReadOnly` | an access token with access `read`: may look, not change |
| `Via` | `session` (signed in with a password), `token` (an admin's access token) or `system` (OwnMail itself, e.g. the sync loop) |

The zero `Actor` may do nothing. Helpers: `needAuth`, `needAdmin` and
`needAdminRead` (admins of the whole server; the latter also read-only
tokens; also for numbers that span every domain, such as the mail
traffic), `needMailWrite` (refuses read-only tokens), `needPerson` (refuses
every token: passwords, app passwords, import and export), `needSession` for
what only a person signed in with a password may do (tokens, the password)
and `needAdminsManager` (a session of an admin of the whole server: adding,
changing and removing admins).[^actor-go]

What an admin of some domains may not see answers `NotFound` with the words
of something missing: `visibleMailDomain`, `visibleMailbox`,
`visibleAlias` and `visibleOrganisation` check `seesDomain` before anything
else, and lists leave the rest out. See
[Admins of the whole server and admins of some domains](/decisions/domain-admins.md). Tokens are
described in [Administration for AI programs](/subsystems/admin-mcp.md).[^tokens-go]

# Why the checks kept ownpanel's shape

While there was one role the checks cost little and kept the shape of
ownpanel's code the operations came from; access tokens and then admins of
some domains only needed the helpers and the `visible…` functions changed,
not every operation ([One admin role](/decisions/one-admin-role.md), now
deprecated).[^actor-go]

[^agents]: AGENTS.md, "Rules that are easy to break"
[^control-go]: internal/control/control.go
[^actor-go]: internal/control/actor.go
[^tokens-go]: internal/control/tokens.go
