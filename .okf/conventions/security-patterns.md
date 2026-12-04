---
type: Convention
title: Security patterns
description: Recurring rules for untrusted input, secrets, sessions behind a proxy and answers that leak nothing.
tags: [security, conventions]
generated: { by: claude-code/claude-opus-5-5, at: 2026-12-04T12:00:00Z }
sources:
  - id: agents
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/AGENTS.md
    title: AGENTS.md, "Rules that are easy to break"
    last_modified: 2026-11-30
  - id: http-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/cmd/ownmail/http.go
    title: cmd/ownmail/http.go (forwardedFor)
  - id: api-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/api/api.go
    title: internal/api/api.go (trusted proxies, cookie, CSRF)
  - id: auth-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/control/auth.go
    title: internal/control/auth.go
  - id: commit-sessions
    resource: https://github.com/ownlabs-dev/ownmail/commit/bfeb417
    title: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
  - id: msgtext-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/msgtext/msgtext.go
    title: internal/mail/msgtext/msgtext.go (MaxDepth, MaxParts)
  - id: imapd-structure-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/imapd/structure.go
    title: internal/mail/imapd/structure.go (bounded BODYSTRUCTURE)
  - id: sched-reply-go
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/internal/mail/sched/reply.go
    title: internal/mail/sched/reply.go (occurrence lookups per reply)
  - id: op-commit-field-wins
    resource: https://github.com/danielgtmn/ownpanel/commit/dc65d8c
    title: "ownpanel commit dc65d8c: fix(email): admin changes win only over the same field"
---

# Untrusted input

Everything from the network and every uploaded file: SMTP and IMAP
sessions, imports from foreign IMAP servers, mbox/eml/zip uploads, DNS
answers, calendar data. Keep size limits, strict parsing and `os.Root`;
never shell out with user input. Bound every loop a remote side controls
(bytes, entries, time, depth).[^agents]

## MIME nesting and recurrence

A stored message is someone else's input, also long after delivery. Every
walk over its MIME structure stops at `msgtext.MaxDepth` (20) levels and
`msgtext.MaxParts` (500) parts: IMAP SEARCH TEXT/BODY, the mail operations
of `internal/mail/client`, and IMAP BODYSTRUCTURE, which is built here in
one streaming pass instead of go-imap's `ExtractBodyStructure` (that one
follows every level and reads each `message/rfc822` part into memory once
per level above it). Deeper containers are answered as an opaque
`application/octet-stream` leaf, and BODY[…]/BINARY[…] with a longer part
path answer empty. Nested readers cost the square of the depth, so the
bound is what keeps one message linear.[^msgtext-go] [^imapd-structure-go]

Recurrence expansion (`davobj.MaxInstances`) is bounded per question, so
what matters is how many questions one input can ask: a calendar object
is refused at its second master before that master is expanded (overrides
never expand), and one iTIP REPLY looks up at most `MaxReplyOverrides`
occurrences without an override, found or not.[^sched-reply-go]

When a check is skipped because "nothing changed", compare what the data
means, not a normalised text that drops meaning: booking's `timeData`
keeps VTIMEZONE definitions, their children and property values in their
written order, because zone resolution depends on that order.

# Secrets

See [Sealed secrets](/concepts/secrets.md). Passwords, app passwords, DKIM
keys, tokens and sessions never reach logs, activity, API answers after
creation or error messages. Sessions and app passwords are stored only as
hashes or MACs.[^agents]

# Behind a reverse proxy

Forwarding headers are believed only from `-trusted-proxies`; requests with
them from anywhere else log a warning that points to the flag. The mail
service's web handler gets exactly one `X-Forwarded-For` entry set by
OwnMail, so a client cannot spoof its address. The admin cookie is
`__Host-` and Secure unless the request is for localhost or
`-insecure-http` is set, so it stays protected when the proxy is not
trusted.[^http-go] [^api-go] [^commit-sessions]

# Don't trust the event

An event says something changed; the control plane keeps per-field
timestamps and ignores anything older than what it already knows.[^op-commit-field-wins]

# Answers that leak nothing

"Not found" for what someone may not see; the same answer and the same time
for a wrong address and a wrong password (a dummy hash is checked); a
setup that is done answers "sign in instead".[^auth-go]

[^agents]: AGENTS.md, "Rules that are easy to break"
[^http-go]: cmd/ownmail/http.go (forwardedFor)
[^api-go]: internal/api/api.go (trusted proxies, cookie, CSRF)
[^commit-sessions]: "Commit bfeb417: fix: secure sessions and fair sign-in limits behind a reverse proxy"
[^msgtext-go]: internal/mail/msgtext/msgtext.go (MaxDepth, MaxParts)
[^imapd-structure-go]: internal/mail/imapd/structure.go (bounded BODYSTRUCTURE)
[^sched-reply-go]: internal/mail/sched/reply.go (occurrence lookups per reply)
[^op-commit-field-wins]: "ownpanel commit dc65d8c: fix(email): admin changes win only over the same field"
[^auth-go]: internal/control/auth.go
