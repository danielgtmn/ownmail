---
type: Decision
title: Own Sieve interpreter for mail filters
description: Mail filters and out-of-office use a Sieve interpreter written for the project, because the available Go library lacked needed extensions and limits.
tags: [decision, mail, sieve]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T11:36:38Z }
sources:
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
the program the mail service came from and moved here unchanged.

# Why

The existing Go Sieve library lacked vacation, date, include, duplicate,
spamtest and cost/time limits, all needed for out-of-office, forwarding and
safe filtering on a shared server.

# Consequences

* Limits are ours to enforce: `:regex`/`:matches` look at most at 64 KiB of
  a value, a regular expression compiles to at most 2000 instructions with
  counted repetitions up to 50, and each match is charged against a cost
  budget.[^match-go]
* Filters run once per recipient at every local delivery, after spam
  checks; delivery stores to every mailbox before forwards and replies, so
  retries repeat nothing.
* Out-of-office replies go only to confirmed senders (SPF pass or aligned
  DKIM pass), to avoid backscatter.
* The managed script is named `ownmail`; scripts of the name an earlier
  version used are renamed when the mail service starts (see
  [Stored-format names](/concepts/stored-format-names.md)).[^rules-go]

[^match-go]: internal/mail/sieve/match.go
[^rules-go]: internal/mail/rules/rules.go
