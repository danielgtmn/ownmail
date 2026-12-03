---
type: Convention
title: UI text
description: UI text describes the effect for the person, never the technology; light and dark, desktop and 375 px.
tags: [ui, text, web]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, UI text rule
    last_modified: 2026-11-30
  - id: web-agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/web/AGENTS.md
    title: web/AGENTS.md, Rules
  - id: commit-sessions
    resource: https://github.com/ownlabs-dev/ownmail/commit/bfeb417
    title: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
---

# Rule

Text shown to people describes what happens for them, never the technology:
no library, protocol or implementation names in labels, titles, hints or
messages. "Cache time", not "TTL". Record types (MX, TXT) stay, since people
type them at their DNS provider.[^web-agents] [^agents]

The rule covers server messages that reach the screen too: DNS record notes
say what to change at the DNS provider, health and activity texts describe
the effect.[^commit-sessions]

# Also

* Light and dark (follows the system), desktop and 375 px wide.
* Passwords and app passwords are never written to browser storage or logs.[^web-agents]

[^web-agents]: web/AGENTS.md, Rules
[^agents]: AGENTS.md, UI text rule
[^commit-sessions]: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
