---
type: Decision
title: Releases by hand from main, versions from Conventional Commits
description: A release is a manual workflow run on main (dry run first); the version is computed from the Conventional Commits since the last tag, the image is pushed before the release is published and the release notes carry its digest.
tags: [decision, releases, ci, versions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: issue-23
    resource: https://github.com/ownlabs-dev/ownmail/issues/23
    title: "Issue #23: Versions and releases"
  - id: issue-28
    resource: https://github.com/ownlabs-dev/ownmail/issues/28
    title: "Issue #28: Updates from the administration"
  - id: release-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/release.yml
    title: .github/workflows/release.yml
  - id: image-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/image.yml
    title: .github/workflows/image.yml
  - id: next-version
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/scripts/next-version.sh
    title: scripts/next-version.sh
  - id: docs-releases
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Releases.md
    title: docs/Releases.md
---

# Decision

Releases are made by running the `release` workflow by hand on `main`
(`dry-run` shows the version and the notes, `release` publishes). The
version comes from the Conventional Commits since the last tag `vX.Y.Z`
(`fix:`/`perf:` patch, `feat:` minor, `!` or `BREAKING CHANGE:` major;
the first release is `0.1.0`), computed by `scripts/next-version.sh`, which
also writes the notes.[^release-yml] [^next-version] [^issue-23]

The run builds and pushes the image first (`X.Y.Z`, `X.Y`, `X`, `latest`;
`image.yml` called as a reusable workflow), then pushes the tag and
publishes the GitHub release; the notes end with a line
`Image: ghcr.io/ownlabs-dev/ownmail@sha256:…`.[^image-yml] `edge` keeps
coming from every push to `main`. The binary knows its version
(`-X main.version=X.Y.Z`; `edge-<commit>` for `edge`, `dev` locally):
`ownmail version` and `GET /api/status`.[^docs-releases]

# Why

* **By hand, not a release branch.** Release branches (merging `main`
  into a `release` branch) suit projects that build archives for an installer and
  has a nightly channel. OwnMail ships one image and already has `edge` as
  its rolling build; a second long-lived branch would add a pull request
  per release and nothing else. A button with a dry run keeps the decision
  of when to release with the maintainer.[^issue-23]
* **Image before release, digest in the notes.** Servers update themselves
  only to published releases and pull the image by the digest the release
  names (issue #28), so the image must exist before the release appears,
  and the digest is fixed in the one place the update check already
  reads.[^issue-28]
* **Own script, no release action.** The version rule is a few lines of
  shell on top of `scripts/commit-type.sh` (the same check the `commits`
  workflow runs on pull requests), testable locally and in CI without a
  third-party action.
* **Tags in a step, not metadata-action's semver patterns:** those leave
  out the major tag for `0.x`, which the moving tag `0` needs.[^image-yml]
* A tag or release pushed with the workflow's token does not start other
  workflows, so the release workflow calls `image.yml` itself instead of
  relying on a tag push.

[^issue-23]: "Issue #23: Versions and releases"
[^issue-28]: "Issue #28: Updates from the administration"
[^release-yml]: .github/workflows/release.yml
[^image-yml]: .github/workflows/image.yml
[^next-version]: scripts/next-version.sh
[^docs-releases]: docs/Releases.md
