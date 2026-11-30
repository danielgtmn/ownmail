---
type: Core Concept
title: Admins, sessions and the setup code
description: "One role: signed-in admins manage everything; cookie sessions with lifetimes and sign-in limits; the first admin needs the one-time setup code from the log."
tags: [auth, admins, sessions, security]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T14:00:00Z }
sources:
  - id: auth-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/auth.go
    title: internal/control/auth.go
  - id: actor-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go
  - id: api-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/api/api.go
    title: internal/api/api.go (cookie, CSRF header)
  - id: repos-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/store/repos.go
    title: internal/store/repos.go (adminRow, sessionRow)
  - id: admin-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/cmd/ownmail/admin.go
    title: cmd/ownmail/admin.go
  - id: commit-sessions
    resource: https://github.com/danielgtmn/ownmail/commit/bfeb417
    title: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
---

# One role

There is one role: every signed-in admin manages every domain, mailbox and
setting. `Actor.Admin` is true for every authenticated actor and is kept so
the checks read like ownpanel's. Mailbox owners are not admins and never act
through the admin API.[^actor-go] See
[One admin role](/decisions/one-admin-role.md).

# Admins

`admins` rows hold the e-mail address (lowercased, unique), an argon2id
hash (`internal/passwd`) and `PasswordAt`; sessions from before a password
change end. The last admin cannot be deleted.[^repos-go] [^auth-go]

# First run

While no admin exists, a one-time **setup code** (24 symbols from an
alphabet without look-alikes, grouped by four) lives in memory and is
printed to the log at start, pointing to `/admin/`; a restart before setup prints a new one.
`POST /api/setup` with `{code, email, password}` creates the first admin;
once one exists it answers `Conflict`. The code is the only secret that is
logged on purpose: whoever reads the log runs the server anyway.[^auth-go]

# Sessions

* The session id stored is the hex SHA-256 of the cookie value, so the
  database never holds a usable session.[^repos-go]
* Idle timeout 3 days, lifetime 30 days; last use written at most once a
  minute; ended sessions removed hourly.[^auth-go]
* Cookie `__Host-ownmail_session` (Secure, `Path=/`, no Domain) unless the
  request is for `localhost`/a loopback address or `-insecure-http` is set,
  then `ownmail_session`.[^api-go] [^commit-sessions]
* Every changing request with a session needs `X-Ownmail-Request: 1`, and
  a request whose `Origin` is another host is refused.[^api-go]

# Sign-in limits

Failed attempts within 15 minutes, counted three ways: per address and
client (5), per address over all clients (50), per client over all
addresses (20). The per-client limit only turns wrong attempts into "too
many attempts"; a correct password still signs in, so a shared client
address cannot lock everyone out. At most 8 password checks run at once; an
unknown address is checked against a dummy hash so it takes as long as a
wrong password.[^auth-go] [^commit-sessions]

# Local recovery

`ownmail admin reset-password [-data DIR] <email>` prints a new password
and ends every session of that admin. It works on the data directory, never
over the network.[^admin-go]

[^actor-go]: internal/control/actor.go
[^repos-go]: internal/store/repos.go (adminRow, sessionRow)
[^auth-go]: internal/control/auth.go
[^api-go]: internal/api/api.go (cookie, CSRF header)
[^commit-sessions]: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
[^admin-go]: cmd/ownmail/admin.go
