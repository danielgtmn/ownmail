# OwnMail

OwnMail is a self-hosted mail server written in Go: it receives, stores,
filters and sends e-mail for your own domains and offers calendars,
contacts and access for AI programs on the same host. It does not run
Postfix, Dovecot or any other mail product next to it.

OwnMail runs on its own, on any server with Docker or as a systemd
service. It tells you which DNS records to enter at your DNS
provider; you add them there yourself.

> **Status:** early. The mail server itself (SMTP, IMAP, filtering, queue,
> calendars and contacts) was moved here from
> [ownpanel](https://github.com/danielgtmn/ownpanel), where it ran under the
> panel's control. OwnMail now runs on its own with its own sign-in,
> administration API, web interface and list of DNS records, with Docker
> or as a systemd service.

## Running

One binary, one process. Ways to run it, simplest first:

- **Docker Compose** on any server with Docker:
  [`docker-compose.yml`](docker-compose.yml) runs OwnMail with Caddy in
  front for the web interface over HTTPS. Put `OWNMAIL_HOSTNAME` (and
  `OWNMAIL_ACME_EMAIL`) into a `.env` file next to it, `docker compose up -d`, then
  `docker compose logs ownmail | grep setup_code`. Step by step, with
  ports, reverse DNS and certificates: [docs/Docker.md](docs/Docker.md).
- **`docker run` behind your own reverse proxy:** the image
  `ghcr.io/ownlabs-dev/ownmail` (`X.Y.Z`/`X.Y`/`X`/`latest` from releases,
  `edge` from `main`; `linux/amd64` and `linux/arm64`; see
  [docs/Releases.md](docs/Releases.md)), see
  [docs/Docker.md](docs/Docker.md#behind-your-own-reverse-proxy).
- **systemd** on a server without containers:
  [`deploy/ownmail.service`](deploy/ownmail.service), see
  [docs/systemd.md](docs/systemd.md).
- **Coolify**, as one option among these:
  [`deploy/coolify/`](deploy/coolify/) has a file for Coolify's Traefik
  proxy and one for its Caddy proxy, see [docs/Coolify.md](docs/Coolify.md).

From source:

```sh
go build -o ownmail ./cmd/ownmail
./ownmail serve -data /var/lib/ownmail -hostname mail.example.com
```

`serve` runs the mail service (ports 25, 587, 465, 993, 4190) and serves on
`-listen` (default `:8080`, plain HTTP meant to sit behind a reverse proxy
that terminates HTTPS for the mail server's name):

| Path | What |
|------|------|
| `/api/mcp` | the administration for AI programs, with an access token ([docs/MCP.md](docs/MCP.md)) |
| `/api/...` | the administration API (session or access token) |
| `/account/api/`, `/dav/`, `/.well-known/caldav`, `/.well-known/carddav` | the mailbox's own account, calendars and contacts |
| `/mcp`, `/oauth/...`, `/.well-known/oauth-...` | access for AI programs per mailbox |
| `/.well-known/acme-challenge/...` | the mail server's certificate (`-tls acme`; the reverse proxy must pass port 80's challenges for the mail server's name on, as Caddy does and Traefik does not, see [docs/Docker.md](docs/Docker.md#certificates)) |
| `/mail/config-v1.1.xml`, `/autodiscover/autodiscover.xml` | settings for mail programs (under `autoconfig.<domain>` and `autodiscover.<domain>`; the reverse proxy needs certificates for those names, see [docs/Docker.md](docs/Docker.md#settings-for-mail-programs)) |
| `/admin`, `/admin/...` | the administration in the browser (with the `webui` build tag) |
| `/`, everything else | mailbox users sign in with their address and password and manage their own mailbox (with the `webui` build tag; a short note otherwise) |

On the first start, OwnMail prints a one-time **setup code** to its log.
Open the web interface and create the first admin with it (or
`POST /api/setup` with `{"code", "email", "password"}`); without the code
nobody can take over a fresh server.

### Flags

Every flag can also be set in the environment as `OWNMAIL_<NAME>` (`-data`
is `OWNMAIL_DATA`, `-trusted-proxies` is `OWNMAIL_TRUSTED_PROXIES`); a flag
on the command line wins.

| Flag | Default | |
|------|---------|---|
| `-data` | `/data` | database, secret key, mail, certificates |
| `-listen` | `:8080` | web interface and API |
| `-hostname` | | the mail server's name; set here, it cannot be changed in the settings |
| `-tls` | `acme` | `acme` (Let's Encrypt over HTTP on `-listen`), `internal` (self-signed) or `files` |
| `-tls-cert`, `-tls-key` | | certificate and key for `-tls files` |
| `-acme-email` | | e-mail for the certificate authority |
| `-trusted-proxies` | | CIDRs whose `X-Forwarded-For`/`X-Forwarded-Proto` are believed |
| `-insecure-http` | off | let the admin cookie work over plain HTTP on any name (test setups only) |
| `-server-ip` | | the server's public addresses, for the DNS records to enter |
| `-smtp`, `-submission`, `-submissions`, `-imaps`, `-managesieve` | `:25`, `:587`, `:465`, `:993`, `:4190` | mail ports (`""` turns one off) |
| `-update-check` | on | look for new versions every 6 hours; `false` turns it off for good ([docs/Updates.md](docs/Updates.md)) |
| `-updates-dir` | | the volume shared with the update container (`ownmail updater`), which then updates OwnMail on a click |

### Behind a reverse proxy

Tell OwnMail which proxy terminates HTTPS in front of it, so it sees each
client's real address (sign-in limits count per client) and knows the
connection is secure, for example with a proxy on the same server:

```sh
OWNMAIL_DATA=/data \
OWNMAIL_HOSTNAME=mail.example.com \
OWNMAIL_ACME_EMAIL=you@example.com \
OWNMAIL_TRUSTED_PROXIES=127.0.0.1/32,::1/128 \
ownmail serve
```

The compose file and the systemd unit already set it for their proxy.

Without it every client looks like the proxy; OwnMail logs a warning when
requests with forwarding headers come from an address it does not trust.
The admin session cookie is always marked secure (`__Host-` prefix) unless
OwnMail is opened as `localhost` or a loopback address, or `-insecure-http`
is set.

### Locally

```sh
go build -o /tmp/ownmail ./cmd/ownmail
/tmp/ownmail serve -data /tmp/ownmail-data -listen 127.0.0.1:8080 \
  -hostname mail.localhost -tls internal \
  -smtp 127.0.0.1:2525 -submission 127.0.0.1:2587 -submissions 127.0.0.1:2465 \
  -imaps 127.0.0.1:2993 -managesieve 127.0.0.1:4190
```

Keep `-data` short: the mail service's admin socket lives in
`<data>/run/admin.sock`, and Unix socket paths are limited to about 100
characters. Then, with the setup code from the log:

```sh
curl -c jar -X POST localhost:8080/api/setup \
  -d '{"code":"…","email":"you@example.com","password":"…"}'
H='X-Ownmail-Request: 1'   # every changing request with a session needs it
curl -b jar -H "$H" -X POST localhost:8080/api/mail/domains -d '{"domain":"example.test"}'
curl -b jar -H "$H" -X POST localhost:8080/api/mail/domains/example.test/activate
curl -b jar -H "$H" -X POST localhost:8080/api/mail/domains/example.test/mailboxes \
  -d '{"local_part":"info","password":"…"}'
curl -b jar localhost:8080/api/mail/domains/example.test/records
```

`activate` makes a domain receive mail before its MX record points here
(useful locally); otherwise OwnMail activates it by itself once the MX
record is in place.

### Lost the admin password

```sh
ownmail admin reset-password -data /var/lib/ownmail you@example.com
```

prints a new password, ends every session of that admin and turns their
two-factor sign-in off.

### Backups

Set up in the administration under **Backups**: encrypted, incremental
backups of the database, the key, the mail and the certificates to a
Hetzner Storage Box, another SFTP server, S3-compatible storage or a
folder, daily with a retention rule, run inside `ownmail serve`. Single
mailboxes can be left out of backups and restored into a new folder, also
from an ownpanel server's backups. `ownmail backup`, `ownmail
backup-target` and `ownmail restore` (the whole server into a data
directory) do the same on the command line. Everything is in
[docs/Backups.md](docs/Backups.md).
### Updates

OwnMail shows a notice when a new release is out and, with the update
container of `docker-compose.yml` or a deploy hook (Coolify), updates itself
when an administrator clicks "Update now" under Settings → Updates; it goes
back to the old version if the new one does not start. The update container
can control Docker on the server. Details: [docs/Updates.md](docs/Updates.md).

## Web interface

Two pages in the browser, both in [`web/`](web/) (React, Vite; see
[web/README.md](web/README.md)). `make build` builds them into
`internal/webui/dist` and then `bin/ownmail` with the `webui` build tag,
which embeds them. A plain `go build` leaves them out and answers a short
note instead.

**`https://<mail host>/admin/`** is the administration: first-run setup
with the code from the log, sign-in, domains with the DNS records to enter
(each with a copy button and whether it is in place, missing or different,
plus the reverse name of the server), mailboxes (password, app passwords,
devices and the Apple setup file, sharing, out-of-office and forwarding,
access for AI programs, import and download), forwarding addresses,
organisations, server status, activity, settings, backups (encrypted, on a
schedule, to a Storage Box, SFTP, S3-compatible storage or a folder, with
restoring single mailboxes; [docs/Backups.md](docs/Backups.md)),
administrators (of the whole server, or of some domains only; see
[docs/Usage.md](docs/Usage.md#administrators)), access tokens for AI programs and scripts
([docs/MCP.md](docs/MCP.md)) and the own password.

**`https://<mail host>/`** is for the people with a mailbox: they sign in
with their address and password and manage their own settings (password,
two-factor sign-in, app passwords, devices, calendars and contacts, sharing, out-of-office,
forwarding where allowed, filters, connected AI programs).

## Development

```sh
make test                      # go vet + go test
go test -race ./...            # what CI runs
cd web && npm ci && npm run lint && npm test -- --run && npm run build
make build                     # bin/ownmail with the web interface
```

Node comes from nvm on the maintainer's machine; the Makefile loads it.

## License

AGPL-3.0, see [LICENSE](LICENSE).
