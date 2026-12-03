---
type: Architecture
title: Component map
description: One entry per top-level package and folder, with what it owns and the rule it must keep.
resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal
tags: [architecture, packages]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T14:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, Layout
    last_modified: 2026-11-30
  - id: control-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/control.go
    title: internal/control/control.go (package doc)
  - id: api-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/api/api.go
    title: internal/api/api.go (package doc)
  - id: store-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/store/store.go
    title: internal/store/store.go (package doc)
  - id: config-api
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/config/api.go
    title: internal/mail/config/api.go (admin socket endpoints)
---

# Packages

| Path | Owns | Rule |
|------|------|------|
| `cmd/ownmail/` | `serve`, `version`, `admin reset-password`; flags with `OWNMAIL_*` env; the HTTP routing (`http.go`) | wiring only; no operations |
| `internal/control/` | every operation and permission check, the push to the mail service, events, DNS records, the mail host's certificate | the only place for permission checks[^control-go] |
| `internal/api/` | the administration HTTP API, one file per area; same `/api/mail/...` paths and JSON shapes as ownpanel's | authenticates and translates only[^api-go] |
| `internal/store/` | `ownmail.db` as ablage repositories (`repos.go`) | no permissions, no joins, string ids[^store-go] |
| `internal/dns/` | lookups at the authoritative nameservers | read only; OwnMail never writes DNS |
| `internal/mail/config/` | the admin socket contract (`/load`, `/status`, `/events`, `/send`, …) and its client | the boundary between control plane and mail service[^config-api] |
| `internal/mail/server/` | the mail service process: listeners, admin socket, the web handlers' backend | gets all its state from `/load` |
| `internal/mail/{smtpd,submission,imapd,managesieve,queue,deliver,auth,filter,sieve,rules}` | receiving, sending, IMAP, filters | untrusted input from the internet |
| `internal/mail/{dav,davobj,sched,directory}` | calendars, contacts, scheduling, the organisation directory | the organisation boundary is checked on every access |
| `internal/mail/{account,signin,oauth,mcpd,client,web}` | the mailbox's own account API, sign-in, OAuth server, MCP per mailbox, the mail-service web handler | authenticates the mailbox itself |
| `internal/mail/{storage,transfer}` | `mail.db` and message files; import and export | stored formats keep ownpanel names |
| `internal/mailsetup/` | autoconfig/autodiscover answers, the Apple setup profile | profile identifiers keep ownpanel names |
| `internal/passwd/` | argon2id hashing and password rules | shared by admins and mailboxes |
| `internal/webui/` | serves the two embedded apps (`webui` build tag): the administration at `/admin/`, the mailbox area everywhere else, with a strict CSP | without the tag `/` answers a short note |
| `internal/timeouts/` | time limits of the HTTP server | |
| `web/` | the web interface (React, Vite), ported from ownpanel: `src/app`+`src/modules` (administration), `src/account` (mailbox area) | see `web/AGENTS.md` |
| `deploy/`, `Dockerfile`, `docker-compose.yml` | packaging | see [Packaging](/subsystems/packaging.md) |
| `docs/` | user documentation | changes with the behaviour |
| `.okf/`, `.claude/skills/` | this bundle and the skills that write and check it | see [Documentation](/conventions/documentation.md) |

[^agents]

See also [Control plane](/subsystems/control-plane.md),
[Mail service](/subsystems/mail-service.md), [Store](/subsystems/store-ablage.md)
and [Web UI](/subsystems/web-ui.md).

[^agents]: AGENTS.md, Layout
[^control-go]: internal/control/control.go (package doc)
[^api-go]: internal/api/api.go (package doc)
[^store-go]: internal/store/store.go (package doc)
[^config-api]: internal/mail/config/api.go (admin socket endpoints)
