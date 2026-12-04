---
type: Subsystem
title: Administration for AI programs and access tokens
description: "internal/mcp serves the administration's MCP endpoint at /api/mcp; admins' access tokens (oma_…) authenticate it and the administration API, and programs connected with OAuth (sesam's oauthserver plugin) authenticate /api/mcp, acting as their admin, read-only or read and change."
resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/mcp
tags: [mcp, tokens, api, permissions, ai]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-05T06:00:00Z }
sources:
  - id: mcp-handler
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mcp/handler.go
    title: internal/mcp/handler.go
  - id: control-tokens
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/tokens.go
    title: internal/control/tokens.go
  - id: actor-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go
  - id: api-tokens
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/api/tokens.go
    title: internal/api/tokens.go
  - id: store-tokens
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/store/tokens.go
    title: internal/store/tokens.go
  - id: control-oauth
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/oauth.go
    title: internal/control/oauth.go
  - id: issue-25
    resource: https://github.com/ownlabs-dev/ownmail/issues/25
    title: "Issue #25: OAuth sign-in for the admin MCP"
  - id: docs-mcp
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/MCP.md
    title: docs/MCP.md
---

# Role

AI programs and scripts manage the server with an admin's **access
token**: as `Authorization: Bearer oma_…` on every administration API
route and on the MCP endpoint `/api/mcp` (`internal/mcp`, mounted next to
`/api/` in `cmd/ownmail/http.go`). It is a different endpoint from the
mailbox's `/mcp` (`internal/mail/mcpd`, app passwords, mail content): the
administration's tools never read mail, the mailbox's never change the
server.[^mcp-handler] [^docs-mcp]

# Tokens

* Stored in `admin_tokens` (`adminTokenRow`): the hex SHA-256 of the
  token (unique), name, access `read` or `write`, expiry (nil: never),
  last use (written at most once a minute). The token itself is returned
  once by `CreateToken`.[^store-tokens] [^control-tokens]
* The prefix `oma_` tells them apart from app passwords (`op_…`).
* `TokenActor` gives an `Actor` with `Via: token`, the admin's id and
  `ReadOnly` for access `read`, and the admin's domains as they are now
  for an admin of some domains (see
  [Admins of some domains](/decisions/domain-admins.md)); a revoked, expired or orphaned token
  (admin removed: rows cascade) is `Unauthenticated` on the next
  request.[^control-tokens]
* Tokens are managed only by an admin signed in with a password
  (`needSession`), never with a token; the same holds for admins and the
  password. Changing the password does not revoke tokens (each belongs to
  one program; the list and the activity log show what exists).
* `needPerson` refuses every token, whatever its access, on the API and
  the tools alike: setting a mailbox password, making app passwords,
  switching "only app passwords", a password with a new mailbox or a kind
  change, import and export. `CreateMailboxWithRandomPassword` is the
  token's way to make a personal mailbox: a random password that is never
  shown.
* A write token may point forwarding or aliases at addresses outside
  this server's mail domains only when made with that allowed
  (`TokenOptions.MayForwardOutside`, API `may_forward_outside`; stored as
  `NoOutsideForwarding`, so tokens from before keep it allowed). `needInside`
  checks new targets of aliases (`CreateMailAlias`, `UpdateMailAlias`) and
  a mailbox's forwarding; targets set before may stay (#22).[^control-tokens]
* A read-only token's `CheckMailDomain` only reads (no activation). The activity log names the token ("… via token NAME").[^actor-go]

# Programs connected with OAuth

Connectors that cannot send a header (claude.ai, ChatGPT) sign in
instead (#25).[^issue-25] The authorization server is sesam's
`oauthserver` plugin on a sesam instance of its own, made for the current
mail host and made again when it changes (`Service.oauth`): issuer
`https://<host>/api/oauth`, endpoints below `/api/oauth/oauth2/`
(authorize, token, revoke, register; the rest of sesam's handler is not
served), resource `https://<host>/api/mcp`, one scope `admin`. The
well-known documents carry the paths `/api/oauth` and `/api/mcp`, so they
do not collide with the root ones of the mailboxes' authorization server
(`internal/mail/oauth`). `/api/mcp` answers `401` with `resource_metadata`
for discovery.[^control-oauth]

* The authorize endpoint learns who is signed in from the
  administration's cookie: `api.Server.OAuthHandler` passes the session
  secret, and `sesam.WithCurrent` hands the session to the plugin.
  Sign-in and consent are the administration's pages: `/admin/?return_to=`
  (followed back only to the authorize endpoint) and `/admin/?request=`,
  which uses OwnMail's own API (`/api/connect/...`, password session
  only), not the plugin's consent endpoints.
* What a program may do is not its scope but the grant chosen on the
  consent page (`admin_oauth_grants`, unique per admin and client: access
  `read`/`write`, `MayForwardOutside`), as for tokens. `OAuthActor` maps
  a token (plugin `Verify` for the resource) to the admin by
  `auth_user_id` and the grant; no grant, no access. The actor has
  `Via: oauth`, which `needPerson` and `needSession` treat like a token;
  the activity log says "… via program NAME" (the name the program gives
  itself, cleaned).
* Self-registration (RFC 7591) is on, for ChatGPT and older clients, at
  most 20 per client address and hour; self-registered programs nobody
  agreed to are removed after a day (`pruneOAuthClients`, with the
  plugin's expired rows). Client ID metadata documents work too.
* Disconnecting (`DisconnectProgram`) revokes the consent and every token
  of the program for that admin and drops the grant. Tokens are bound to
  the resource, so a new mail host needs connecting again.[^control-oauth]

# Permission checks

They stay in `internal/control`: `administers()` and `needMailWrite` refuse
a read-only actor with Forbidden; `needAdminRead` lets it read.
`internal/api.bearerActor` and `internal/mcp.authenticate` only resolve
the token; a header with a token that does not work is `401` with
`WWW-Authenticate: Bearer`, never "nobody". Bearer requests skip the CSRF
header (no browser sends a token by itself); `/api/mcp` never accepts the
cookie and refuses browsers' cross-site requests.[^api-tokens] [^mcp-handler]

# Tools

The tools sit on `internal/control`. Left out on purpose:

* tools that wrote DNS (`set_up_mail_records`, `set_up_mail_host_spf`,
  `point_mail_host_at_server`): see [OwnMail never writes DNS](/decisions/never-write-dns.md);
* passwords in either direction: no mailbox password, no new app password;
  `create_mailbox` gives a personal mailbox a random password nobody knows;
* import and export (another account's password, all mail);
* the restore tool and backup exclusion: they come with backups.

Added in OwnMail: `get_mail_traffic` (read only, hourly counts of the
last 24 hours or 7 days, never addresses or content; #47). The counts are
the whole server's, so only admins of the whole server read them
(`needAdminRead`); an admin of some domains is refused.[^docs-mcp]

There is no OAuth sign-in for the administration; programs that need it
can use tokens with a header.[^docs-mcp]

The SDK's DNS rebinding protection is off: behind a reverse proxy on the
same machine every request would look like rebinding, and a rebinding page
cannot send the token.[^mcp-handler]

[^mcp-handler]: internal/mcp/handler.go
[^control-tokens]: internal/control/tokens.go
[^actor-go]: internal/control/actor.go
[^api-tokens]: internal/api/tokens.go
[^store-tokens]: internal/store/tokens.go
[^control-oauth]: internal/control/oauth.go
[^issue-25]: https://github.com/ownlabs-dev/ownmail/issues/25
[^docs-mcp]: docs/MCP.md
