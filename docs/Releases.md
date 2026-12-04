# Versions and releases

OwnMail has numbered releases (`0.1.0`, `0.2.0`, …) and a rolling
development build.

## Which image to run

The image is `ghcr.io/ownlabs-dev/ownmail`, for `linux/amd64` and
`linux/arm64`:

| Tag | What it is |
|-----|------------|
| `X.Y.Z` (e.g. `0.2.1`) | exactly that release; never changes |
| `X.Y` (e.g. `0.2`) | the newest release with that number, i.e. fixes only |
| `X` (e.g. `0`) | the newest release with that first number |
| `latest` | the newest release |
| `edge` | the newest state of `main`, built after every change; for testing |

For a server you rely on, run a release: pin `X.Y.Z` and move it on purpose,
or follow `X` or `latest`. `edge` is a development build: it may break and
OwnMail does not offer updates for it.

Every release is on the
[releases page](https://github.com/ownlabs-dev/ownmail/releases) with what
changed and the image's exact digest.

## Which version runs

```sh
docker compose exec ownmail ownmail version   # or: ownmail version
```

prints `ownmail 0.2.1` for a release, `ownmail edge-<commit>` for the `edge`
image and `ownmail dev` for a binary built from source without a version.
Signed-in administrators also get it from `GET /api/status`:

```json
{"version": "0.2.1", "development": false}
```

## How the version number is chosen

Every commit on `main` follows
[Conventional Commits](https://www.conventionalcommits.org/). A release
counts the commits since the previous release:

- a breaking change (`feat!:`, `fix!:`, or a `BREAKING CHANGE:` line)
  raises the first number: `0.4.2` → `1.0.0`,
- a new feature (`feat:`) the second: `0.4.2` → `0.5.0`,
- a fix (`fix:`, `perf:`) the third: `0.4.2` → `0.4.3`.

Other commits (`docs:`, `chore:`, `ci:`, …) release nothing on their own.
The first release is `0.1.0`.

## Making a release (maintainers)

Releases are made by hand from `main`, when the maintainer decides:
Actions → **release** → Run workflow.

- `dry-run` (the default) shows the next version and its notes in the
  run's summary and publishes nothing. Locally the same comes from
  `scripts/next-version.sh notes.md`.
- `release` builds and pushes the image (`X.Y.Z`, `X.Y`, `X`, `latest`),
  then pushes the tag `vX.Y.Z` and publishes the GitHub release with the
  notes and the image digest. The release is published last, so a server
  never sees a release whose image is missing. Then the release is listed
  in the [MCP Registry](https://registry.modelcontextprotocol.io) (the
  workflow **mcp-registry**), see below.

A failed run can simply be re-run.

## The MCP Registry

OwnMail is listed in the official MCP Registry as two entries:
`io.github.ownlabs-dev/ownmail` for a mailbox (`https://<mail server>/mcp`,
[`server.json`](../server.json)) and `io.github.ownlabs-dev/ownmail-admin`
for the administration (`https://<mail server>/api/mcp`,
[`server-admin.json`](../server-admin.json)). Programs that read the
registry ask for the mail server's name and the app password or access
token.

The `release` run publishes both for the new version after the release
(the workflow sets `version` in the files from the release; the version
committed in them may be older). It signs in with the run's GitHub identity;
there is no secret to keep. A version that is already listed is skipped,
and a listed version cannot be changed. If that step failed, or for a
release from before it existed: Actions → **mcp-registry** → Run workflow
on `main`, with the version (empty means the latest release). Changes to
the description or the fields in the files are listed with the next
release.
