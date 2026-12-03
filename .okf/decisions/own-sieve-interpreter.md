---
type: Decision
title: Own Sieve interpreter for mail filters
description: Mail filters and out-of-office use a Sieve interpreter written for the project, because the available Go library lacked needed extensions and limits.
tags: [decision, mail, sieve]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T12:00:00Z }
sources:
  - id: op-commit-sieve
    resource: https://github.com/danielgtmn/ownpanel/commit/df64c9c
    title: "ownpanel commit df64c9c: feat(email): filters and out-of-office with an own Sieve interpreter and ManageSieve"
  - id: op-commit-sieve-hardening
    resource: https://github.com/danielgtmn/ownpanel/commit/7e3383e
    title: "ownpanel commit 7e3383e: fix(email): harden filter delivery, out-of-office and regular expressions"
  - id: match-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/sieve/match.go
    title: internal/mail/sieve/match.go
  - id: rules-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/rules/rules.go
    title: internal/mail/rules/rules.go
---

# Decision

The project implements Sieve (`internal/mail/sieve`) and ManageSieve
(`internal/mail/managesieve`) itself; this was decided and built in
ownpanel (issue #87) and moved here unchanged.[^op-commit-sieve]

# Why

The existing Go Sieve library lacked vacation, date, include, duplicate,
spamtest and cost/time limits, all needed for out-of-office, forwarding and
safe filtering on a shared server.[^op-commit-sieve]

# Consequences

* Limits are ours to enforce: `:regex`/`:matches` look at most at 64 KiB of
  a value, a regular expression compiles to at most 2000 instructions with
  counted repetitions up to 50, and each match is charged against a cost
  budget.[^match-go] [^op-commit-sieve-hardening]
* Filters run once per recipient at every local delivery, after spam
  checks; delivery stores to every mailbox before forwards and replies, so
  retries repeat nothing.[^op-commit-sieve] [^op-commit-sieve-hardening]
* Out-of-office replies go only to confirmed senders (SPF pass or aligned
  DKIM pass), to avoid backscatter.[^op-commit-sieve-hardening]
* The managed script keeps the name `ownpanel` (see
  [Stored-format names](/concepts/stored-format-names.md)).[^rules-go]

[^op-commit-sieve]: "ownpanel commit df64c9c: feat(email): filters and out-of-office with an own Sieve interpreter and ManageSieve"
[^match-go]: internal/mail/sieve/match.go
[^op-commit-sieve-hardening]: "ownpanel commit 7e3383e: fix(email): harden filter delivery, out-of-office and regular expressions"
[^rules-go]: internal/mail/rules/rules.go
