---
type: Project Overview
title: OwnMail at a glance
description: What OwnMail is, how it runs, where it came from, and where to start reading this bundle.
resource: https://github.com/ownlabs-dev/ownmail
tags: [overview, architecture]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T14:00:00Z }
stale_after: 2027-03-01
sources:
  - id: readme
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/README.md
    title: README.md
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md (layout, rules, workflow)
    last_modified: 2026-11-30
  - id: serve-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/cmd/ownmail/serve.go
    title: cmd/ownmail/serve.go
  - id: issue-1
    resource: https://github.com/ownlabs-dev/ownmail/issues/1
    title: "Issue #1: Run on its own: state, sign-in, web interface, DNS records to enter"
  - id: commit-move
    resource: https://github.com/ownlabs-dev/ownmail/commit/6bba17a
    title: "Commit 6bba17a: feat: move the mail service out of ownpanel"
---

# Overview

OwnMail is a self-hosted mail server written in Go, built as the module
`github.com/ownlabs-dev/ownmail` and licensed AGPL-3.0. It receives, stores,
filters and sends mail for the person's own domains and offers calendars,
contacts (CalDAV/CardDAV) and an MCP endpoint per mailbox for AI programs.
It runs no Postfix, Dovecot or other mail product next to it.[^readme]

The mail service, argon2id hashing and the mail-program setup were moved
out of [ownpanel](https://github.com/danielgtmn/ownpanel) as of its commit
`d1ecc10c`, with the module path changed; stored-format strings keep their
ownpanel names.[^commit-move] See
[Split out of ownpanel](/decisions/split-out-of-ownpanel.md).

# One process

`ownmail serve` is one binary and one process with two parts:[^serve-go] [^agents]

| Part | Package | Role |
|------|---------|------|
| mail service | `internal/mail/server` | SMTP 25, submission 587/465, IMAP 993, ManageSieve 4190, queue, filters, calendars, contacts, the mailbox's own account, MCP; data in `<data>/mail` |
| control plane | `internal/control` | the desired state in `<data>/ownmail.db`, admins and sessions, DNS records to enter, the mail host's certificate; pushes the complete configuration over `<data>/run/admin.sock` |
| HTTP listener | `cmd/ownmail/http.go` | `-listen` (`:8080`, plain HTTP behind a reverse proxy): administration API, the web interface (administration at `/admin/`, mailbox area at `/`), the mail service's web paths, the ACME challenge, mail-program settings |

OwnMail shows the DNS records to enter at the person's DNS provider and
checks them; it never writes DNS.[^issue-1] See
[DNS records to enter](/concepts/dns-records-to-enter.md).

# Running

Generic for any Docker server: the root `docker-compose.yml` (OwnMail plus
a small Caddy in front for HTTPS on the web interface; the compose file
takes care of the mail ports' certificate), documented in `docs/Docker.md`;
a plain server with systemd in `docs/systemd.md`; Coolify as one option in
`deploy/coolify/` and `docs/Coolify.md`. See
[Packaging and deployment](/subsystems/packaging.md).

# Where to read next

* [Components](/architecture/components.md) and [Request flow](/architecture/request-flow.md).
* [Admins, sessions and the setup code](/concepts/admins-and-sessions.md): admins of the whole server or of some domains, and how the first admin is made.
* [Stored-format names](/concepts/stored-format-names.md) and [Sealed secrets](/concepts/secrets.md): the strings that must never change.
* [Conventions](/conventions/index.md) and [Decisions](/decisions/index.md).

[^readme]: README.md
[^commit-move]: Commit 6bba17a: feat: move the mail service out of ownpanel
[^serve-go]: cmd/ownmail/serve.go
[^agents]: AGENTS.md (layout, rules, workflow)
[^issue-1]: Issue #1: Run on its own: state, sign-in, web interface, DNS records to enter
