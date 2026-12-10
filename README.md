# Harbinger

The platform a business runs on, whatever the business: a domain-agnostic core, configured rather than customized, with
modules on top for what each one does (CRM, ERP, and whatever else a business needs). What it can't do yet, you can build it to do. Built and owned by Flagon, Inc. The engineering team (`@flagon-io/engineering`) owns this repository.
Open source under the [MIT License](LICENSE).

| Environment | Where                                                                                                     |
| ----------- | --------------------------------------------------------------------------------------------------------- |
| staging     | <https://useharbinger.dev>, <https://docs.useharbinger.dev> and <https://api.useharbinger.dev>, on Fly.io |
| production  | <https://useharbinger.com>, coming soon until launch                                                      |

To use Harbinger rather than build it, Harbinger Cloud is at <https://useharbinger.com>, run by Flagon. Questions and
support, for Cloud and self-hosting alike, are on [Discord](https://discord.gg/dtYQs6rPXN).

## Host it yourself

What a self-hosted install runs is the API, Postgres and the app; the docs site and the public site are there if you
want them. To try it on one machine, with Docker:

```sh
cd .deploy/compose
cp example.env .env   # three passwords, and how email is sent
docker compose up --build --wait
```

The [self-hosting guide](web/docs/content/docs/get-started/self-hosting/index.mdx) covers installing it on your own
servers behind any reverse proxy, and [every setting](web/docs/content/docs/get-started/self-hosting/settings.mdx).
`make self-host-check` proves the example still runs.

## Develop it

You need Go 1.27, Node 26 (`.nvmrc`), pnpm 12 and Docker.

```sh
make setup   # once: the dependencies, local Postgres and its pooler, Mailpit and RustFS, the migrations, the seeded accounts
make dev     # the API on :8080, the app on http://localhost:3002, www on :3000 and the docs on :3001
```

`make down` stops them when you're done. `make help` lists every target. Mail the API sends lands in Mailpit
(<http://localhost:8025>); files it keeps, avatars, in RustFS's `harbinger-avatars` bucket (<http://localhost:9001>).
If another project holds a port, move ours: `HARBINGER_POSTGRES_PORT`, `HARBINGER_RUSTFS_PORT`.

To sign in, pick a seeded account from the menu in the sign-in page's email field: someone new, a workspace's owner, a
member, someone in two workspaces, an app's publisher ([`internal/seed`](internal/seed/seed.go)), with apps installed
and asked for. `make seed` puts them all back as written, signing them out; `make seed-missing` makes only what's missing. Staging has them too, and production never
does ([docs/engineering/deployment.md](docs/engineering/deployment.md#seeded-accounts)).

## Test it

```sh
make test    # every test: Go's (against local Postgres and RustFS: `make up` first) and the web workspace's
make lint    # every check CI runs, changing nothing; `make fmt` fixes formatting
```

## Deploy and roll back

Every push to `main` that passes CI deploys staging, smoke-tests it, then promotes the same images to production and
smoke-tests that. Rolling back is a revert, or redeploying an earlier image:
[docs/engineering/deployment.md](docs/engineering/deployment.md).

## Where the rest is

- [CONTRIBUTING.md](CONTRIBUTING.md): how to report a bug, ask a question or send a change.
- [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md): how everyone here treats each other, the Contributor Covenant.
- [AGENTS.md](AGENTS.md): the rules every change follows, for people and agents alike.
- [docs/engineering/architecture.md](docs/engineering/architecture.md): how it's built, and why.
- [docs/engineering/deployment.md](docs/engineering/deployment.md): how our own staging and production run on Fly.io,
  the smoke tests, launching, and rolling back. Self-hosting needs none of it.
- [docs/engineering/apps.md](docs/engineering/apps.md): how apps reach a person's workspaces, by OAuth and the MCP
  server.
- [services/example](services/example/README.md): the reference every service is copied from.
- [ACCESSIBILITY.md](ACCESSIBILITY.md): the accessibility we aim for, how it's checked, and how to report a barrier.
