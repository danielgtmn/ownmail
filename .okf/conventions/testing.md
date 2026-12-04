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
  - id: update-e2e
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/update-e2e.yml
    title: .github/workflows/update-e2e.yml and scripts/update-e2e-test.sh ("Update now" end to end)
  - id: engine-test
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/updater/docker_test.go
    title: internal/updater/docker_test.go (the Docker Engine client against a fake engine)
  - id: fuzz-tests
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/internal/mail
    title: internal/mail/*/fuzz_test.go (fuzz tests of the parsers of network input and uploads)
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

Jobs `go`, `web` and `okf` in `ci.yml`, and `backup-targets` for changes to
`internal/backup` or the dependencies: the S3 and SFTP backup targets
against MinIO and OpenSSH, started by depot's `scripts/test-services.sh`
from the depot version in `go.mod` (it fails if a test skipped); the image workflow also runs the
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
The workflow `update-e2e` proves "Update now" with Docker: images built
here with the build tag `e2etest`, a local registry and a fake release
list, the update container from `docker-compose.yml`, one update that is
rolled back and one that succeeds (`scripts/update-e2e-test.sh`, see
[Updates](/subsystems/updates.md)). It runs on pull requests that touch
the updater, the update check, the start, the image or the compose files.
The `e2etest` tag is for such tests only; production code gets no other
switch for them.[^update-e2e]

# Habits

* Parsers of untrusted input get fuzz tests (native Go, `func FuzzXxx(f
  *testing.F)`, in `fuzz_test.go` next to the parser). A target seeds its
  corpus from real-looking input (the package's test data) and checks more
  than "does not panic" where that is cheap: limits kept, a round trip
  (parse, write, parse), what is returned being what the next step
  accepts.[^sieve-test] [^fuzz-tests]
* The seeds run in every `go test`, so keep each target fast. Fuzz one
  target locally with
  `go test -run='^$' -fuzz='^FuzzX$' -fuzztime=60s ./internal/mail/<pkg>`;
  a failing input lands in `testdata/fuzz/FuzzX/` and is committed with
  the fix, so it stays a regression test.[^fuzz-tests]
* Password hashes stay cheap in tests. Under the race detector one argon2id
  hash with the real parameters (64 MiB) takes seconds; `internal/passwd`
  uses the smallest parameters in test binaries (`testing.Testing()`), and
  fixtures use `mailtest.Hash` or `mailtest.CheapHash`. Never write a
  fixture hash with `m=65536` that a test verifies. sesam does the same
  for admin passwords since v2.5.1.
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

# Fuzzed parsers

By exposure, unauthenticated network input first:[^fuzz-tests]

| Input | Package | Targets |
| --- | --- | --- |
| Header of incoming mail (port 25) | `header` | `FuzzRead` |
| Header checks and attachment scan of incoming mail | `filter` | `FuzzCheckHeader`, `FuzzDangerousAttachment` |
| TLS reports by mail (RFC 8460) | `tlsrpt` | `FuzzParse`, `FuzzFromMessage` |
| Answers to the deliverability check | `checkreply` | `FuzzParse`, `FuzzFromMessage` |
| Invitation replies by mail (iMIP) | `sched` | `FuzzFindReply` |
| OAuth return addresses and program names (`/authorize`, registration) | `oauth` | `FuzzRedirect`, `FuzzCleanName` |
| ManageSieve commands, Sieve scripts | `managesieve`, `sieve` | `FuzzParseCommand`, `FuzzCompile` |
| CalDAV/CardDAV objects and uploaded .ics/.vcf files | `davobj` | `FuzzParseCalendar`, `FuzzParseCard`, `FuzzSplitCalendars`, `FuzzSplitCards` |
| CalDAV/CardDAV request bodies (XML) | `dav` | `FuzzParseXML` |
| Mail import: uploaded mbox files, messages from other servers | `transfer` | `FuzzMbox`, `FuzzPrepare` (with export and import again) |

SMTP commands themselves are parsed by go-smtp, IMAP by go-imap, iCalendar
and vCard syntax by go-ical and go-vcard; the targets above go through
those libraries but fuzz OwnMail's own code around them.

[^agents]: AGENTS.md, Commands and Git
[^contributing]: CONTRIBUTING.md, Run it locally
[^ci-yml]: .github/workflows/ci.yml
[^certs-test]: deploy/traefik-certs_test.sh (Coolify certificate helper test; moves with the deployment restructure)
[^sieve-test]: internal/mail/sieve/sieve_test.go (fuzz test)
[^fuzz-tests]: internal/mail/*/fuzz_test.go (fuzz tests of the parsers of network input and uploads)
[^upgrade-yml]: .github/workflows/upgrade.yml and scripts/upgrade-test.sh (the update from the previous release)
[^engine-test]: internal/updater/docker_test.go (the Docker Engine client against a fake engine)
[^update-e2e]: .github/workflows/update-e2e.yml and scripts/update-e2e-test.sh ("Update now" end to end)
[^mailtest]: internal/mail/mailtest/mailtest.go (shared DKIM key)
