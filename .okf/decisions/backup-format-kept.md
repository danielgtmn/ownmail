---
type: Decision
title: Backups keep the earlier format unchanged
description: OwnMail writes its backups in the encrypted, deduplicated format v1 of the program it came from, on depot, with new snapshot parts, so a target written by that program can be read and single mailboxes moved over from it.
tags: [decision, backup, storage-format]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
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
---

# Decision

`internal/backup/repo` is the backup format v1 of the program OwnMail
came from, copied without
changes together with its pinned test vectors; storage goes through the
same [depot](https://github.com/ownlabs-dev/depot) module (S3-compatible
storage, SFTP, a local directory). OwnMail only defines its own snapshot
parts (`ownmail.db`, `secret.key`, `mail`, `tls`), and keeps the `mail`
part in exactly that program's layout.[^issue-9] [^repo-go] [^backup-go]

# Why

* The format is stored data and already reviewed, frozen and pinned in
  that program; a second format would need the same review and would split the
  tools.
* The mail service moved out of that program unchanged, so its data
  directory and that program's `mail` part are the same thing. With the
  same format, an OwnMail server opens a target that program wrote to and
  can take single mailboxes from it: the migration path for people who
  kept mail there.[^issue-9]

# Consequences

* The strings inside the format keep the earlier name (`ownpanel-backup`,
  the HKDF infos, the PAX records `OWNPANEL.*`, the sealing purposes
  `ownpanel/backup/…`); they name the format, not the product, and never
  change ([Stored-format names](/concepts/stored-format-names.md)).
* A whole-server restore of such a snapshot is refused: it holds
  `ownpanel.db` (`backup.OtherServerDBFile`), which has another schema.
  Mailboxes come over one by one, found by address in the snapshot's `mail/config.json`.[^issue-9]
* OwnMail has no root worker: backups run inside `ownmail serve`, see
  [Backups](/subsystems/backups.md).

[^issue-9]: Issue #9: Backups: format and contract
[^repo-go]: internal/backup/repo/repo.go
[^backup-go]: internal/backup/backup.go
