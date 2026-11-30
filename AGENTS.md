# AGENTS.md

Guidance for AI coding agents (and people) working on OwnMail.

## What this is

OwnMail is a self-hosted mail server in Go (SMTP, submission, IMAP,
ManageSieve, CalDAV/CardDAV, an MCP endpoint per mailbox). It was moved
out of [ownpanel](https://github.com/danielgtmn/ownpanel), where the panel
held the desired state and pushed it to the mail service over an admin
socket (`internal/mail/config`). OwnMail is becoming standalone: it gets its
own state, administration, web interface and the list of DNS records the
person enters at their DNS provider. It never changes DNS itself.

`ownmail serve` is one process: the mail service (`internal/mail/server`)
with its admin socket in `<data>/run/admin.sock`, and the control plane
(`internal/control`), which keeps the desired state in `<data>/ownmail.db`
and pushes the complete configuration to the mail service through
`internal/mail/config`, exactly like ownpanel did.

## Layout

```
cmd/ownmail/          entry point: serve, version, admin reset-password; flags with OWNMAIL_* env
internal/control/     the single place where operations and permission checks live
internal/api/         the administration HTTP API, one file per area (routes as ownpanel's /api/mail/...)
internal/store/       data in ablage repositories (repos.go): admins, sessions, mail state, settings
internal/dns/         DNS lookups only (authoritative nameservers); OwnMail never writes DNS
internal/webui/       serves the embedded web interface (build tag webui; dist/ is built from web/)
web/                  the web interface: React + Vite, ported from ownpanel (see web/AGENTS.md)
internal/timeouts/    time limits of the HTTP server
internal/mail/        the mail service (server/ is the process, config/ the pushed configuration)
internal/mailsetup/   how mail programs connect, Apple setup profile
internal/passwd/      argon2id hashing
```

## Rules that are easy to break

- **Permissions are checked only in `internal/control`.** Every operation
  takes the acting `Actor`; the API only translates. There is one role:
  signed-in admins manage everything. Mailbox owners never act through the
  API; they use the mail service's self-service (`/account/api/`).
- **Schema changes** are changes to the row structs in
  `internal/store/repos.go`; ablage only adds tables, fields and indexes.
  No joins: batch-load related rows.
- **Purpose strings of sealed secrets are frozen.** DKIM keys, the app
  password key and blocklist access keys are sealed with panzerschrank and
  `<data>/secret.key`; their purposes (`"ownpanel dkim key"`,
  `"ownpanel mail app password key"`, `"ownpanel blocklist zone"`) are kept
  from ownpanel so its sealed values can be taken over. Never change them.

- **Stored formats keep their old names.** Strings such as
  `urn:ownpanel:sync:`, the HMAC labels (`"ownpanel app password\x00"`,
  `"ownpanel mcp grant\x00"`, `"ownpanel loop\x00"`, `"ownpanel directory\x00"`),
  the Sieve script name `ownpanel`, `ownpanel-mail-export` and
  `-//ownpanel//calendar//EN` are part of data and client caches that
  already exist. Never rename them, or existing mailboxes moved from
  ownpanel break (app passwords stop working, calendar programs resync).
- **Untrusted input** is everything from the network and every uploaded
  file. Keep size limits, strict parsing and `os.Root`; never shell out
  with user input.
- **Secrets** (passwords, app passwords, DKIM private keys, tokens, sessions) never
  appear in logs, events, API responses after creation or error messages.
  The one exception is the one-time setup code, printed to the log on
  purpose (it is useless once the first admin exists).
- **New dependencies** need a good reason; prefer the standard library. Pin
  GitHub Actions to commit SHAs with a version comment.
- **UI text** describes the effect for the person, never the technology.

## Commands

```sh
make test                      # go vet + go test
go test -race ./...            # what CI runs
cd web && npm ci && npm run lint && npm test -- --run && npm run build
make build                     # web build, then bin/ownmail with -tags webui
```

Node comes from nvm on the maintainer's machine: load it first
(`export NVM_DIR="$HOME/.nvm"; . "$NVM_DIR/nvm.sh"`). The web interface has
its own rules in [`web/AGENTS.md`](web/AGENTS.md); read both when you touch
`web/`. For UI changes, run `bin/ownmail serve` (see README, "Locally") and
click through the flow in a browser, light and dark, desktop and 375 px.

## Git

- `main` is protected: pull requests only, merged with a merge commit.
- Conventional Commits for every commit and PR title.
- Done means tested end to end; say explicitly what could not be tested.
