---
type: Core Concept
title: A domain's own name for mail programs
description: Optional per domain, a name below the domain (e.g. mail.example.org) that mail programs connect to instead of the mail host, used only while its certificate is valid; the MX stays on the mail host.
tags: [mail, tls, dns, setup]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T17:00:00Z }
sources:
  - id: clienthost
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/clienthost.go
    title: internal/control/clienthost.go
  - id: mailtls
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/mailtls.go
    title: internal/control/mailtls.go (refreshOwnCerts)
  - id: server-tls
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/server/tls.go
    title: internal/mail/server/tls.go (certificate by SNI)
  - id: issue-29
    resource: https://github.com/ownlabs-dev/ownmail/issues/29
    title: "Issue #29: own name per domain for mail programs, with certificates"
  - id: docs-usage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md, own name for mail programs
---

# What it is

Each mail domain may name a host below itself (default suggestion
`mail.<domain>`) that its mail programs use instead of the mail host. People
see their own domain, and moving the domain to another server later changes
DNS only, not every device. Stored on the domain row as `ClientHost` and
`ClientHostRecord` (`cname` or `address`).[^clienthost]

# How it points here

* `cname`: a CNAME to the mail host; follows the server's addresses.
* `address`: A/AAAA with the server's addresses, so no other name shows up
  in the lookup (DNS filters often check CNAME targets too). The records
  list compares them exactly and shows them as different when the server's
  addresses change.[^clienthost]

The MX stays on the mail host: an MX must not point to a CNAME, and there is
one mail host for incoming mail.

# Certificate first

OwnMail obtains a certificate for the name like for the mail host (same
autocert manager, its host policy and `MailChallengeHandler` accept the own
names of active domains, HTTP-01 through the proxy's port 80, a back-off per
name; self-signed with `-tls internal`; with `-tls files` only if the files'
certificate covers the name).[^mailtls] They are pushed as
`config.Config.OtherCertificates`; the mail service presents one when the
SNI asks for a name it is valid for, else the mail host's.[^server-tls]

Device setup, autoconfig/autodiscover answers, the Apple profile, the
mailbox's own area (`config.Domain.ClientHost`, pushed only while valid) and
the SRV records name the own name **only while its certificate is valid**;
otherwise the mail host. So setting it never breaks programs while DNS is
still being changed. Calendars and contacts stay on the mail host. The
Apple profile keeps its identifiers from the mail host, so a downloaded
profile replaces the one installed before.[^clienthost]

# Limits

On Coolify with Traefik OwnMail cannot get the certificate (Traefik answers
every ACME challenge itself and the copy helper takes only the mail host's),
so the name is never used there. See [Packaging](/subsystems/packaging.md).

[^clienthost]: internal/control/clienthost.go
[^mailtls]: internal/control/mailtls.go (refreshOwnCerts)
[^server-tls]: internal/mail/server/tls.go (certificate by SNI)
[^issue-29]: "Issue #29: own name per domain for mail programs, with certificates"
[^docs-usage]: docs/Usage.md, own name for mail programs
