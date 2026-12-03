---
type: Decision
title: Sign-in in the browser with sesam
description: Admins and the mailbox area sign in through sesam (users, sessions, attempt counters in auth_* tables), as in ownpanel; OwnMail keeps its own cookies, request checks, limits and permission checks.
tags: [decision, auth, sessions, sesam]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T23:00:00Z }
sources:
  - id: signin-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/signin.go
    title: internal/control/signin.go
  - id: account-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/account/account.go
    title: internal/mail/account/account.go
  - id: sesam
    resource: https://github.com/ownlabs-dev/sesam
    title: sesam (authentication embedded in a Go app)
  - id: op-signin
    resource: https://github.com/danielgtmn/ownpanel/blob/main/internal/panel/signin.go
    title: ownpanel internal/panel/signin.go
---

# Decision

Browser sign-in uses [sesam](https://github.com/ownlabs-dev/sesam) v2, the
way ownpanel's panel does: sesam's Go API is called from OwnMail's own
handlers; sesam's HTTP handler is not mounted.[^signin-go] [^op-signin]

* **Admins** (`internal/control`): one sesam user per admin (the e-mail
  address), with the password plugin. `admins.auth_user_id` points at it;
  access tokens and the activity log keep using the admin's id. sesam
  lives in `ownmail.db`, next to OwnMail's tables (`store.Ablage`).[^signin-go]
* **Mailboxes** (`internal/mail/account`): sesam keeps only the sessions,
  in `mail.db`, so the mail service keeps its own data and still learns
  about mailboxes only from the pushed configuration. The mailbox is the
  sesam user whose username is its storage id; the password is checked by
  the mail service's own sign-in checker against the configuration (main
  password only), and `account_signins` holds the address and password
  fingerprint the sessions were opened with.[^account-go]

# Why

One maintained library for users, sessions and attempt counters in both
projects, with stored counters that survive restarts, and plugins for
what is planned: two-factor sign-in (`twofactor`, issue #16; in use for
admins, see [Admins, sessions and the setup code](/concepts/admins-and-sessions.md),
and for the mailbox area, see [Mailbox self-service](/concepts/mailbox-self-service.md)) and OAuth for the admin MCP (`oauthserver`,
issue #25).[^sesam]

# What stays OwnMail's

* Cookies (`__Host-` rules, names), the CSRF header and the same-origin
  check (`internal/api`, `internal/mail/account`).
* Permission checks: only in `internal/control`.
* The sign-in limits per address and client and per client: sesam's
  password plugin counts per account (used for the limit per address) and
  per client, but its per-client limit also refuses a correct password,
  and it has no limit per account and client. OwnMail counts those two on
  sesam's stored counters (`Limit`, `ResetLimit`, `UndoLimit`) and puts the
  plugin's per-client limit out of reach.[^signin-go]
* The first-run setup code (in memory, printed to the log).

# Moving over

At start, admins from before are moved: the argon2id hash is imported as
it is (same format), running sessions are copied (same hash of the same
cookie value), access tokens are untouched. Mailbox sessions cannot be
copied (they stored the hash of the raw bytes, sesam the hash of the
cookie text) and end once. See
[Admins, sessions and the setup code](/concepts/admins-and-sessions.md).[^signin-go] [^account-go]

[^signin-go]: internal/control/signin.go
[^account-go]: internal/mail/account/account.go
[^sesam]: sesam (authentication embedded in a Go app)
[^op-signin]: ownpanel internal/panel/signin.go
