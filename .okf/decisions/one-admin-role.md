---
type: Decision
title: One admin role
description: "Superseded: every signed-in admin managed everything; now an admin manages the whole server or only some domains."
status: deprecated
tags: [decision, auth, permissions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T16:00:00Z }
sources:
  - id: issue-1
    resource: https://github.com/ownlabs-dev/ownmail/issues/1
    title: "Issue #1: Run on its own (State)"
  - id: actor-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go
  - id: docs-usage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md, Administrators
---

# Superseded

Issue #15 added admins who manage only some domains; see
[Admins of the whole server and admins of some domains](/decisions/domain-admins.md).
Mailbox owners still use the self-service, and admins from before stay
admins of the whole server. What follows is the decision as it was.

# Decision

OwnMail has one role: admins, and every admin manages every domain, mailbox
and setting. There are no users owning domains as in ownpanel. Mailbox
owners sign in to their own mailbox through the mail service's
self-service, which is unchanged from ownpanel.[^issue-1] [^actor-go]

# Why

Issue #1 states it as the ownership change against ownpanel: there are no
panel users owning domains, so admins manage everything, and mailbox owners
keep the self-service they had. The mailbox already is the identity of the
person who reads mail (IMAP, DAV, the account API, AI access) and is
authenticated by the mail service itself.[^issue-1]

# Consequences

* `Actor.Admin` is true for every authenticated actor; the permission
  helpers stay so a later role does not need every operation rewritten.[^actor-go]
* Admins can set any mailbox's password and so read it; the user docs say
  so.[^docs-usage]
* The last admin cannot be deleted; a lost password is reset on the server
  (`ownmail admin reset-password`).

[^issue-1]: "Issue #1: Run on its own (State)"
[^actor-go]: internal/control/actor.go
[^docs-usage]: docs/Usage.md, Administrators
