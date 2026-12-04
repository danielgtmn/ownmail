---
type: Convention
title: Git and pull requests
description: Conventional Commits, merge commits into protected main, pinned actions, and the public-repository rules.
tags: [git, process, ci]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T21:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, Git
    last_modified: 2026-11-30
  - id: ci-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/ci.yml
    title: .github/workflows/ci.yml
  - id: image-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/image.yml
    title: .github/workflows/image.yml
  - id: commits-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/commits.yml
    title: .github/workflows/commits.yml
  - id: release-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/release.yml
    title: .github/workflows/release.yml
---

# Commits and merging

* `main` is protected: pull requests only, merged with a **merge commit**.
* Conventional Commits for every commit and PR title (`feat`, `fix`,
  `docs`, `build`, `ci`, `chore`, `refactor`, `test`, `perf`, optional
  scope and `!`).
* PRs reference the issue they belong to (the standalone work is
  `Part of #1`).[^agents]

# CI

`ci.yml` runs `go` (the shell scripts' tests, gofmt, `go mod tidy -diff`,
vet, `go test -race`, govulncheck), `web` (lint, test, build, then a Go
build with `-tags webui`) and `okf` (the bundle validator with
`--strict`). The three are required checks, so they always run and report;
on a pull request a job skips its steps when the change cannot affect them
(`scripts/ci-changes.sh`: docs, `.okf/` and Markdown skip both, `web/`
alone skips the Go checks). Pushes to `main` run everything, and a new push
to a pull request stops the run before it. Never put `paths:` on `ci.yml`:
a skipped workflow leaves required checks waiting forever. `commits.yml` checks the pull request title and every commit
against `scripts/commit-type.sh` (release versions are computed from
them). `image.yml` builds the image for pull requests that touch it,
pushes `edge` from `main` and is called by `release.yml` for a
release.[^ci-yml] [^commits-yml] [^image-yml]

# Dependencies and actions

New dependencies need a good reason; prefer the standard library. GitHub
Actions are pinned to commit SHAs with a version comment.[^agents]

# Releases

Releases are made by hand with the `release` workflow on `main`
(`dry-run` first); it computes the version from the commits, pushes the
images `X.Y.Z`, `X.Y`, `X` and `latest`, then the tag `vX.Y.Z` and the
GitHub release. `main` publishes `edge`. Agents never push `v*` tags or
publish releases; see [Releases by hand](/decisions/releases-by-hand.md).[^release-yml] [^image-yml]

[^agents]: AGENTS.md, Git
[^ci-yml]: .github/workflows/ci.yml
[^image-yml]: .github/workflows/image.yml
[^commits-yml]: .github/workflows/commits.yml
[^release-yml]: .github/workflows/release.yml
