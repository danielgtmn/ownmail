---
type: Core Concept
title: Admins, sessions and the setup code
description: "Admins of the whole server or of some domains; cookie sessions with lifetimes and sign-in limits; the first admin needs the one-time setup code from the log."
tags: [auth, admins, sessions, security]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T16:00:00Z }
sources:
  - id: signin-go
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/signin.go
    title: internal/control/signin.go (sesam, limits, moving admins over)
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

# Two kinds of admins

An admin manages the whole server (`Actor.Admin`) or only some mail
domains (`admins.domains_only`, the domains in `admin_domains`, loaded with
every session and token actor). The first admin and every admin from
before manage the whole server. Mailbox owners are not admins and never act
through the admin API.[^actor-go] See
[Admins of the whole server and admins of some domains](/decisions/domain-admins.md).

# Admins

`admins` rows hold the e-mail address (lowercased, unique), `PasswordAt`
and `auth_user_id`, the admin's user in
[sesam](https://github.com/danielgtmn/sesam), which keeps the argon2id
password hash, the sessions and the failed-attempt counters in its `auth_*`
tables of `ownmail.db`. A password change ends the admin's other sessions.
The last admin of the whole server cannot be deleted or limited to some
domains; removing an admin removes their sesam user and with it their
sessions, and their domains. See
[Sign-in with sesam](/decisions/sesam-sign-in.md).[^repos-go] [^auth-go] [^signin-go]

Admins from before sesam are moved at start: the hash is imported as it
is, running sessions are copied (sesam stores the same SHA-256 of the same
cookie value), access tokens stay; `admins.password_hash` and the old
`sessions` table are then unused.[^signin-go]

# First run

While no admin exists, a one-time **setup code** (24 symbols from an
alphabet without look-alikes, grouped by four) lives in memory and is
printed to the log at start, pointing to `/admin/`; a restart before setup prints a new one.
`POST /api/setup` with `{code, email, password}` creates the first admin;
once one exists it answers `Conflict`. The code is the only secret that is
logged on purpose: whoever reads the log runs the server anyway.[^auth-go]

# Sessions

* sesam stores the hex SHA-256 of the cookie value, so the database never
  holds a usable session.[^signin-go]
* Idle timeout 3 days, lifetime 30 days; last use written at most once a
  minute; ended sessions and old counters removed hourly.[^auth-go]
* Cookie `__Host-ownmail_session` (Secure, `Path=/`, no Domain) unless the
  request is for `localhost`/a loopback address or `-insecure-http` is set,
  then `ownmail_session`.[^api-go] [^commit-sessions]
* Every changing request with a session needs `X-Ownmail-Request: 1`, and
  a request whose `Origin` is another host is refused.[^api-go]

# Sign-in limits

Failed attempts within a 15-minute window (starting at the first failure),
counted three ways in sesam's stored counters, so they survive a restart: per address and
client (5), per address over all clients (50), per client over all
addresses (20). The per-client limit only turns wrong attempts into "too
many attempts"; a correct password still signs in, so a shared client
address cannot lock everyone out. The per-address count is the one of
sesam's password plugin (and starts over on a correct password); the other
two are OwnMail's own, because sesam's per-client limit would refuse a
correct password too. At most 8 password checks run at once; an unknown
address is checked against a dummy hash so it takes as long as a wrong
password.[^auth-go] [^signin-go] [^commit-sessions]

# Local recovery

`ownmail admin reset-password [-data DIR] <email>` prints a new password
and ends every session of that admin. It works on the data directory, never
over the network.[^admin-go]

[^signin-go]: internal/control/signin.go (sesam, limits, moving admins over)
[^actor-go]: internal/control/actor.go
[^repos-go]: internal/store/repos.go (adminRow, sessionRow)
[^auth-go]: internal/control/auth.go
[^api-go]: internal/api/api.go (cookie, CSRF header)
[^commit-sessions]: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
[^admin-go]: cmd/ownmail/admin.go
