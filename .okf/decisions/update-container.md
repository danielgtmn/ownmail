---
type: Decision
title: Updates through a separate update container with strict checks
description: One-click updates with Docker go through a second container from the same image that holds the Docker socket and acts only on a request file, only for published releases by digest and only on one labelled container; OwnMail itself never gets the socket.
tags: [decision, updates, docker, security]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T19:00:00Z }
sources:
  - id: issue-28
    resource: https://github.com/ownlabs-dev/ownmail/issues/28
    title: "Issue #28: Updates from the administration"
  - id: updater-pkg
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/updater
    title: internal/updater
  - id: docs-updates
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Updates.md
    title: docs/Updates.md
---

# Decision

The generic Docker Compose setup has a second service, `ownmail updater`
(same image), with the Docker socket and no ports. OwnMail and the updater
share only a small volume: OwnMail writes `{"version":"X.Y.Z"}`, the
updater decides on its own whether to act. Coolify-like platforms use a
deploy hook instead; systemd stays by hand for now.[^issue-28]

# Why

* **OwnMail never holds the socket.** It faces the internet (mail ports, web
  interface); the socket is root on the host. Whoever takes over OwnMail can
  only ask for a version, and the updater accepts only published releases
  of `ownlabs-dev/ownmail`, only the image `ghcr.io/ownlabs-dev/ownmail`
  pinned by the digest in the release notes, and only replaces the one
  container labelled `dev.ownmail.updatable=<id>` with an older release.
  The worst such a request can do is move to a newer real release.[^updater-pkg]
* **Docker Engine API over `net/http`**, not the Docker SDK: a dozen calls
  (list, inspect, pull, tag, stop, rename, create, start, remove), without a
  large dependency tree.
* **Same settings by copying the raw configuration** the Engine reports,
  minus what came from the old image, rather than re-reading the compose
  file: works for containers made by Compose or by hand, and keeps fields
  this program does not know.
* **Rollback on the health check**: the image's health check
  (`/api/setup`, every 5 s while starting) decides; a failure puts the old
  container (and the old tag) back.
* **Plain about the risk**: the compose file, the docs and the Settings page
  say that the update container can control Docker, and how to do without it.
  [^docs-updates]

[^issue-28]: "Issue #28: Updates from the administration"
[^updater-pkg]: internal/updater
[^docs-updates]: docs/Updates.md
