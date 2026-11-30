# Decisions

* [Own mail server in Go](own-mail-server-in-go.md) - OwnMail implements SMTP, IMAP, queue, filtering and groupware itself in Go instead of running Postfix, Dovecot or another mail product, using libraries only for wire formats and well-specified algorithms.
* [Own Sieve interpreter for mail filters](own-sieve-interpreter.md) - Mail filters and out-of-office use a Sieve interpreter written for the project, because the available Go library lacked needed extensions and limits.
* [Split out of ownpanel](split-out-of-ownpanel.md) - The mail service left ownpanel to run on its own (container, Coolify, systemd) with its own state, sign-in and web interface, and without writing DNS.
* [One admin role](one-admin-role.md) - Every signed-in admin manages everything; mailbox owners use the mail service's self-service instead of admin accounts.
* [OwnMail never writes DNS](never-write-dns.md) - Records are listed and checked, never written; there is no DNS provider connection.
* [Certificate sharing on Coolify](coolify-certificate-sharing.md) - On Coolify with Traefik as the proxy, the mail ports use the certificate Traefik already holds, copied by a helper, because Traefik answers every ACME HTTP challenge itself; with Caddy as the proxy this is not needed.
* [Web paths: /admin for admins, / for mailbox users](web-paths-admin-and-mailbox.md) - The administration is served at /admin/ and everything else is the area for mailbox users; /api stays.
* [Releases by hand from main, versions from Conventional Commits](releases-by-hand.md) - A release is a manual workflow run on main (dry run first); the version is computed from the Conventional Commits since the last tag, the image is pushed before the release is published and the release notes carry its digest.
* [Typed ablage repositories instead of hand-written SQL](ablage-store.md) - The store is typed ablage repositories with string ids, no joins and additive-only schema changes, as in ownpanel.
* [Backups use ownpanel's format unchanged](backup-format-from-ownpanel.md) - OwnMail writes its backups in ownpanel's encrypted, deduplicated format v1 on depot, with new snapshot parts, so a target written by ownpanel can be read and single mailboxes moved over from it.
* [Sign-in in the browser with sesam](sesam-sign-in.md) - Admins and the mailbox area sign in through sesam (users, sessions, attempt counters in auth_* tables), as in ownpanel; OwnMail keeps its own cookies, request checks, limits and permission checks.
