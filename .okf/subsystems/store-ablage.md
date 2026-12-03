---
type: Subsystem
title: Store on ablage
description: internal/store keeps ownmail.db as typed ablage repositories with string ids, no joins and Go-side validation; mail tables keep ownpanel's column names.
resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/store
tags: [store, ablage, sqlite, schema]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T23:00:00Z }
sources:
  - id: store-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/store/store.go
    title: internal/store/store.go
  - id: repos-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/store/repos.go
    title: internal/store/repos.go
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, schema rule
    last_modified: 2026-11-30
  - id: pr-2
    resource: https://github.com/ownlabs-dev/ownmail/pull/2
    title: "PR #2: run on its own with sign-in, administration and DNS records"
  - id: commit-store
    resource: https://github.com/ownlabs-dev/ownmail/commit/67bd518
    title: "Commit 67bd518: feat(store): keep admins, sessions and the mail state in ownmail.db"
---

# Shape

`<data>/ownmail.db` is SQLite (`modernc.org/sqlite`, pure Go) behind typed
[ablage](https://github.com/ownlabs-dev/ablage) repositories; tests use an
in-memory store. There are no joins: related rows are loaded in one batch
per relation and merged in Go. Ids are strings. The store knows nothing
about permissions.[^store-go]

# Tables

`admins`, `sessions` (only read to move admins to sesam), `admin_tokens`,
`activity`, `settings`, `organisations`, `mail_domains`, `mail_dkim_keys`,
`mailboxes`, `mail_aliases`, `mail_pending_deletes`,
`mailbox_app_passwords`, `mailbox_grants`, `mailbox_no_forwarding`, and
sesam's `auth_users`, `auth_sessions`, `auth_accounts`,
`auth_verifications`, `auth_rate_limits` (declared by `store/signin.go`, so
`admins.auth_user_id` can reference `auth_users`; see
[Sign-in with sesam](/decisions/sesam-sign-in.md)), and the two-factor
plugin's `auth_twofactor_secrets` and `auth_twofactor_backup_codes`, which
sesam's `Migrate` adds at start.[^repos-go]

The mail tables were ported from ownpanel's `store/mail*.go` without panel
users owning domains, and keep their column names so an ownpanel
installation can be imported row by row later. `BackupExcluded` on
mailboxes is kept for backups later.[^pr-2] [^commit-store] [^repos-go]

# Rules

Schema changes are changes to the row structs in `repos.go`; ablage only
adds tables, fields and indexes. No joins: batch-load related rows.[^agents]
See [ablage instead of hand-written SQL](/decisions/ablage-store.md).

The mail service's own `mail.db` (in `<data>/mail`) is a separate database
of `internal/mail/storage` and never read by the control plane.

[^store-go]: internal/store/store.go
[^repos-go]: internal/store/repos.go
[^pr-2]: "PR #2: run on its own with sign-in, administration and DNS records"
[^commit-store]: "Commit 67bd518: feat(store): keep admins, sessions and the mail state in ownmail.db"
[^agents]: AGENTS.md, schema rule
