# Documentation

- [Usage.md](Usage.md): using OwnMail. The first administrator, domains
  and the DNS records to enter, mailboxes, app passwords, forwarding,
  organisations, sharing, out-of-office and filters, import and export, AI
  programs, mail programs, spam checks.
- [Architecture.md](Architecture.md): how the mail service is built and
  why. Receiving, sending, forwarding, filtering, DNS records, limits,
  import and export.
- [MCP.md](MCP.md): managing the server from AI programs and scripts with
  access tokens, and the list of tools.
- [Backups.md](Backups.md): backups to a Storage Box, SFTP, S3-compatible
  storage or a folder, leaving mailboxes out, restoring a mailbox or the
  whole server, moving mail over from ownpanel, the format.
- [Releases.md](Releases.md): versions, image tags, which version runs,
  and how releases are made.
- [Updates.md](Updates.md): the notice about new versions and updating
  from the administration (update container, deploy hook, by hand).
- [Groupware.md](Groupware.md): shared mailboxes, calendars and contacts,
  scheduling, rooms, and access for AI programs, in detail.

Running OwnMail:

- [`../docker-compose.yml`](../docker-compose.yml): OwnMail with a small
  web server in front for HTTPS, for any server with Docker.
- [Docker.md](Docker.md): the image and running it with Docker.
- [systemd.md](systemd.md): running it as a service on a server.
- [Coolify.md](Coolify.md): running it on Coolify.

Flags, the paths OwnMail answers and a quick local start are in the
[README](../README.md).
