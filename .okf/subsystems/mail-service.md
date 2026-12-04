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
  - id: listener-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/smtpd/listener.go
    title: internal/mail/smtpd/listener.go
  - id: imapd-server
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/imapd/server.go
    title: internal/mail/imapd/server.go
  - id: commit-move
    resource: https://github.com/ownlabs-dev/ownmail/commit/6bba17a
    title: "Commit 6bba17a: feat: move the mail service out of ownpanel"
  - id: signin-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/signin/signin.go
    title: internal/mail/signin/signin.go
  - id: greylist-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/storage/greylist.go
    title: internal/mail/storage/greylist.go
  - id: forward-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/deliver/forward.go
    title: internal/mail/deliver/forward.go
  - id: mcpauth-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/storage/mcpauth.go
    title: internal/mail/storage/mcpauth.go
  - id: smtpd-session
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/smtpd/session.go
    title: internal/mail/smtpd/session.go
  - id: dkim-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/auth/dkim.go
    title: internal/mail/auth/dkim.go
  - id: op-mail-service
    resource: https://github.com/danielgtmn/ownpanel/blob/main/.okf/subsystems/mail-service.md
    title: ownpanel .okf/subsystems/mail-service.md
  - id: op-commit-field-wins
    resource: https://github.com/danielgtmn/ownpanel/commit/dc65d8c
    title: "ownpanel commit dc65d8c: fix(email): admin changes win only over the same field"
  - id: op-commit-push-continues
    resource: https://github.com/danielgtmn/ownpanel/commit/d907abe
    title: "ownpanel commit d907abe: fix(email): one mailbox's data never stops the push for everyone"
  - id: op-commit-delegate-private
    resource: https://github.com/danielgtmn/ownpanel/commit/7cb6066
    title: "ownpanel commit 7cb6066: fix(email): keep out-of-office and forwarding set by a delegate private from the panel"
  - id: op-pr-225
    resource: https://github.com/danielgtmn/ownpanel/pull/225
    title: "ownpanel PR #225: scheduling between mailboxes of one organisation (G5b-1a)"
  - id: op-pr-230
    resource: https://github.com/danielgtmn/ownpanel/pull/230
    title: "ownpanel PR #230: rooms and equipment (G5b-2)"
  - id: op-issue-84
    resource: https://github.com/danielgtmn/ownpanel/issues/84
    title: "ownpanel issue #84: groupware"
---

# Boundary

The mail service (`internal/mail/server`) keeps its own `mail.db` and
message files in `<data>/mail` and gets **all** its configuration from the
control plane over the admin socket `<data>/run/admin.sock` (directory
0700), whose contract is `internal/mail/config`: `/load`, `/status`,
`/events`, `/mailboxes/{id}/unblock`, `DELETE /mailboxes/{id}`,
`/checks/outbound`, `/send`, `/traffic`.[^config-api]

In ownpanel it ran as its own process and user; in OwnMail it runs inside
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
  undoes a newer admin change.[^op-commit-field-wins]
* One bad record never blocks the whole push: the control plane leaves out
  or trims what the mail service would reject.[^op-commit-push-continues]
* Out-of-office and forwarding set by a delegate stay private from the
  administration.[^op-commit-delegate-private]
* Mail traffic is counted per hour in memory (`Store.CountTraffic`, never
  a write per message, so a flood of refusals costs nothing) and written to
  the `traffic` table of `mail.db` every minute and on shutdown; 8 days are
  kept. Only numbers: no addresses, senders or content. Received and junk
  count once per accepted message, sent per delivered recipient, bounced
  per recipient a bounce is made for, rejected per permanent (5xx) answer
  to a recipient or message; greylisting answers are a counter of their
  own, not "turned away", since most senders retry.[^traffic-go]
* Connection slots: one listener wrapper (`smtpd/listener.go`) limits
  connections per client and in total for SMTP, submission, IMAP and
  ManageSieve. A client is an IPv4 address or an IPv6 /64, so one network
  cannot take every slot with many addresses. Reads never extend how long
  a connection may hold its slot: SMTP and submission give 5 minutes to
  start each message (`MAIL`) and one hour per connection; IMAP gives 30 s
  for the TLS handshake and 2 minutes to sign in. Only the protocol code
  moves that limit (`SetLifetime`: at `MAIL`, at sign-in), never the read
  deadlines the libraries set per command, which a client sending a byte
  now and then would otherwise renew for ever.[^listener-go] [^imapd-server]
* One `From`, at most one `Sender`: port 25 refuses mail from the internet
  with a second `From` or `Sender` field (`550 5.6.0`, loopback keeps only
  the points), like submission does. A message once signed for one of our
  domains could otherwise be replayed with a forged `From` put in front:
  DKIM and DMARC pass on the signed field below, while mail programs show
  the top one. For the same reason the signer oversigns `From`,
  `Reply-To`, `Subject` and `Sender` (RFC 6376 8.15).[^smtpd-session] [^dkim-go]
* Scheduling writes into other mailboxes only through jobs that re-check
  the organisation at run time.[^op-pr-225]
* `Mailbox.NoSignIn()` (shared mailboxes and resources), not `Shared()`, is
  the question for sign-in, grants and per-reader read state.[^op-pr-230]
* Bounded shared tables must not fail closed for everyone because of
  entries that no longer matter: a full table of sign-in (IP, address)
  pairs stops recording new pairs but the per-IP limit still
  counts;[^signin-go] a full greylist drops the oldest triplets that passed,
  and each network holds at most 5000;[^greylist-go] a full program table
  of the OAuth server evicts programs without any grant, and only the
  newest pending authorization requests (2 per network, 250 in all)
  protect theirs.[^mcpauth-go]
* Mail that outside mail makes the server send (redirects, out-of-office
  replies, alias forwards, delivery reports passed on) is limited on the
  send log keys `autosend:` and `autodomain:`, apart from `send:` and
  `domain:` of the mailbox's own sending, so it can neither refuse that
  nor count towards a block.[^forward-go]

# History

Built in ownpanel (groupware phases G0–G5b and G7, issue #84) and moved here
as of ownpanel `d1ecc10c`. Webmail (G6) is next; in OwnMail it will live at
`/` (see [Web paths](/decisions/web-paths-admin-and-mailbox.md)).[^op-issue-84] [^commit-move] [^op-mail-service]

[^config-api]: internal/mail/config/api.go
[^serve-go]: cmd/ownmail/serve.go
[^commit-move]: "Commit 6bba17a: feat: move the mail service out of ownpanel"
[^docs-arch]: docs/Architecture.md
[^docs-groupware]: docs/Groupware.md
[^op-commit-field-wins]: "ownpanel commit dc65d8c: fix(email): admin changes win only over the same field"
[^op-commit-push-continues]: "ownpanel commit d907abe: fix(email): one mailbox's data never stops the push for everyone"
[^op-commit-delegate-private]: "ownpanel commit 7cb6066: fix(email): keep out-of-office and forwarding set by a delegate private from the panel"
[^op-pr-225]: "ownpanel PR #225: scheduling between mailboxes of one organisation (G5b-1a)"
[^op-pr-230]: "ownpanel PR #230: rooms and equipment (G5b-2)"
[^op-issue-84]: "ownpanel issue #84: groupware"
[^op-mail-service]: ownpanel .okf/subsystems/mail-service.md
[^signin-go]: internal/mail/signin/signin.go
[^greylist-go]: internal/mail/storage/greylist.go
[^forward-go]: internal/mail/deliver/forward.go
[^mcpauth-go]: internal/mail/storage/mcpauth.go
[^smtpd-session]: internal/mail/smtpd/session.go
[^dkim-go]: internal/mail/auth/dkim.go
