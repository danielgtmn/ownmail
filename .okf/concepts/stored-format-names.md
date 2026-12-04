---
type: Core Concept
title: Stored-format names kept from an earlier version
description: Strings in stored data and client caches that keep the name of an earlier version, why they stay, which visible names were renamed with the old ones still read, and which were simply changed.
tags: [storage-format, compatibility]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T21:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, "Stored formats keep their old names"
    last_modified: 2026-11-30
  - id: commit-move
    resource: https://github.com/ownlabs-dev/ownmail/commit/6bba17a
    title: "Commit 6bba17a: the mail service moves into this repository"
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
    title: internal/mail/rules/rules.go (ScriptName, LegacyScriptName, Upgrade)
  - id: server-rules
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/server/rules.go
    title: internal/mail/server/rules.go (renameRulesScripts)
  - id: filter-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/filter/filter.go
    title: internal/mail/filter/filter.go (score header names)
  - id: sched-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/sched/sched.go
    title: internal/mail/sched/sched.go (own calendar values)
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

The mail service was moved into this repository unchanged, and its
stored-format strings keep the names of that earlier version (they contain
`ownpanel`) so existing data stays readable.[^commit-move] **Never rename
them**: mailboxes moved from the earlier version would break (app passwords
stop working, calendar programs resync everything).[^agents] Documentation
and UI text call them "names kept from an earlier version" and do not name
the earlier program otherwise.

# Frozen

| String | Where | Breaks if renamed |
|--------|-------|-------------------|
| `urn:ownpanel:sync:` | DAV sync tokens | every calendar and contacts program resyncs[^dav-storage] |
| `urn:ownpanel:directory:` | the directory address book's sync token | the same[^directory-go] |
| `"ownpanel app password\x00"` | HMAC of app passwords | every app password stops working[^config-account] |
| `"ownpanel mcp grant\x00"` | fingerprint binding AI grants to the password hash | every connected AI program is cut off[^oauth-go] |
| `"ownpanel loop\x00"` | loop marker in forwarded mail | loops with mail already on its way[^deliver-go] |
| `"ownpanel directory\x00"`, `ownpanel-directory-<id>` | ids of directory cards | directory cards are replaced in every client[^directory-go] |
| `ownpanel-mail-export` | format name of mailbox exports | old exports cannot be imported[^transfer-file] |
| `-//ownpanel//calendar//EN` | PRODID of generated calendar data | stored objects and client caches differ[^davobj-files] |
| `"ownpanel self-service session\x00"` | session fingerprint of the mailbox's own account | every mailbox is signed out[^account-go] |
| purpose strings | sealed secrets | see [Sealed secrets](/concepts/secrets.md) |
| `ownpanel-backup`, `ownpanel-backup/v1/…`, PAX records `OWNPANEL.ctime`/`.ino`/`.skipped` | the backup format on a target | no backup can be read any more, and the earlier version's targets neither[^repo-go] |

The first eight rows (nine strings) and the purpose strings are listed in
`AGENTS.md`; the self-service session fingerprint follows the same reasoning.[^agents]

Kept as well, because people or programs already depend on them:[^mailsetup-go]

* Apple setup profile identifiers `ownpanel.mail.…` and the
  `"ownpanel mail profile\x00"` hash behind them (a renamed identifier makes
  an installed profile look like a different one);
* the part name `ownpanel.db` recognised in other servers' backups
  (`backup.OtherServerDBFile`).

# Renamed, the old names still read

Names people see in their mail, filters and calendar data were renamed on
2026-12-04. Only the new names are written; the old ones are part of mail
and events stored before, so they keep being read and must not be
dropped:[^agents]

| New | Old | How the old name is still handled |
|-----|-----|-----------------------------------|
| header `X-Ownmail-Score` | `X-Ownpanel-Score` | incoming fields of both names are removed, so nobody fakes a score (`filter.IsScoreHeader`)[^filter-go] |
| header `X-Ownmail-Loop` | `X-Ownpanel-Loop` | marks under both names count for loop detection; the mark's value (`"ownpanel loop\x00"`) is unchanged[^deliver-go] |
| Sieve script `ownmail`, settings line `# ownmail:settings ` | `ownpanel`, `# ownpanel:settings ` | the mail service renames every `ownpanel` script at start; an unchanged generated one gets the new settings line (`rules.Upgrade`), an edited one keeps its content; a mailbox that already has a script `ownmail` keeps both and a warning is logged; `include "ownpanel"` in an own script finds the renamed `ownmail` when there is no `ownpanel` (`deliver`, Include)[^server-rules][^rules-go] |
| calendar values `X-OWNMAIL-*` | `X-OWNPANEL-*` | read under both names, written back under the new one (`ownParam`, `setOwnParam`, `isOwn`); both never leave the server[^sched-go] |

People with their own filters on `X-Ownpanel-Score` (in a mail program,
for example) have to change them; the release that brings the change
says so. Own Sieve scripts that `include "ownpanel"` keep working.

# Renamed, not stored

Names that were not part of stored data were renamed to OwnMail on
2026-12-04:[^account-go]

* the mailbox area's cookie `__Host-ownmail_mailbox` (mailbox owners sign
  in once again after the update) and the account API's header
  `X-Ownmail-Request` (now the same as the administration API's);
* the mailbox MCP server name `ownmail-mailbox`, ManageSieve's
  `IMPLEMENTATION` and greeting `OwnMail`, the `(OwnMail)` in `Received`
  lines and the `@ownmail` suffix of generated calendar UIDs (only new
  objects get it; stored ones keep theirs).

[^commit-move]: "Commit 6bba17a: the mail service moves into this repository"
[^agents]: AGENTS.md, "Stored formats keep their old names"
[^dav-storage]: internal/mail/storage/dav.go (sync tokens)
[^directory-go]: internal/mail/dav/directory.go
[^config-account]: internal/mail/config/account.go (app password MAC)
[^oauth-go]: internal/mail/oauth/oauth.go (grant fingerprint)
[^deliver-go]: internal/mail/deliver/deliver.go (loop marker)
[^rules-go]: internal/mail/rules/rules.go (ScriptName, LegacyScriptName, Upgrade)
[^server-rules]: internal/mail/server/rules.go (renameRulesScripts)
[^filter-go]: internal/mail/filter/filter.go (score header names)
[^sched-go]: internal/mail/sched/sched.go (own calendar values)
[^transfer-file]: internal/mail/transfer/file.go (exportFormat)
[^davobj-files]: internal/mail/davobj/files.go (ProdID)
[^account-go]: internal/mail/account/account.go (self-service cookie and session)
[^mailsetup-go]: internal/mailsetup/mailsetup.go (Apple profile identifiers)
[^repo-go]: internal/backup/repo/repo.go (the backup format)
