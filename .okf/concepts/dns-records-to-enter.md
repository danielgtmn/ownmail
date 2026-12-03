---
type: Core Concept
title: DNS records to enter
description: OwnMail lists every record a domain needs, checks it at the authoritative nameservers and shows its state, but never writes DNS.
tags: [dns, mail, records]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T16:00:00Z }
sources:
  - id: mailrecords
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/control/mailrecords.go
    title: internal/control/mailrecords.go
  - id: records-section
    resource: https://github.com/danielgtmn/ownmail/blob/main/web/src/modules/mail/RecordsSection.tsx
    title: web/src/modules/mail/RecordsSection.tsx
  - id: cloudflare
    resource: https://github.com/danielgtmn/ownmail/blob/main/internal/dns/cloudflare.go
    title: internal/dns/cloudflare.go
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
fine), and optionally SRV for submissions and IMAPS, autoconfig and
autodiscover CNAMEs and CalDAV/CardDAV SRV with TXT `path=/dav/`. With every
domain it also lists the mail host's own A/AAAA and SPF records, plus a hint
for the reverse name (PTR) of the server's addresses, which only the
hoster can set.[^mailrecords]

# Needed or optional

A record is needed when mail is not delivered, accepted or trusted without
it. The names programs look up to set themselves up (the SRV records of
RFC 6186 and RFC 6764, autoconfig, autodiscover) are `optional`: they do
not count as work left, and the web interface groups them, closed, under
"For setting up mail programs" with how many are set up; their rows say
"Recommended" until they are.[^mailrecords] [^records-section] This is why
hosted mail such as Google's asks for only MX, SPF, DKIM and DMARC: the
records of its servers live in its own DNS, and its programs know the
servers, so nothing has to be looked up at the person's domain.

The `autoconfig` and `autodiscover` CNAMEs only help when the reverse proxy
has a certificate for those names; see [Packaging](/subsystems/packaging.md).

A domain with an [own name for mail programs](/concepts/own-name-for-mail-programs.md)
gets its record too (CNAME to the mail host, or A/AAAA with the server's
addresses), optional like the others; the SRV records for submissions and
IMAPS name it once it is in use (one to the mail host still counts as ok).

Each record has name, type, value, a TTL suggestion (3600) and a live state
`ok`, `missing`, `different` (with what was found) or `unknown` when a
lookup failed. `can_apply` stays in the JSON, always false, with an
`apply_note`, so the web module ported from ownpanel shows "enter these at
your DNS provider".[^pr-2]

# Cloudflare's proxy

A record set to "Proxied" at Cloudflare answers with Cloudflare's addresses,
and the proxy passes only web traffic, so a proxied mail server name means
no mail and no mail programs. OwnMail keeps Cloudflare's published address
ranges in code and, when the mail server name, `autoconfig` or
`autodiscover` answer with them, tells the person to set the record to
"DNS only" (grey cloud); it can tell even before the server's addresses are
known. The health check of the mail server name carries
`cause: "cloudflare_proxy"` for the web interface's sentence. Detection by
addresses needs no lookup of the nameservers. The ranges change rarely;
update them from cloudflare.com/ips when they do.[^cloudflare] [^mailrecords]

An A or AAAA record of the mail server name of a kind the server has no
address of is not optional: it leads elsewhere and has to be removed.[^mailrecords]

# Lookups

Lookups ask the domain's authoritative nameservers directly, so a record
just entered is seen at once, and fall back to the system resolver.[^dns-pkg]

# Not listed

`_mta-sts` and TLS-RPT records are not listed because MTA-STS is not built.[^pr-2]

[^mailrecords]: internal/control/mailrecords.go
[^issue-1]: "Issue #1: Run on its own"
[^pr-2]: "PR #2: run on its own with sign-in, administration and DNS records"
[^dns-pkg]: internal/dns (lookups only)
[^records-section]: web/src/modules/mail/RecordsSection.tsx
[^cloudflare]: internal/dns/cloudflare.go
