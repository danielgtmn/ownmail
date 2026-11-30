---
type: Convention
title: Git and pull requests
description: Conventional Commits, merge commits into protected main, pinned actions, and the public-repository rules.
tags: [git, process, ci]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/danielgtmn/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, Git
    last_modified: 2026-11-30
  - id: ci-yml
    resource: https://github.com/danielgtmn/ownmail/blob/main/.github/workflows/ci.yml
    title: .github/workflows/ci.yml
  - id: image-yml
    resource: https://github.com/danielgtmn/ownmail/blob/main/.github/workflows/image.yml
    title: .github/workflows/image.yml
---

# Commits and merging

* `main` is protected: pull requests only, merged with a **merge commit**.
* Conventional Commits for every commit and PR title (`feat`, `fix`,
  `docs`, `build`, `ci`, `chore`, `refactor`, `test`, `perf`, optional
  scope and `!`).
* PRs reference the issue they belong to (the standalone work is
  `Part of #1`).[^agents]

# CI

`ci.yml` runs `go` (gofmt, vet, `go test -race`), `web` (lint, test, build,
then a Go build with `-tags webui`) and `okf` (the bundle validator with
`--strict`). `image.yml` builds the image for pull requests that touch it
and pushes it from `main` and version tags.[^ci-yml] [^image-yml]

# Dependencies and actions

New dependencies need a good reason; prefer the standard library. GitHub
Actions are pinned to commit SHAs with a version comment.[^agents]

# Releases

Version tags `vX.Y.Z` publish `X.Y.Z`, `X.Y` and `latest` images
(pre-releases only their own tag); `main` publishes `edge`.[^image-yml]

[^agents]: AGENTS.md, Git
[^ci-yml]: .github/workflows/ci.yml
[^image-yml]: .github/workflows/image.yml
