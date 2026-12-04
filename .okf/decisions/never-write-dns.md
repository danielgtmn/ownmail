---
type: Decision
title: OwnMail never writes DNS
description: Records are listed and checked, never written; there is no DNS provider connection.
tags: [decision, dns]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: issue-1
    resource: https://github.com/ownlabs-dev/ownmail/issues/1
    title: "Issue #1: Run on its own (Admin API)"
  - id: mailrecords
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/mailrecords.go
    title: internal/control/mailrecords.go
  - id: pr-2
    resource: https://github.com/ownlabs-dev/ownmail/pull/2
    title: "PR #2: run on its own with sign-in, administration and DNS records"
---

# Decision

OwnMail tells the person which DNS records to enter at their DNS provider
and checks them; it never changes DNS itself.[^issue-1] [^mailrecords]

# Why

Issue #1 sets it as part of the contract for running on its own, without
recording more. What follows from it: the panel the mail service came from wrote records
through a DNS
provider connection (Hetzner Cloud); without one, OwnMail stores no
provider tokens and works with any DNS provider, at the cost of the person
entering the records once by hand.[^issue-1]

# Consequences

* `internal/dns` is lookups only (authoritative nameservers first).
* The routes that wrote DNS there (`POST …/records`, `host-spf`,
  `host-address`) are gone; `can_apply` stays false in the JSON.[^pr-2]
* Domains become active when their MX points here, checked by the sync loop.
  See [DNS records to enter](/concepts/dns-records-to-enter.md).

[^issue-1]: "Issue #1: Run on its own (Admin API)"
[^mailrecords]: internal/control/mailrecords.go
[^pr-2]: "PR #2: run on its own with sign-in, administration and DNS records"
