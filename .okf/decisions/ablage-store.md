---
type: Decision
title: Typed ablage repositories instead of hand-written SQL
description: The store is typed ablage repositories with string ids, no joins and additive-only schema changes.
tags: [decision, store]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, schema rule
    last_modified: 2026-11-30
  - id: issue-1
    resource: https://github.com/ownlabs-dev/ownmail/issues/1
    title: "Issue #1: Run on its own (State)"
---

# Decision

`ownmail.db` and the mail service's `mail.db` are typed ablage repositories,
with the same rules as the program the mail service came from: the schema is the row structs, no joins,
batch-load related rows.[^issue-1] [^agents]

# Why

That program moved from hand-written SQL migrations, joins and `CHECK`
constraints to one typed, additive-only way of declaring tables, references
and indexes in Go, for both its own data and the mail index.
OwnMail took the mail tables over as they were, so the same rules apply.

# Consequences

* New features add row structs and fields, never SQL files.
* Column names of the mail tables stay as they were, so an installation
  can be imported row by row. See [Store](/subsystems/store-ablage.md).

[^issue-1]: "Issue #1: Run on its own (State)"
[^agents]: AGENTS.md, schema rule
