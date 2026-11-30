<!-- Title: Conventional Commits, e.g. "feat(backup): keep monthly backups longer". Every commit on main must follow it too. -->

Closes #

## What changes

## How it was tested

- [ ] `gofmt`, `go vet ./...` and `go test -race ./...` (if Go changed)
- [ ] `npm run lint`, `npm test -- --run`, `npm run build` in `web/` (if the web app changed)
- [ ] Tried in the running server: `make build` and `bin/ownmail serve`, or the container (UI, mail flow, backups, updates)
- [ ] Docs in `docs/`, README and `.okf` updated where they describe this (`okf_validate.py .okf --strict`)

## Not tested / open questions
