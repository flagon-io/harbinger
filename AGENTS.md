# Harbinger

The platform a business runs on, whatever the business: a domain-agnostic core with apps on top (CRM, ERP, and
whatever else a business needs). The core knows no domain: a domain's words (deals, invoices, stock) live in its
app, never in the platform. Owned by Flagon, Inc., and open source under the MIT
License ([LICENSE](LICENSE)). Staging is `useharbinger.dev`; production is `useharbinger.com`, showing coming soon until launch.

This repository starts minimal and grows only as we need it. Add a piece when a change needs it, not before. How it's
built, and why: [docs/engineering/architecture.md](docs/engineering/architecture.md).

## Layout

| Path                  | What                                                                                             |
| --------------------- | ------------------------------------------------------------------------------------------------ |
| `cmd/harbinger/`      | The API's one binary: `serve`, `migrate` (Fly's release command) and `healthcheck`.              |
| `cmd/routing-solver/` | The routing engine's solver: VROOM behind a small HTTP front, in an image of its own.            |
| `internal/`           | The platform every service uses: config, the HTTP server, the database, migrations, tenancy.     |
| `services/<name>/`    | One service each: its routes, its schema and its migrations. `example` is the reference to copy. |
| `web/www/`            | The public site, at the bare domain: Next.js (App Router, TypeScript, Tailwind).                 |
| `web/app/`            | The signed-in product, at `app.` (later a workspace's own subdomain too): Next.js, as www.       |
| `web/docs/`           | The documentation site: Next.js on Fumadocs, served at `docs.`.                                  |
| `web/sudo/`           | The operators' console, at `sudo.`, behind its gate: Next.js, as the app.                        |
| `web/ui/`             | The design system: shadcn/ui's components (Base UI), our tokens, themes and faces.               |
| `web/config/`         | What the web apps share: the environment check at boot, the headers, and the pricing catalog.    |
| `web/a11y/`           | The accessibility checks, in a browser: axe, each page's structure, the keyboard (`make a11y`).  |
| `compose.yml`         | Local Postgres (`make up`).                                                                      |
| `.docker/`            | The images: the API, and the web apps (a target each).                                           |
| `.deploy/fly/<env>/`  | Each environment's Fly apps.                                                                     |
| `docs/`               | The team's docs, a folder a section, rendered by the docs site: product, engineering, design.    |

One Go module at the root; one pnpm workspace over `web/*`.

## Commands

`make help` lists every target. The ones you'll use: `make setup` once, then `make dev`, `make test`, `make lint` and
`make fmt`. CI runs the same targets. After changing a service's migrations or `queries.sql`, run `make generate`.

## Rules

- **The playbook is the standard.** How we build follows the owner's playbook at
  [syntaqx.com/docs](https://www.syntaqx.com/docs) (an MCP server serves it: search, then read). Check it before
  designing anything and again when reviewing what landed, and cite the pages you followed. Its reference books
  (`/books/...`) describe how an industry works, not the owner's view, except their "My default" and "My rule" lines.
  Where this repository, a request or your own judgment disagrees with the playbook, don't pick a side quietly: say
  so, with both positions, so the owner can decide whether the code or the playbook is wrong.
- **Fail closed.** `APP_ENV` has no default (`local`, `test`, `staging`, `production`). Local shortcuts, such as
  default values, apply only with `APP_ENV=local`. Anywhere else a missing setting stops the process from starting,
  the web apps' included.
- **Environment names are written out in full**: `production`, never `prod`.
- **No cloud-only features.** Everything Harbinger Cloud runs is in this repository under the MIT License: no
  enterprise edition, no separately licensed code, no feature held back for Cloud. Cloud differs only in who runs it.
- **Tenants are isolated by Postgres, not by code.** Every tenant-owned table has `tenant_id`, leading its indexes, and
  row-level security enabled and forced with a policy; `harbinger migrate` refuses to finish otherwise. Queries never
  name a tenant: they run in `database.InTenant`. People call a tenant a workspace, and may belong to several: a
  request names its workspace by ID in the path (`/workspaces/{workspaceId}/...`), and the edge makes it the tenant
  only through the caller's membership, found from their session; never from a request body or a client's header
  alone. Another tenant's resource is 404, never 403. Every test involving tenants uses two.
- **Services keep to themselves.** A service never imports another service, reads another's tables or shares its
  schema, and the platform under `internal/` never imports a service (`internal/service`'s test checks). Each service
  owns its migrations. Services call each other only over HTTP, through the callee's client package (in-process by
  default, remote when `<NAME>_URL` is set), never as Go functions, even in one process
  ([how services talk](docs/engineering/architecture.md#how-services-talk-to-each-other)).
- **Migrations are forward-only and safe to run beside the old code** (expand, then contract, a deploy apart). They run
  before the code that needs them, as Fly's release command. A new one is named for the UTC time it was written,
  `YYYYMMDDHHMMSS_name.sql` (`make migration IN=services/<name> NAME=<what_it_does>`), never the next number, and may
  land, and apply, before or after one written later.
- **API responses**: bare JSON, snake_case fields, times in UTC (RFC 3339), empty lists `[]`. Every error is
  `{"message": …, "errors": {field: [...]}}` (`internal/httpapi`). Paths are plural, kebab-case nouns, flat, with no
  app in them. Each top-level resource name is given out once, to one service, in `internal/httpapi/resources.go`;
  the API won't start with an operation under a name that isn't its service's own.
- **Writes are offline-ready**: a create takes a client-made TypeID, every write an `Idempotency-Key`, every record a
  `version` (its `ETag`; `If-Match` is 412), every object a changes feed with tombstones (deletes are soft), and each
  object is append-only or mergeable ([offline-ready writes](docs/engineering/architecture.md#offline-ready-writes)).
- **JSON is `encoding/json/v2`** everywhere, with `encoding/json/jsontext` for tokens and raw values; lint refuses
  `encoding/json`. Names match exactly as written, so every struct read from JSON carries its tags, tests' too.
- **IDs: TypeIDs over UUIDv7 storage.** Outside a service an ID is a TypeID (`user_01kc54x3swfmn9p7jcbnq7z2mv`); its
  column stays a UUIDv7 `uuid`. A service's boundary (responses, bodies, paths, queries, events, webhooks, internal
  calls) uses `internal/typeid`'s types, which add the prefix going out and check it coming in: an ID of the wrong
  type is 422. Each prefix is given out once, in `internal/typeid/prefixes.go`.
- **Every operation is documented.** Services register Huma operations, each with a summary, a description and
  examples; the API won't start without them. The API serves its OpenAPI document, and the docs site renders the
  reference from it (`/api/reference`): nothing to regenerate or commit.
- **Never print a secret** or an environment variable's value, in logs, errors, output or docs. Check only whether
  it's set.
- **Logs are JSON on stdout** through `log/slog`, with the request's context, so each line carries its `request_id`.
  Log route templates, never raw paths or query strings, and never personal data.
- **Latest versions** of every dependency, checked, not recalled, and at least three days old. Add a dependency only
  when it earns its place, and say why in the change that adds it. Actions are referenced by major tag (`actions/checkout@v7`) and locked to a commit in `.github/workflows/actions.lock` (`make actions-lock`, checked in CI); base images to a major or minor version, so patches arrive on their own.
- **shadcn's files are never edited.** `web/ui/src/components/ui/` and shadcn's hooks and lib files stay exactly as its
  CLI writes them, so `shadcn add --all --overwrite` updates them without losing anything. Change their look with
  tokens or plain CSS in `globals.css`, their behavior with a component of ours that wraps them (`web/ui/README.md`).
  Anything that corrects shadcn is marked `shadcn override: <id>` and listed with a canary in
  `web/ui/src/shadcn-overrides.test.ts`, which fails when shadcn changes what it works around, so we drop ours once
  shadcn fixes it ([docs/design/shadcn.md](docs/design/shadcn.md)).
- **Tailwind classes are canonical** (`max-w-88`, never `max-w-[22rem]`) and sorted, in our files: Prettier sorts them, and ESLint
  fails on a non-canonical, unknown, conflicting, duplicated or deprecated one (`web/config/eslint.tailwind.mjs`).
- **TypeScript 7** checks types (`@typescript/native`); `typescript` is its version-6 JavaScript API, which Next.js and
  ESLint still call into. Keep both.
- **The Makefile and scripts run everywhere**: macOS's make 3.81 and bash 3.2, and Git Bash on Windows.
- **Every change ships with its tests**, against real Postgres where there's a database: never a mock of what we own.
- **Commits and pull requests**: Conventional Commits (`feat(tenants): add tenant creation`), imperative and lowercase,
  with a body saying why. Pull requests are squash-merged, titled as their commit, one per effort (follow-ups fold into
  it; size is no reason to split one), with the template's four sections.
- **Never leave anything running.** Stop every dev server, container and watcher you started.
- **Diagrams are SVG files**, never ASCII art: beside the doc, referenced as an image (`web/docs/AGENTS.md`).
- **Name the pattern, never another product** in docs, copy, commits and pull requests.
- **Go's race detector** needs cgo, which Windows machines here don't have: run `go test -race` on Linux (CI does).
