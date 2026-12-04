---
type: Subsystem
title: Mail service and groupware
description: OwnMail's own mail server for receiving, sending, filtering and sharing mail plus calendars, contacts, scheduling and MCP per mailbox, configured by the control plane over the admin socket.
resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/mail
tags: [mail, groupware, caldav, sieve, mcp, scheduling]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: config-api
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/config/api.go
    title: internal/mail/config/api.go
  - id: serve-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/cmd/ownmail/serve.go
    title: cmd/ownmail/serve.go
  - id: docs-arch
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Architecture.md
    title: docs/Architecture.md
  - id: traffic-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/storage/traffic.go
    title: internal/mail/storage/traffic.go
  - id: docs-groupware
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Groupware.md
    title: docs/Groupware.md
  - id: commit-move
    resource: https://github.com/ownlabs-dev/ownmail/commit/6bba17a
    title: "Commit 6bba17a: the mail service moves into this repository"
---

# Boundary

The mail service (`internal/mail/server`) keeps its own `mail.db` and
message files in `<data>/mail` and gets **all** its configuration from the
control plane over the admin socket `<data>/run/admin.sock` (directory
0700), whose contract is `internal/mail/config`: `/load`, `/status`,
`/events`, `/mailboxes/{id}/unblock`, `DELETE /mailboxes/{id}`,
`/checks/outbound`, `/send`, `/traffic`.[^config-api]

Before the move it ran as its own process and user; in OwnMail it runs inside
`ownmail serve`, and its web handler (account API, DAV, MCP, OAuth) is
mounted in process instead of on a separate socket. The admin socket stays
the only way the control plane changes it.[^serve-go] [^commit-move]

# What it does

| Area | Summary |
|------|---------|
| Receiving | SMTP 25; SPF/DKIM/DMARC with `Authentication-Results`, DNS blocklists, content score → Junk, dangerous attachments refused, optional greylisting |
| Sending | submission 587/465; sender must be an own address or alias; DKIM; on-disk queue with retries and bounces; per-mailbox limits; IPv4 only unless `-ipv6-outbound` |
| Reading | IMAP 993 with shared folders at `Shared/<address>` and per-reader read state |
| Filters | own Sieve interpreter and ManageSieve (4190), out-of-office, forwarding with SRS; see [Own Sieve interpreter](/decisions/own-sieve-interpreter.md) |
| Sharing | personal, shared and resource mailboxes; rights read, write, manage, send-as, send-on-behalf; distribution groups |
| Self-service | `/account/api/`, see [Mailbox self-service](/concepts/mailbox-self-service.md) |
| Calendars, contacts | CalDAV/CardDAV at `/dav/` with sync-collection, per-organisation directory, `/.well-known` discovery, sharing within the organisation |
| Scheduling | iMIP to and from outside, internal invitations through durable jobs, scheduling inbox, free/busy within the organisation |
| Rooms | mailbox kind `resource` with a booking policy |
| AI programs | MCP per mailbox at `/mcp` with its own OAuth server |
| Import/export | IMAP pull, mbox/eml/zip upload, zip export; bounded against hostile servers and files |

[^docs-arch] [^docs-groupware]

# Patterns worth knowing

* Late events: the control plane records when an admin last changed a
  mailbox's password, display name, app-passwords switch or grants (one
  timestamp per field) and ignores older events, so a stale event never
  undoes a newer admin change.
* One bad record never blocks the whole push: the control plane leaves out
  or trims what the mail service would reject.
* Out-of-office and forwarding set by a delegate stay private from the
  administration.
* Mail traffic is counted per hour in memory (`Store.CountTraffic`, never
  a write per message, so a flood of refusals costs nothing) and written to
  the `traffic` table of `mail.db` every minute and on shutdown; 8 days are
  kept. Only numbers: no addresses, senders or content. Received and junk
  count once per accepted message, sent per delivered recipient, bounced
  per recipient a bounce is made for, rejected per permanent (5xx) answer
  to a recipient or message; greylisting answers are a counter of their
  own, not "turned away", since most senders retry.[^traffic-go]
* Scheduling writes into other mailboxes only through jobs that re-check
  the organisation at run time.
* `Mailbox.NoSignIn()` (shared mailboxes and resources), not `Shared()`, is
  the question for sign-in, grants and per-reader read state.

# History

Built in the program it came from (groupware phases G0–G5b and G7) and
moved here unchanged. Webmail (G6) is next; in OwnMail it will live at
`/` (see [Web paths](/decisions/web-paths-admin-and-mailbox.md)). [^commit-move]

[^config-api]: internal/mail/config/api.go
[^serve-go]: cmd/ownmail/serve.go
[^commit-move]: "Commit 6bba17a: the mail service moves into this repository"
[^docs-arch]: docs/Architecture.md
[^docs-groupware]: docs/Groupware.md
