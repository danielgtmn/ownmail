---
type: Convention
title: Documentation
description: User docs live in docs/, are copied to the GitHub wiki, and change in the same PR as the behaviour; this bundle changes with the rules it describes.
tags: [docs, process, okf]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T21:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, incl. "Project knowledge (.okf)"
    last_modified: 2026-11-30
  - id: docs-readme
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/README.md
    title: docs/README.md
  - id: readme
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/README.md
    title: README.md
  - id: contributing
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/CONTRIBUTING.md
    title: CONTRIBUTING.md
  - id: wiki-sync
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.github/workflows/wiki.yml
    title: .github/workflows/wiki.yml and scripts/wiki.sh
    last_modified: 2026-12-04
  - id: skills-readme
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/.claude/skills/README.md
    title: .claude/skills/README.md
---

# Rules

* User documentation lives in `docs/` (Usage, Architecture, Groupware,
  Docker, systemd, Coolify, Reference for commands, flags and paths; index
  in `docs/README.md`). Update the page that covers a behaviour in the
  same PR as the behaviour.[^docs-readme]
* The [GitHub wiki](https://github.com/ownlabs-dev/ownmail/wiki) is a
  copy of `docs/`, like in the other ownlabs packages: on every push to
  `main` that touches `docs/`, the `wiki` workflow runs `scripts/wiki.sh`
  and overwrites the wiki (`README.md` becomes `Home`, links between pages
  lose `.md`, links out of `docs/` point at the file in the repository, a
  sidebar from the index). The source stays in `docs/` so documentation is
  reviewed with the code and matches it; nobody edits the wiki itself.
  The web interface links its guides to the wiki (`guideHref`).[^wiki-sync]
* `README.md` is the front page for people who find the repository: what
  OwnMail does and does not do, requirements, a three-step quick start,
  screenshots (`docs/images/`, taken from a test setup with example
  domains only), and links. Operator detail goes to `docs/`, building,
  testing and a local start to `CONTRIBUTING.md`, reporting
  vulnerabilities to `SECURITY.md`. Figures in the README are measured,
  never guessed.[^readme] [^contributing]
* The mail pages came from the wiki of the program the mail service was
  built in, rewritten for OwnMail. Documentation and UI text do not name
  that program; where a stored name keeps its old spelling, they call it a
  name kept from an earlier version.
* Rules for agents are in `AGENTS.md` and `web/AGENTS.md`; this bundle
  (`.okf/`) summarises them and the reasons behind them and links back
  rather than replacing them. Where they disagree, the code and `AGENTS.md`
  win; fix the bundle.[^agents]
* A PR that changes a rule, decision, stored format or subsystem updates the
  matching concept here in the same PR (new `generated` date, `sources`, a
  dated line in `log.md`). Retired concepts get `status: deprecated`, not
  deleted. Planned work described here is marked as planned.[^agents]
* The skills `okf` and `okf-validate` in `.claude/skills/` write and check
  the bundle; CI runs the validator with `--strict` (job `okf`).[^skills-readme]
* Public repository: no names of people, customers or private projects, no
  internal ids or local paths, no security findings that are not fixed yet.[^agents]

[^docs-readme]: docs/README.md
[^agents]: AGENTS.md, incl. "Project knowledge (.okf)"
[^readme]: README.md
[^contributing]: CONTRIBUTING.md
[^skills-readme]: .claude/skills/README.md
[^wiki-sync]: .github/workflows/wiki.yml and scripts/wiki.sh
