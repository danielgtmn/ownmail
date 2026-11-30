# OwnMail web

The administration of OwnMail in the browser: React 19, TypeScript, Vite and ui-sdk. It started as a
port of the e-mail part of [ownpanel](https://github.com/danielgtmn/ownpanel)'s web app.

## Run

```sh
npm ci
npm run dev      # http://localhost:5173, forwards /api to http://127.0.0.1:8080
```

Start `ownmail serve -listen 127.0.0.1:8080 …` first (see the main README).

## Build and check

```sh
npm run build    # type check, then bundle into ../internal/webui/dist
npm run lint
npm test -- --run
```

`make build` in the repository root runs the build and then builds `bin/ownmail` with the app embedded.

## Pages

| Address | Page |
|---------|------|
| `#/domains` | the domains (the start page; `?new=1&domain=…` opens the add dialog) |
| `#/domains/<domain>` | its mailboxes and forwarding; `/dns` the records to enter with their check state; `/settings` AI access, organisation, delete |
| `#/domains/<domain>/mailboxes/<local part>` | one mailbox: password, devices and app passwords, sharing, out-of-office and forwarding, AI access, import and download |
| `#/organisations` | organisations, the groups of domains whose mailboxes may share |
| `#/status` | the mail service and the checks other mail servers see |
| `#/activity` | what administrators and the mail server did |
| `#/settings` | name of the mail server, its addresses, postmaster, spam checks, certificate (`?edit=name` opens the name) |
| `#/admins` | who can sign in here |

Before anyone is signed in, the app shows the first-run setup (while the server has no administrator; it asks
for the setup code from the server's log) or the sign-in. Every request that changes something carries the
`X-Ownmail-Request` header (see `src/shared/api/client.ts`).
