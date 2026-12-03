---
type: Convention
title: Testing and "done means tested"
description: What has to run before a change counts as done, what CI runs, and the habits for tests.
tags: [testing, ci, process]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-03T22:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, Commands and Git
    last_modified: 2026-11-30
  - id: ci-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/ci.yml
    title: .github/workflows/ci.yml
  - id: contributing
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/CONTRIBUTING.md
    title: CONTRIBUTING.md, Run it locally
  - id: certs-test
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/deploy/traefik-certs_test.sh
    title: deploy/traefik-certs_test.sh (Coolify certificate helper test; moves with the deployment restructure)
  - id: sieve-test
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/sieve/sieve_test.go
    title: internal/mail/sieve/sieve_test.go (fuzz test)
---

# Commands

```sh
make test                      # go vet + go test
go test -race ./...            # what CI runs
cd web && npm ci && npm run lint && npm test -- --run && npm run build
make build                     # web build, then bin/ownmail with -tags webui
uv run .claude/skills/okf-validate/scripts/okf_validate.py .okf --strict
```

[^agents]

# Done means tested

Run what you touched. For UI changes run `bin/ownmail serve` locally (see
CONTRIBUTING.md, "Run it locally": `-tls internal`, mail ports on high loopback ports,
a short `-data` because the admin socket path is limited to about 100
characters) and click through the flow in a browser, light and dark,
desktop and 375 px. Say explicitly what could not be tested end to end.[^agents] [^contributing]

# CI

Jobs `go`, `web` and `okf` in `ci.yml`; the image workflow also runs the
Coolify certificate helper's test against broken and good stores.[^ci-yml] [^certs-test]

# Habits

* Parsers of untrusted input get fuzz tests (for example Sieve scripts and
  ManageSieve commands).[^sieve-test]

[^agents]: AGENTS.md, Commands and Git
[^contributing]: CONTRIBUTING.md, Run it locally
[^ci-yml]: .github/workflows/ci.yml
[^certs-test]: deploy/traefik-certs_test.sh (Coolify certificate helper test; moves with the deployment restructure)
[^sieve-test]: internal/mail/sieve/sieve_test.go (fuzz test)
