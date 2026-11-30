---
type: Core Concept
title: Mailbox self-service, app passwords and AI access
description: Mailbox owners never use the admin API; the mail service authenticates them itself for their account, DAV and MCP, and reports their changes back as events.
tags: [mail, self-service, app-passwords, mcp, oauth]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T18:00:00Z }
sources:
  - id: actor-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go
  - id: account-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/mail/account/account.go
    title: internal/mail/account/account.go
  - id: docs-groupware
    resource: https://github.com/danielgtmn/ownmail/blob/main/docs/Groupware.md
    title: docs/Groupware.md (mailbox accounts, AI programs)
  - id: docs-usage
    resource: https://github.com/danielgtmn/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md (app passwords, AI programs)
  - id: web-account
    resource: https://github.com/danielgtmn/ownmail/tree/main/web/src/account
    title: web/src/account (the mailbox area)
  - id: connect-screen
    resource: https://github.com/danielgtmn/ownmail/blob/main/web/src/account/ConnectScreen.tsx
    title: web/src/account/ConnectScreen.tsx
  - id: mailai
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/mailai.go
    title: internal/control/mailai.go
  - id: op-pr-209
    resource: https://github.com/danielgtmn/ownpanel/pull/209
    title: "ownpanel PR #209: MCP access per mailbox (G7a)"
  - id: op-pr-211
    resource: https://github.com/danielgtmn/ownpanel/pull/211
    title: "ownpanel PR #211: connect AI programs by address and send from them (G7b)"
---

# Two kinds of people

Admins use the administration (`/admin/` in the browser, `/api/`). Mailbox owners
never act through it; they sign in to their own mailbox through the mail
service.[^actor-go]

# The mailbox's own account

`/account/api/` is the mail service's self-service API: the mailbox signs
in with its address and **main** password (never an app password) and
manages its password, display name, app passwords, the
app-passwords-only switch, delegation and connected AI programs. Sessions
are kept by sesam in `mail.db` (the mailbox is the sesam user named by its
storage id; 30 minutes idle, 12 hours at most, 20 per mailbox) and end as
soon as the mailbox is gone or its address or password changed
(`account_signins`). The mail service checks the password itself, against
the pushed configuration. Sessions from before sesam ended once. See
[Sign-in with sesam](/decisions/sesam-sign-in.md).[^account-go]

Changes are applied by the mail service at once and reported to the control
plane as **events** carrying hashes and MACs, never a password. The control
plane stores them, so the next push keeps them; an admin's later change to
the same field wins (`Admin…At` per field).[^account-go] [^docs-groupware]

In the browser this is the mailbox area at `https://<mail host>/`
(`web/src/account/`, ported from ownpanel), which talks only to
`/account/api/`. See [Web paths](/decisions/web-paths-admin-and-mailbox.md).[^web-account] [^docs-usage]

# App passwords

Created by an admin (`POST /api/mail/mailboxes/{id}/app-passwords`) or the
mailbox itself, shown once, stored only as a MAC keyed with the sealed app
password key. With app-passwords-only, mail programs must use them.[^docs-usage] [^docs-groupware]

# AI access

MCP per mailbox at `https://<mail host>/mcp` (`internal/mail/mcpd`) with its
own OAuth 2.1 server (`internal/mail/oauth`); rights read, organise, send
inside the organisation, send to anyone. An app password works as a bearer
token. Grants are bound to the password hash and end on a password change,
a conversion to shared or deletion. Admins switch AI access per mailbox or
per domain (`may-use-ai`).[^mailai] [^op-pr-209] [^op-pr-211] [^docs-groupware]

Connecting by address (OAuth) sends the browser to `/?connect=<request>`;
the mailbox area shows its connect page there, where the person signs in
and chooses the rights (`web/src/account/ConnectScreen.tsx`).[^connect-screen] [^docs-groupware]

[^actor-go]: internal/control/actor.go
[^account-go]: internal/mail/account/account.go
[^docs-groupware]: docs/Groupware.md (mailbox accounts, AI programs)
[^docs-usage]: docs/Usage.md (app passwords, AI programs)
[^mailai]: internal/control/mailai.go
[^op-pr-209]: "ownpanel PR #209: MCP access per mailbox (G7a)"
[^op-pr-211]: "ownpanel PR #211: connect AI programs by address and send from them (G7b)"
[^web-account]: web/src/account (the mailbox area)
[^connect-screen]: web/src/account/ConnectScreen.tsx
