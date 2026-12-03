---
type: Decision
title: Admins of the whole server and admins of some domains
description: An admin manages the whole server or only chosen mail domains; for the latter everything else answers "not found", and the server itself stays with admins of the whole server.
tags: [decision, auth, permissions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T16:00:00Z }
sources:
  - id: issue-15
    resource: https://github.com/ownlabs-dev/ownmail/issues/15
    title: "Issue #15: Administrators for single domains"
  - id: actor-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/actor.go
    title: internal/control/actor.go (Actor, seesDomain, adminActor)
  - id: auth-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/auth.go
    title: internal/control/auth.go (AdminAccess, CreateAdmin, SetAdminAccess)
  - id: mailaccounts-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/mailaccounts.go
    title: internal/control/mailaccounts.go (organisations)
  - id: repos-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/store/repos.go
    title: internal/store/repos.go (adminRow.DomainsOnly, adminDomainRow, organisationRow.CreatedBy)
  - id: tests
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/domainadmins_test.go
    title: internal/control/domainadmins_test.go
  - id: docs-usage
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Usage.md
    title: docs/Usage.md, Administrators
---

# Decision

There are two kinds of admins, like ownpanel's owners of domains: those
who manage the **whole server** (`Actor.Admin`) and those who manage only
**some mail domains** (`Admin` false, the domains loaded with the actor).
Existing admins stay admins of the whole server: `admins.domains_only` is
a new field and false by default. Admins of the whole server choose the
domains when they add someone and change them later; the change applies
with the next request, also to that admin's access tokens.[^issue-15] [^actor-go] [^auth-go]

# What an admin of some domains may do

* Their domains with mailboxes, aliases, records, AI access, passwords,
  app passwords, rules, sharing, import and export: as anyone. The checks
  are `visibleMailDomain`, `visibleMailbox` and `visibleAlias` (via
  `Actor.seesDomain`) and the filtered lists.[^actor-go]
* Not: adding or deleting domains, turning on receiving before the MX
  points here, raising limits or removing the quota (ownpanel's
  `checkLimits` rules for non-admins), unblocking, restoring from backups,
  and everything of the server itself (admins, settings, health, status,
  activity, backups, updates); these answer `Forbidden`
  (`needAdminRead`, `needAdmin`, `needAdminsManager`).[^tests]
* Access tokens they make act as them, so they reach the same domains.

# "Not found", not "forbidden"

A domain, mailbox, alias or organisation of another domain answers with
exactly the words of one that does not exist; the domain is checked before
it is looked up. A grantee or booker in another domain of the same
organisation answers like an address nobody has. Server pages are not
"resources" and answer `Forbidden`.[^tests]

# Cross-domain cases

* **Aliases and forwarding** may deliver to any address, also one in
  another domain here: delivery gives no access to that domain.
* **Organisations** span domains and share address book and calendars. An
  admin of some domains sees an organisation with one of their domains
  (listing only their domains) or one without domains they made
  (`organisations.created_by`); they rename, delete or join it only when
  all its domains are theirs (`Own`).[^mailaccounts-go] [^repos-go]
* The last admin of the whole server cannot be removed or limited, and
  nobody changes their own access.

# Why

A customer or a department can look after their own domains without seeing
other customers' mail or the server. Keeping server-wide operations with
admins of the whole server keeps the shared reputation (limits, unblocking,
receiving early), the backups and the other admins in one place. "Not
found" for the rest keeps one customer from learning which other domains
the server hosts.[^issue-15] [^docs-usage]

Replaces [One admin role](/decisions/one-admin-role.md).

[^issue-15]: "Issue #15: Administrators for single domains"
[^actor-go]: internal/control/actor.go (Actor, seesDomain, adminActor)
[^auth-go]: internal/control/auth.go (AdminAccess, CreateAdmin, SetAdminAccess)
[^mailaccounts-go]: internal/control/mailaccounts.go (organisations)
[^repos-go]: internal/store/repos.go (adminRow.DomainsOnly, adminDomainRow, organisationRow.CreatedBy)
[^tests]: internal/control/domainadmins_test.go
[^docs-usage]: docs/Usage.md, Administrators
