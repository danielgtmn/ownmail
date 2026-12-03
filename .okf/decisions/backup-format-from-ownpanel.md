---
type: Decision
title: Backups use ownpanel's format unchanged
description: OwnMail writes its backups in ownpanel's encrypted, deduplicated format v1 on depot, with new snapshot parts, so a target written by ownpanel can be read and single mailboxes moved over from it.
tags: [decision, backup, storage-format]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T23:00:00Z }
sources:
  - id: issue-9
    resource: https://github.com/ownlabs-dev/ownmail/issues/9
    title: "Issue #9: Backups: format and contract"
  - id: repo-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/backup/repo/repo.go
    title: internal/backup/repo/repo.go
  - id: backup-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/backup/backup.go
    title: internal/backup/backup.go
  - id: op-backup
    resource: https://github.com/danielgtmn/ownpanel/blob/main/.okf/subsystems/backup.md
    title: ownpanel .okf/subsystems/backup.md
  - id: op-two-layers
    resource: https://github.com/danielgtmn/ownpanel/blob/main/.okf/decisions/backup-two-layers.md
    title: ownpanel .okf/decisions/backup-two-layers.md
---

# Decision

`internal/backup/repo` is ownpanel's backup format v1, copied without
changes together with its pinned test vectors; storage goes through the
same [depot](https://github.com/ownlabs-dev/depot) module (S3-compatible
storage, SFTP, a local directory). OwnMail only defines its own snapshot
parts (`ownmail.db`, `secret.key`, `mail`, `tls`), and keeps the `mail`
part in exactly ownpanel's layout.[^issue-9] [^repo-go] [^backup-go]

# Why

* The format is stored data and already reviewed, frozen and pinned in
  ownpanel; a second format would need the same review and would split the
  tools.[^op-two-layers]
* The mail service moved out of ownpanel unchanged, so its data directory
  and ownpanel's `mail` part are the same thing. With the same format, an
  OwnMail server opens a target ownpanel wrote to and can take single
  mailboxes from it: the migration path for people who kept mail in
  ownpanel.[^issue-9] [^op-backup]

# Consequences

* The strings inside the format still say `ownpanel` (`ownpanel-backup`,
  the HKDF infos, the PAX records `OWNPANEL.*`, the sealing purposes
  `ownpanel/backup/…`); they name the format, not the product, and never
  change ([Stored-format names](/concepts/stored-format-names.md)).
* A whole-server restore of an ownpanel snapshot is refused: it holds
  `ownpanel.db`, which has another schema. Mailboxes come over one by one,
  found by address in the snapshot's `mail/config.json`.[^issue-9]
* OwnMail has no root worker: backups run inside `ownmail serve`, see
  [Backups](/subsystems/backups.md).

[^issue-9]: Issue #9: Backups: format and contract
[^repo-go]: internal/backup/repo/repo.go
[^backup-go]: internal/backup/backup.go
[^op-backup]: ownpanel .okf/subsystems/backup.md
[^op-two-layers]: ownpanel .okf/decisions/backup-two-layers.md
