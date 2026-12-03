---
type: Core Concept
title: Stored-format names that keep "ownpanel"
description: Strings in stored data and client caches that still say ownpanel, why they stay, and which other ownpanel names are only cosmetic.
tags: [storage-format, compatibility, ownpanel]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T19:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, "Stored formats keep their old names"
    last_modified: 2026-11-30
  - id: commit-move
    resource: https://github.com/ownlabs-dev/ownmail/commit/6bba17a
    title: "Commit 6bba17a: feat: move the mail service out of ownpanel"
  - id: dav-storage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/storage/dav.go
    title: internal/mail/storage/dav.go (sync tokens)
  - id: config-account
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/config/account.go
    title: internal/mail/config/account.go (app password MAC)
  - id: oauth-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/oauth/oauth.go
    title: internal/mail/oauth/oauth.go (grant fingerprint)
  - id: deliver-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/deliver/deliver.go
    title: internal/mail/deliver/deliver.go (loop marker)
  - id: directory-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/dav/directory.go
    title: internal/mail/dav/directory.go
  - id: rules-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/rules/rules.go
    title: internal/mail/rules/rules.go (ScriptName)
  - id: transfer-file
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/transfer/file.go
    title: internal/mail/transfer/file.go (exportFormat)
  - id: davobj-files
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/davobj/files.go
    title: internal/mail/davobj/files.go (ProdID)
  - id: account-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/account/account.go
    title: internal/mail/account/account.go (self-service cookie and session)
  - id: mailsetup-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mailsetup/mailsetup.go
    title: internal/mailsetup/mailsetup.go (Apple profile identifiers)
  - id: repo-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/backup/repo/repo.go
    title: internal/backup/repo/repo.go (the backup format)
---

# Rule

The mail service was moved out of ownpanel unchanged, and its stored-format
strings keep their ownpanel names so existing data stays readable.[^commit-move]
**Never rename them**: mailboxes moved from ownpanel would break (app
passwords stop working, calendar programs resync everything).[^agents]

# Frozen

| String | Where | Breaks if renamed |
|--------|-------|-------------------|
| `urn:ownpanel:sync:` | DAV sync tokens | every calendar and contacts program resyncs[^dav-storage] |
| `urn:ownpanel:directory:` | the directory address book's sync token | the same[^directory-go] |
| `"ownpanel app password\x00"` | HMAC of app passwords | every app password stops working[^config-account] |
| `"ownpanel mcp grant\x00"` | fingerprint binding AI grants to the password hash | every connected AI program is cut off[^oauth-go] |
| `"ownpanel loop\x00"` | loop marker in forwarded mail | loops with mail already on its way[^deliver-go] |
| `"ownpanel directory\x00"`, `ownpanel-directory-<id>` | ids of directory cards | directory cards are replaced in every client[^directory-go] |
| Sieve script name `ownpanel` | the managed filter script | the managed rules are lost from view[^rules-go] |
| `ownpanel-mail-export` | format name of mailbox exports | old exports cannot be imported[^transfer-file] |
| `-//ownpanel//calendar//EN` | PRODID of generated calendar data | stored objects and client caches differ[^davobj-files] |
| `"ownpanel self-service session\x00"` | session fingerprint of the mailbox's own account | every mailbox is signed out[^account-go] |
| purpose strings | sealed secrets | see [Sealed secrets](/concepts/secrets.md) |
| `ownpanel-backup`, `ownpanel-backup/v1/…`, PAX records `OWNPANEL.ctime`/`.ino`/`.skipped` | the backup format on a target | no backup can be read any more, and ownpanel's targets neither[^repo-go] |

The first nine rows (ten strings) and the purpose strings are listed in
`AGENTS.md`; the self-service session fingerprint follows the same reasoning.[^agents]

# Still named ownpanel, not stored

These names are visible to clients but are not part of stored data. Renaming
them is possible, but check what it does first:[^account-go] [^mailsetup-go]

* the self-service cookie `__Host-ownpanel_mailbox` and the header
  `X-Ownpanel-Request` of the account API (renaming signs every mailbox
  out and changes what a mailbox web page must send);
* Apple setup profile identifiers `ownpanel.mail.…` and the
  `"ownpanel mail profile\x00"` hash behind them (a renamed identifier makes
  an installed profile look like a different one);
* the MCP server name `ownpanel-mail` and ManageSieve's `IMPLEMENTATION`
  `ownpanel`.

[^commit-move]: "Commit 6bba17a: feat: move the mail service out of ownpanel"
[^agents]: AGENTS.md, "Stored formats keep their old names"
[^dav-storage]: internal/mail/storage/dav.go (sync tokens)
[^directory-go]: internal/mail/dav/directory.go
[^config-account]: internal/mail/config/account.go (app password MAC)
[^oauth-go]: internal/mail/oauth/oauth.go (grant fingerprint)
[^deliver-go]: internal/mail/deliver/deliver.go (loop marker)
[^rules-go]: internal/mail/rules/rules.go (ScriptName)
[^transfer-file]: internal/mail/transfer/file.go (exportFormat)
[^davobj-files]: internal/mail/davobj/files.go (ProdID)
[^account-go]: internal/mail/account/account.go (self-service cookie and session)
[^mailsetup-go]: internal/mailsetup/mailsetup.go (Apple profile identifiers)
[^repo-go]: internal/backup/repo/repo.go (the backup format)
