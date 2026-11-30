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

## Layout

```
internal/mail/        the mail service (server/ is the process, config/ the pushed configuration)
internal/mailsetup/   how mail programs connect, Apple setup profile
internal/passwd/      argon2id hashing
```

## Rules that are easy to break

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
- **Secrets** (passwords, app passwords, DKIM private keys, tokens) never
  appear in logs, events, API responses after creation or error messages.
- **New dependencies** need a good reason; prefer the standard library. Pin
  GitHub Actions to commit SHAs with a version comment.
- **UI text** describes the effect for the person, never the technology.

## Commands

```sh
go vet ./...
go test -race ./...
```

## Git

- `main` is protected: pull requests only, merged with a merge commit.
- Conventional Commits for every commit and PR title.
- Done means tested end to end; say explicitly what could not be tested.
