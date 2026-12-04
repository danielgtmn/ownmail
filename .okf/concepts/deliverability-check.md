---
type: Core Concept
title: Checking delivery from outside
description: A test message from a domain to an auto-answering checking service (default Port25's verifier) whose answer the mail service takes in at ownmail-check-<token>@<domain>, and a lookup of the server's public addresses in sender blocklists on the health page and as a notice.
tags: [mail, deliverability, dns, blocklists, health]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T18:00:00Z }
sources:
  - id: deliverability-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/deliverability.go
    title: internal/control/deliverability.go
  - id: checkreply
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/checkreply/checkreply.go
    title: internal/mail/checkreply/checkreply.go (reading the answer)
  - id: smtpd-checkreply
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/smtpd/checkreply.go
    title: internal/mail/smtpd/checkreply.go (taking the answer in)
  - id: listed-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/filter/listed.go
    title: internal/mail/filter/listed.go (the server's addresses in blocklists)
  - id: api-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/config/api.go
    title: internal/mail/config/api.go (CheckReply, ListedResult, admin socket paths)
  - id: issue-20
    resource: https://github.com/ownlabs-dev/ownmail/issues/20
    title: "Issue #20: check deliverability from outside"
  - id: docs-usage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md, Checking delivery
---

# Why from outside

The [DNS records](/concepts/dns-records-to-enter.md) can all be right and
mail still fail elsewhere: a signature broken on the way, a relay not in
the SPF record, an address on a blocklist. Only another server can say how
it saw a message, so OwnMail asks one (#20).[^issue-20] The choice was an
auto-answering checking service over "send to an address you enter and
look there yourself": the result comes back into the administration
without anyone reading headers, at the price of depending on a third
party; the address is a setting, so another service that answers the same
way can take over.[^deliverability-go]

# The test message

`StartDeliverabilityCheck` (domain admins for their domains, not with
read-only access, only for active domains, at most once a minute per
domain) sends through the ordinary `POST /send` a message from
`ownmail-check-<token>@<domain>` (`config.CheckReplyPrefix`, token 32 hex
characters from `crypto/rand`) to the checking service
(`mail_check_service` in the settings table, empty for
`check-auth@verifier.port25.com`). `/send` signs it with the domain's key
and queues it with that address as envelope sender too, so it leaves like
any mail of the domain, through the relay if one is set. The token, the
time and the service are kept in the settings table under
`mail_check:<domain>` (dropped when the domain is deleted), so a result
survives a restart.[^deliverability-go]

# The answer

The SMTP server accepts mail to an address of that exact form at any of
its domains before resolving it, so a catch-all does not swallow it and no
mailbox is needed (`session.checkTo`). `internal/mail/checkreply` reads the
first text part (1 MiB message limit): summary lines like `SPF check:
pass` (Port25's format), else `spf=`/`dkim=`/`dmarc=`/`iprev=` from a
quoted Authentication-Results header; at most 20 results, the text cut to
16 KiB. `mail.db` keeps it in `check_replies` (the first answer per token,
30 days, 20 per domain).[^smtpd-checkreply] [^checkreply] Anyone can send
to such an address, so the control plane only shows the answer whose
token it sent last (`GET /check-replies?domain=`); without one after 15
minutes the state is `no_answer`. Each result gets a state: SPF, DKIM and
DMARC `pass` ok, `none`/`neutral` warning, anything else error; the spam
verdict `ham`/`spam`; names of the sender `pass` or warning; unknown checks
are shown as the service names them.[^deliverability-go]

# Blocklists

`POST /checks/listed` looks the server's public addresses up in the
Spamhaus zones of the spam check settings (so a DQS key is used;
`zen.spamhaus.org` without one) and in `config.SenderBlocklists`
(SpamCop, PSBL, Mailspike), with the mail service's resolver, the one the
lists see; IPv6 only in Spamhaus. An answer in 127.255.255.0/24 is a
refusal, any other 127.x answer a listing.[^listed-go] The control plane
caches the result for 30 minutes (`listedCache`) and shows it as the health
check `listed`; a listed address is the
[notice](/concepts/notifications.md) `listed:<address>` for the admins of
the whole server. While a relay is set, receivers never see these
addresses: a listing is only shown, not mailed.[^deliverability-go]

# Where

Domain settings, section "Delivery check" (asks again every 10 seconds
while waiting); the checking service under Settings → Sending; API `GET`
and `POST /api/mail/domains/{domain}/deliverability`, `mail_check_service`
in `PUT /api/settings`; MCP tools `check_deliverability` and
`get_deliverability_check`.[^docs-usage]

[^deliverability-go]: internal/control/deliverability.go
[^checkreply]: internal/mail/checkreply/checkreply.go
[^smtpd-checkreply]: internal/mail/smtpd/checkreply.go
[^listed-go]: internal/mail/filter/listed.go
[^issue-20]: https://github.com/ownlabs-dev/ownmail/issues/20
[^docs-usage]: docs/Usage.md, Checking delivery
