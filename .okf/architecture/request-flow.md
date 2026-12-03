---
type: Architecture
title: Request flow and the sync loop
description: How SMTP, IMAP and HTTP requests reach their handlers, how an admin change reaches the mail service over the admin socket, and how events come back.
tags: [architecture, http, admin-socket, sync]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T14:00:00Z }
sources:
  - id: http-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/cmd/ownmail/http.go
    title: cmd/ownmail/http.go
  - id: serve-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/cmd/ownmail/serve.go
    title: cmd/ownmail/serve.go
  - id: config-api
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/config/api.go
    title: internal/mail/config/api.go
  - id: control-run
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/control.go
    title: internal/control/control.go (Service.Run)
  - id: mailsync
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/mailsync.go
    title: internal/control/mailsync.go
  - id: errors-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/errors.go
    title: internal/control/errors.go
  - id: pr-2
    resource: https://github.com/ownlabs-dev/ownmail/pull/2
    title: "PR #2: run on its own with sign-in, administration and DNS records"
---

# Mail protocols

SMTP (25), submission (587 STARTTLS, 465 TLS), IMAP (993) and ManageSieve
(4190) are served by the mail service directly on their ports, with the
mail host's certificate it got in the last `/load`. They never pass the
control plane or the HTTP listener.[^serve-go]

# HTTP

One listener on `-listen` (default `:8080`, plain HTTP behind a reverse
proxy that terminates HTTPS for the mail host's name). It routes by
path:[^http-go]

| Path | Goes to |
|------|---------|
| `/api/...` | `internal/api` → `internal/control` (administration) |
| `/account/api/`, `/dav`, `/.well-known/caldav`, `/.well-known/carddav`, `/mcp`, OAuth paths | the mail service's web handler (`internal/mail/web`), mounted in process |
| `/.well-known/acme-challenge/...` | the HTTP-01 answer for the mail host's certificate (`-tls acme`) |
| autoconfig and autodiscover paths | settings for mail programs (`internal/mailsetup`) |
| `/admin`, `/admin/...` | the administration in the browser (`internal/webui`, `admin/index.html`) |
| everything else (`/`) | the mailbox users' area in the browser (`index.html`), incl. `/?connect=…` for AI programs |

Requests to the mail service's web handler get exactly one
`X-Forwarded-For` entry, the client address as `-trusted-proxies` tell it,
because that handler believes the right-most entry.[^http-go]

See [Web paths](/decisions/web-paths-admin-and-mailbox.md).

# An admin change

1. `internal/api` authenticates the session cookie (and the CSRF header on
   changing requests), decodes the request and calls `internal/control`
   with the acting `Actor`.
2. `internal/control` checks permissions, writes `ownmail.db` and an
   activity entry, then builds the complete configuration from the store
   (`buildMailConfig`) and pushes it with `POST /load` on the admin socket.[^mailsync] [^config-api]
3. If the push fails, the change stays saved and the caller gets the kind
   `NotSynced`; the background loop keeps retrying.[^errors-go]

# The sync loop

`Service.Run` (every `-sync-every`, default 30 s) activates domains whose MX
record now points here, pushes the configuration, records the mail
service's events (`GET /events?after=<id>`), looks after the mail host's
certificate and removes ended sessions. Nothing is pushed until the
certificate was loaded once, so a restart never pushes a configuration
without it.[^control-run] [^mailsync]

Events carry what a mailbox changed itself (password hash, app passwords,
display name, delegation); the control plane stores them so the next push
keeps them. See [Mailbox self-service](/concepts/mailbox-self-service.md).

# Start order

`serve` opens the store and `secret.key`, starts the mail service, waits up
to 15 s for its admin socket to answer `/status`, then starts the control
plane, prints the setup code if no admin exists, and finally opens the HTTP
listener.[^serve-go] [^pr-2]

[^serve-go]: cmd/ownmail/serve.go
[^http-go]: cmd/ownmail/http.go
[^mailsync]: internal/control/mailsync.go
[^config-api]: internal/mail/config/api.go
[^errors-go]: internal/control/errors.go
[^control-run]: internal/control/control.go (Service.Run)
[^pr-2]: "PR #2: run on its own with sign-in, administration and DNS records"
