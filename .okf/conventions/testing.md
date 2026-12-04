---
type: Convention
title: Testing and "done means tested"
description: What has to run before a change counts as done, what CI runs, and the habits for tests.
tags: [testing, ci, process]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-05T12:00:00Z }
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
  - id: upgrade-yml
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/upgrade.yml
    title: .github/workflows/upgrade.yml and scripts/upgrade-test.sh (the update from the previous release)
  - id: sieve-test
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/sieve/sieve_test.go
    title: internal/mail/sieve/sieve_test.go (fuzz test)
  - id: engine-test
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/updater/docker_test.go
    title: internal/updater/docker_test.go (the Docker Engine client against a fake engine)
  - id: mailtest
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/mailtest/mailtest.go
    title: internal/mail/mailtest/mailtest.go (shared DKIM key)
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
The workflow `upgrade` proves the update from the previous release with
Docker (#81): the previous release's image by digest gets data through
its real interfaces, this build runs on the same data and checks it, and a
backup of the previous release is restored with this build and checked
(`scripts/upgrade-test.sh`, `internal/upgradetest` with build tag
`upgrade`). It runs on pull requests that touch stored data or the start,
and the release workflow runs it before anything is published, in both
modes. Its first phase talks to the previous release: it may only use API
that every release has.[^upgrade-yml]

# Habits

* Parsers of untrusted input get fuzz tests (for example Sieve scripts and
  ManageSieve commands).[^sieve-test]
* A client of a local API is tested as it is, against a fake server: the
  Docker Engine client (`updater.NewEngine`) talks to an `httptest` server
  on a unix socket that records method, path, query and body, so the
  requests themselves are checked (pull by digest, volumes never removed)
  and every kind of answer (404, error messages, a failure in a 200 pull
  stream, no Docker at all). The socket lives in `os.MkdirTemp("", "d")`,
  not `t.TempDir()`: macOS allows unix socket paths of about 104 bytes.
  Waiting loops take `Now` and short intervals from their struct, so tests
  move a fake clock instead of sleeping.[^engine-test]
* Top-level tests call `t.Parallel()` first: the mail and API tests
  mostly wait on SQLite and the network, so they run side by side, each
  with its own `t.TempDir()` and `127.0.0.1:0` listeners. A test that
  overwrites a package variable (a limit such as `maxChangeKeys`, a hook
  such as `legacyCopied`, `slog.SetDefault`) or uses `t.Setenv` stays
  serial; Go finishes all serial tests before the parallel ones resume,
  so they never overlap. Expensive read-only fixtures are made once per
  test binary: `mailtest.DKIMKey` is the same RSA key on every call,
  `mailtest.NewDKIMKey` a different one.[^mailtest]

[^agents]: AGENTS.md, Commands and Git
[^contributing]: CONTRIBUTING.md, Run it locally
[^ci-yml]: .github/workflows/ci.yml
[^certs-test]: deploy/traefik-certs_test.sh (Coolify certificate helper test; moves with the deployment restructure)
[^sieve-test]: internal/mail/sieve/sieve_test.go (fuzz test)
[^upgrade-yml]: .github/workflows/upgrade.yml and scripts/upgrade-test.sh (the update from the previous release)
[^engine-test]: internal/updater/docker_test.go (the Docker Engine client against a fake engine)
[^mailtest]: internal/mail/mailtest/mailtest.go (shared DKIM key)
