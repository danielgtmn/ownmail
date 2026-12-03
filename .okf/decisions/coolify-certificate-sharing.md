---
type: Decision
title: Certificate sharing on Coolify
description: On Coolify with Traefik as the proxy, the mail ports use the certificate Traefik already holds, copied by a helper, because Traefik answers every ACME HTTP challenge itself; with Caddy as the proxy this is not needed.
tags: [decision, tls, coolify, deployment]
generated: { by: claude-code/claude-opus-5-5, at: 2026-11-30T15:00:00Z }
sources:
  - id: pr-3
    resource: https://github.com/ownlabs-dev/ownmail/pull/3
    title: "PR #3: container image and Coolify setup"
  - id: commit-certs-check
    resource: https://github.com/ownlabs-dev/ownmail/commit/47e5017
    title: "Commit 47e5017: fix: copy Traefik's certificate only after checking it"
  - id: coolify-dir
    resource: https://github.com/ownlabs-dev/ownmail/tree/main/deploy/coolify
    title: deploy/coolify/ (docker-compose.yml, traefik-certs.sh)
  - id: coolify-proxies
    resource: https://coolify.io/docs/knowledge-base/server/proxies
    title: Coolify docs, server proxies (Traefik or Caddy)
  - id: docs-coolify
    resource: https://github.com/ownlabs-dev/ownmail/blob/main/docs/Coolify.md
    title: docs/Coolify.md
---

# Decision

On a Coolify server whose proxy is Traefik, OwnMail runs with `-tls files`, and a helper
(`deploy/coolify/traefik-certs.sh`, same image, reading Traefik's
`acme.json` read-only) copies the certificate Traefik already holds for the
mail host into a shared volume, again after every renewal.[^pr-3] [^coolify-dir]

# Why

The plan in issue #1 was `-tls acme` with Coolify's proxy passing the
challenge on. But Traefik v3 answers **every**
`/.well-known/acme-challenge/` request on port 80 itself, whatever the
router priority; tested with Traefik set up like Coolify, a challenge for
the mail host never reached the container. Traefik's `allowACMEBypass`
would work but changes the proxy for every site on the server, so it is
documented only as the not-recommended alternative.[^pr-3] [^docs-coolify]

# Consequences

* The helper checks every step before replacing the files: certificate and
  key decode to PEM, parse, belong together, name the mail host and have
  not expired; of several entries the one with the mail host as main name
  that ends last wins; wildcards are not used. A failed copy leaves the
  good pair in place.[^commit-certs-check]
* The helper runs with `CHOWN` only, no network, read-only and
  `no-new-privileges`.[^commit-certs-check]
* **Only for Traefik.** Coolify lets a server use Traefik or Caddy as its
  proxy. Caddy passes ACME HTTP-01 tokens it does not know on to the
  upstream, so behind Caddy OwnMail can get its own certificate with
  `-tls acme` and the copy helper is not needed; a Caddy variant of the
  compose file (`deploy/coolify/docker-compose.caddy.yml`) covers that setup.
  `docs/Coolify.md` says which setup to use.[^coolify-proxies] [^docs-coolify]
* On other Docker servers the generic compose file uses a small Caddy in
  front, which does pass challenges on or shares its certificate; see
  [Packaging](/subsystems/packaging.md).

[^pr-3]: "PR #3: container image and Coolify setup"
[^coolify-dir]: deploy/coolify/ (docker-compose.yml, traefik-certs.sh)
[^docs-coolify]: docs/Coolify.md
[^commit-certs-check]: "Commit 47e5017: fix: copy Traefik's certificate only after checking it"
[^coolify-proxies]: Coolify docs, server proxies (Traefik or Caddy)
