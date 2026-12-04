---
type: Subsystem
title: Updates
description: The check for new releases every 6 hours, the notice and Settings page, and the three ways a click updates (the update container, a deploy hook, by hand).
resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/updates.go
tags: [updates, docker, releases, security]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-05T12:00:00Z }
sources:
  - id: issue-28
    resource: https://github.com/ownlabs-dev/ownmail/issues/28
    title: "Issue #28: Updates from the administration"
  - id: updates-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/updates.go
    title: internal/control/updates.go
  - id: updates-pkg
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/updates
    title: internal/updates (release list, versions, shared files)
  - id: updater-pkg
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/updater
    title: internal/updater (ownmail updater)
  - id: compose
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docker-compose.yml
    title: docker-compose.yml (updater service)
  - id: docs-updates
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Updates.md
    title: docs/Updates.md
  - id: update-e2e
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/scripts/update-e2e-test.sh
    title: scripts/update-e2e-test.sh and .github/workflows/update-e2e.yml (the update end to end)
---

# What it does

`ownmail serve` asks GitHub's releases API for the newest release of
`ownlabs-dev/ownmail` a minute after the start and then every 6 hours, with a
fixed User-Agent and nothing about the server; the answer is kept in the
settings (`update_latest`) across restarts. A setting turns it off; the flag
`-update-check=false` turns it off for good. Development builds (`edge-…`,
`dev`: anything that is not `X.Y.Z`) never ask and are never offered an
update.[^updates-go] [^issue-28]

The administration shows a notice on every page when a newer release is out
and a tab Settings → Updates: versions, the release notes (as headings and
lists, never as HTML), how this server updates, "Update now", the last
result. `GET /api/updates` and the read-only MCP tool `get_update_status`
show the same; starting an update or changing how it is done needs a
password session (`needSession`), never an access token.[^docs-updates]

# The three ways

| Way | How |
|-----|-----|
| `container` (default with `-updates-dir`) | OwnMail writes `request.json` `{"version":"X.Y.Z"}` into a volume shared only with `ownmail updater`; the updater writes `status.json` and a heartbeat `updater.json` |
| `hook` | `POST` to a URL with an optional bearer token (sealed, purpose `ownmail update hook token`); for Coolify's deploy webhook, which pulls the moving tag again. The address can carry a secret on some platforms: access tokens and the activity log get only its scheme and host, and the web interface shows only that too. The saved token stays with the site (`hookSite`) of the saved address: a new address on another site without a new token is refused, an explicit empty token removes it, and removing the address removes the token |
| `manual` | notice and instructions |

[^updates-go]

# The update container

`internal/updater` talks to the Docker Engine API over the mounted socket
with `net/http` (no Docker SDK). For each request it checks that the
version is a published release (asking GitHub itself), takes the image the
release notes name (`Image: ghcr.io/ownlabs-dev/ownmail@sha256:…`), verifies
the pulled image's digest and version label, and only touches the one
container labelled `dev.ownmail.updatable=<its -updater-id>` that runs an
older OwnMail release. It stops the old container, renames it, creates the
new one from the old one's raw configuration (minus what the old image
added: labels, environment, command, health check), waits up to 3 minutes
for the health check and goes back (old container, old tag) if it fails.
A moving tag that fits the version (`latest`, `X`, `X.Y`) is pointed at the
new image so Docker Compose keeps it; `com.docker.compose.image` is updated
so `docker compose up` sees no change.[^updater-pkg]

The release source and the image repository are constants; only a build
with the tag `e2etest` reads them from the environment
(`OWNMAIL_E2E_RELEASES_API`, `OWNMAIL_E2E_IMAGE_REPO`), for end-to-end
tests with a fake release list and a local registry.[^updates-pkg]

`scripts/update-e2e-test.sh` (workflow `update-e2e`) is that test: images
of 1.0.0 and 1.0.2 built with `GO_TAGS=e2etest`, 1.0.2 and a 1.0.1 whose
health check always fails pushed to `registry:2` on a loopback port and
removed locally, a busybox `httpd` answering `releases/latest` and
`releases/tags/v…` with the `Image:` line, OwnMail and the updater from
`docker-compose.yml` plus an override (environment, the web port on
loopback; Caddy is not started). An admin made with the setup code from
the log updates over the API: 1.0.1 ends `rolled_back` with the same
container and tag, 1.0.2 ends `done` with a new container, the old one
removed, `latest` on the pulled digest and the domain and mailbox still
there. It does not cover a moving tag `X`/`X.Y`, a pinned digest, the
updater stopping mid-update, or the deploy hook.[^update-e2e]

The shared volume is `/updates` in the image, owned by OwnMail's user with
group root and setgid (2770), so the updater (root without capabilities)
reaches it through the group. The updater service runs read-only, with no
capability but `NET_BIND_SERVICE` (the binary's file capability needs it to
execute under `no-new-privileges`), no ports and its own network.[^compose]

See [Update container decision](/decisions/update-container.md) and
[Releases by hand](/decisions/releases-by-hand.md).

[^issue-28]: "Issue #28: Updates from the administration"
[^updates-go]: internal/control/updates.go
[^updates-pkg]: internal/updates (release list, versions, shared files)
[^updater-pkg]: internal/updater (ownmail updater)
[^compose]: docker-compose.yml (updater service)
[^docs-updates]: docs/Updates.md
[^update-e2e]: scripts/update-e2e-test.sh and .github/workflows/update-e2e.yml (the update end to end)
