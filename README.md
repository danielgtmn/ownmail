# OwnMail

OwnMail is a self-hosted mail server written in Go: it receives, stores,
filters and sends e-mail for your own domains and offers calendars,
contacts and access for AI programs on the same host. It does not run
Postfix, Dovecot or any other mail product next to it.

OwnMail runs on its own, as one container (for example on Coolify) or as a
service on a server. It tells you which DNS records to enter at your DNS
provider; you add them there yourself.

> **Status:** early. The mail server itself (SMTP, IMAP, filtering, queue,
> calendars and contacts) was moved here from
> [ownpanel](https://github.com/danielgtmn/ownpanel), where it ran under the
> panel's control. The standalone administration (its own sign-in, web
> interface and the list of DNS records) is being built now.

## Development

```sh
go vet ./...
go test -race ./...
```

## License

AGPL-3.0, see [LICENSE](LICENSE).
