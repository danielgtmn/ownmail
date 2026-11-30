# Architecture

* [Component map](components.md) - One entry per top-level package and folder, with what it owns and the rule it must keep.
* [Request flow and the sync loop](request-flow.md) - How SMTP, IMAP and HTTP requests reach their handlers, how an admin change reaches the mail service over the admin socket, and how events come back.
