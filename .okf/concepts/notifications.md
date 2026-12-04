---
type: Core Concept
title: Mails to administrators
description: OwnMail mails admins when something needs them (certificate, disk, backups); a problem is mailed when it starts and weekly while it lasts, kept in the notices table, sent from no-reply at the mail host.
tags: [notifications, mail, backups, operations]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T15:00:00Z }
sources:
  - id: notify-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/notify.go
    title: internal/control/notify.go
  - id: store-notices
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/store/notices.go
    title: internal/store/notices.go (table notices, row in repos.go)
  - id: send-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/server/send.go
    title: internal/mail/server/send.go (POST /send accepts the mail host as sender)
  - id: issue-24
    resource: https://github.com/ownlabs-dev/ownmail/issues/24
    title: "Issue #24: notifications by mail, with the decisions in its comments"
  - id: docs-usage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md, Mails to administrators
---

# What is mailed

`RunNotifications` (started by `ownmail serve` next to `Run` and
`RunBackups`) runs a round every hour and right after each backup run. A
round lists what is wrong now: the mail host's certificate expires within
`certWarnBefore` (14 days) or has expired; the mail service's disk has less
than twice the free space it needs to accept mail (`Status.DiskFreeBytes`,
`DiskMinFreeBytes`); a backup target's newest run failed (not one cut off
by a stop); a target had no good backup for longer than its alert
days.[^notify-go]

Not yet (the second part of [#24][^issue-24]): blocked mailboxes, DNS
records that stop matching, a domain's own name for mail programs, admins
of some domains, and a switch per admin.

# When

Each problem has an id (`certificate`, `disk`, `backup-failed:<target>`,
`backup-overdue:<target>`), kept in the table `notices` with when it was
first and last mailed.[^store-notices] A new problem is mailed at once; one
that lasts again after 7 days (with "since"); one that is over is deleted
without a mail, so it is mailed again if it comes back. A kind that could
not be checked (the mail service did not answer) is not over. What a round
finds goes out as one mail per admin. A notice nobody could be mailed
(no mail host name, no mail service, sending failed) is not stored and is
tried again next round.[^notify-go]

# Who and how

Admins of the whole server (`DomainsOnly` false), at their sign-in
address; not the postmaster address. The control plane sends through the
mail service's `POST /send` as `no-reply@<mail host>`: the service accepts
a sender at the mail host's name besides the mail domains, unsigned (the
mail host has no DKIM key; its SPF record, checked on the status page,
covers it).[^send-go] Plain text, English, with a link to the page in the
administration. Every mail sent is an activity entry `notice.sent` (target
the admin, detail the titles).[^notify-go] [^docs-usage]

[^notify-go]: internal/control/notify.go
[^store-notices]: internal/store/notices.go (table notices, row in repos.go)
[^send-go]: internal/mail/server/send.go (POST /send accepts the mail host as sender)
[^issue-24]: Issue #24: notifications by mail, with the decisions in its comments
[^docs-usage]: docs/Usage.md, Mails to administrators
