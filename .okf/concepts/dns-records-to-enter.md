---
type: Core Concept
title: DNS records to enter
description: OwnMail lists every record a domain needs, checks it at the authoritative nameservers and shows its state, but never writes DNS.
tags: [dns, mail, records]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T12:00:00Z }
sources:
  - id: mailrecords
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/mailrecords.go
    title: internal/control/mailrecords.go
  - id: dns-pkg
    resource: https://github.com/danielgtmn/ownmail/tree/main/internal/dns
    title: internal/dns (lookups only)
  - id: issue-1
    resource: https://github.com/danielgtmn/ownmail/issues/1
    title: "Issue #1: Run on its own"
  - id: pr-2
    resource: https://github.com/danielgtmn/ownmail/pull/2
    title: "PR #2: run on its own with sign-in, administration and DNS records"
---

# Rule

OwnMail knows which records a mail domain needs, lists them for the person
to enter at their DNS provider and checks them. It **never writes DNS**:
there is no DNS provider connection, and `internal/dns` is only the lookup
part of ownpanel's package.[^mailrecords] [^issue-1] [^pr-2]

# The records

`GET /api/mail/domains/{domain}/records` lists, per domain: MX, SPF (`mx`
inserted into an existing SPF record), DKIM, DMARC (an existing policy is
fine), SRV for submissions and IMAPS, and optionally autoconfig and
autodiscover CNAMEs and CalDAV/CardDAV SRV with TXT `path=/dav/`. With every
domain it also lists the mail host's own A/AAAA and SPF records, plus a hint
for the reverse name (PTR) of the server's addresses, which only the
hoster can set.[^mailrecords]

Each record has name, type, value, a TTL suggestion (3600) and a live state
`ok`, `missing`, `different` (with what was found) or `unknown` when a
lookup failed. `can_apply` stays in the JSON, always false, with an
`apply_note`, so the web module ported from ownpanel shows "enter these at
your DNS provider".[^pr-2]

# Lookups

Lookups ask the domain's authoritative nameservers directly, so a record
just entered is seen at once, and fall back to the system resolver.[^dns-pkg]

# Not listed

`_mta-sts` and TLS-RPT records are not listed because MTA-STS is not built.[^pr-2]

[^mailrecords]: internal/control/mailrecords.go
[^issue-1]: "Issue #1: Run on its own"
[^pr-2]: "PR #2: run on its own with sign-in, administration and DNS records"
[^dns-pkg]: internal/dns (lookups only)
