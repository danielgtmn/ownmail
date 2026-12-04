---
type: Core Concept
title: Nearly full mailboxes
description: At 90 % of its quota a mailbox gets one mail from the mail service (again only after it fell below 85 %), remembered in mail.db's quota_warnings; the mailbox area shows a notice and the administration marks it Nearly full or Full.
tags: [mail, quota, mailbox, self-service, notifications]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-05T23:00:00Z }
sources:
  - id: quota-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/config/quota.go
    title: internal/mail/config/quota.go (the marks, NearlyFull and RoomAgain)
  - id: quotawarn-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/server/quotawarn.go
    title: internal/mail/server/quotawarn.go (the check and the mail's text)
  - id: storage-quotawarn
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/storage/quotawarn.go
    title: internal/mail/storage/quotawarn.go (table quota_warnings)
  - id: control-mailboxes
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/mailboxes.go
    title: internal/control/mailboxes.go (usage.nearly_full)
  - id: web-mail-rules
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/web/src/modules/mail/rules.ts
    title: web/src/modules/mail/rules.ts (fullness)
  - id: web-account-rules
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/web/src/account/rules.ts
    title: web/src/account/rules.ts (storageNotice)
  - id: issue-82
    resource: https://github.com/ownlabs-dev/ownmail/issues/82
    title: "Issue #82: warn when a mailbox is nearly full"
  - id: docs-usage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md, Nearly full mailboxes
---

# The marks

A mailbox with a quota is nearly full from `config.NearlyFullPercent` (90)
of it and has room again below `config.RoomAgainPercent` (85); without a
quota it is never full.[^quota-go] The gap keeps a mailbox that hovers at
the mark (one message in, one deleted) from being told again and again.
The mail service, the control plane and the account API all use
`config.NearlyFull`, so there is one threshold; the web interface only
reads the flag (`usage.nearly_full` in the administration,
`nearly_full` in `/account/api/me`) and adds "Full" itself when the usage
reaches the quota.[^control-mailboxes] [^web-mail-rules] [^web-account-rules]

# The mail

The mail service checks the quota, because it knows the usage
(`mailboxes.used_bytes` in `mail.db`) and every way mail gets in (SMTP,
submission, imports, IMAP, calendars) ends there. `checkQuotas` runs in
`Server.Run` once a minute and right after each configuration push, so a
lowered quota is seen at once.[^quotawarn-go] A mailbox newly at the mark
gets one plain-text mail from `no-reply@<mail host>` (name "OwnMail",
`Auto-Submitted: auto-generated`), stored straight into its INBOX with
`storage.Append`, past filters, forwarding and sending limits; then a row
in `quota_warnings` (id = storage id) remembers it, so a restart sends
nothing. The row is deleted once the mailbox has room again (or with the
mailbox, `DeleteMailbox`), so the next time it is told again. A mailbox so
full that the mail does not fit (`ErrOverQuota`) is not marked and gets it
in a later round once it fits.[^storage-quotawarn]

The text is in the language the mailbox's person chose in the mailbox
area (`storage.Store.Language`, English until then): a small catalog
`nearlyFullTexts` in `quotawarn.go` (see
[Languages of the web interface](/conventions/languages.md)), with sizes
written for the language ("1,5 GB" in German), one line per paragraph so
mail programs wrap it.

Admins are not mailed about it (see
[Mails to administrators](/concepts/notifications.md)); they see the
status in the list of a domain, on the mailbox's page and in the sidebar
(a blocked mailbox's "Can't send" wins there). Showing the quota to mail
programs (IMAP QUOTA) is not part of this.[^issue-82] [^docs-usage]

[^quota-go]: internal/mail/config/quota.go (the marks, NearlyFull and RoomAgain)
[^quotawarn-go]: internal/mail/server/quotawarn.go (the check and the mail's text)
[^storage-quotawarn]: internal/mail/storage/quotawarn.go (table quota_warnings)
[^control-mailboxes]: internal/control/mailboxes.go (usage.nearly_full)
[^web-mail-rules]: web/src/modules/mail/rules.ts (fullness)
[^web-account-rules]: web/src/account/rules.ts (storageNotice)
[^issue-82]: "Issue #82: warn when a mailbox is nearly full"
[^docs-usage]: docs/Usage.md, Nearly full mailboxes
