---
title: Architecture
description: How Harbinger is built, and why.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Harbinger is a modular monolith: one Go API hosting every service, two Next.js apps in front of it, Postgres keeping
tenants apart. Services talk to each other only over HTTP, so any set of them can run as a process of its own by a
change of setting, behind the API, which stays the only public door. The rules every change follows are in [AGENTS.md](../../AGENTS.md); this page says how the system is
built and why.

## What it is

A platform, not an application: the core every business needs (tenants, identity, an API, webhooks, the data and
the rules about it), and apps on top for what a business does. A CRM and an ERP are each an app, and
neither of them is the core. We prefer configuration over convention: a business shapes Harbinger to itself, and
where configuration runs out, an app extends it. So the core stays domain-agnostic. A domain's words (deals,
invoices, stock) live in its app, never in `internal/` or the platform's services. Harbinger's apps are
published, listed and installed in a workspace as anyone's app is, each one's code a service here
([the marketplace](marketplace.md#harbingers-own-apps)).

## The shape

![A person's browser calls the app at app.useharbinger.com, and www and the docs site, over HTTPS; an agent's MCP client calls the API's MCP server at mcp.useharbinger.com; inside Fly's private network, the app calls the API's HTTP API on Flycast; the API is one Go process whose HTTP API and MCP server hand requests in process to its services, on the platform in internal/; it uses Postgres over the private network, with a schema per service and rows isolated by tenant.](diagrams/the-shape.svg)

Four deployables: the API, www, the app and the docs. An install needs only the API, Postgres and the app; the docs
and a public site are optional, and each process links to the others only by the addresses its settings name
(`APP_PUBLIC_URL`, `SITE_PUBLIC_URL`, `DOCS_PUBLIC_URL`, the site and the docs each `none` without one), never by
guessing from its own. We run all four, each its own Fly app in each environment. Production is on
`useharbinger.com`, as drawn (www and the docs in one box); staging is the same on `useharbinger.dev`. Until launch, production is coming soon
(`COMING_SOON`): www and the docs show one page, the app sends every page to it, and the API answers its probes alone.
An install may run a single workspace (`WORKSPACE_MODE=single`): the API makes one and signs people up to it by
invitation, the app shows that one, and www sends every page to the app
([single-workspace mode](workspaces.md#single-workspace-mode)).

- **www** is the public site, at the bare domain: what Harbinger is, pricing, the legal pages. It calls nothing; its
  sign-in and sign-up links go to the app, and any other path (a workspace, settings) redirects there permanently,
  its path and query kept.
- **The app** is the signed-in product, on a host of its own, `app.useharbinger.com`: signing in and up, workspaces,
  settings, authorizing an app. Apart from the public site, each is deployed, scaled and secured for what it serves,
  and the session's cookie, host-only, never reaches www. What www gets instead is a hint on the domain the install's
  sites share (`COOKIE_DOMAIN`, `harbinger-signed-in`), kept in step with the session by the app's proxy, so its header offers "Open app"; the
  hint grants nothing, and nothing but that header reads it. The app's server renders pages and calls the API on
  Flycast; the browser talks only to the app. Later, a workspace's own subdomain (`acme.useharbinger.com`) is served
  by it too, so a workspace is found from the host as well as the path.
- **docs** is the documentation site, on Fumadocs: every page is a markdown file, the public sections' in
  `web/docs/content/docs` and the team's in the repository's `docs/`, a folder a section, shown everywhere but
  production.
- **The API** is public at `api.useharbinger.com`, for its own callers. The app reaches it on Flycast, inside Fly's
  private network, so its requests never leave Fly.
- **The MCP server** is the API's too, on a host of its own, `mcp.useharbinger.com`, for agents' MCP clients. The
  API tells its requests by `Host`, against `MCP_PUBLIC_URL`, and serves nothing else there
  ([the MCP server](apps.md#the-mcp-server)).

## The infrastructure

![A browser and an agent's MCP client reach every public host through Cloudflare, over HTTPS: its proxy (TLS in Full (strict) mode, and its WAF), its cache of static assets, and the origin lock, which adds the origin secret to every request. Cloudflare passes each request to the Fly app behind the host: the app at app.useharbinger.com, www and the docs at useharbinger.com and docs.useharbinger.com, the API at api.useharbinger.com and mcp.useharbinger.com. Inside Fly's private network the app and the docs call the API on Flycast, and the API reaches Fly Managed Postgres through PgBouncer and, for migrations, directly. Over HTTPS, the API calls Tigris for avatars, Resend for email and PostHog for errors and analytics.](diagrams/infrastructure.svg)

Each environment is one Cloudflare zone in front of four Fly apps in `iad`, and the services they call.

- **Cloudflare** is the edge: DNS for both domains, and the proxy in front of every public host
  ([deployment](deployment.md#the-edge)). It connects to Fly over HTTPS and checks Fly's certificate (Full (strict)),
  keeps static assets alone in its cache, and adds the environment's origin secret to every request, which every app
  checks: a request without it came around the edge, straight to Fly. Fly issues each host's certificate, renewed by
  DNS behind the proxy.
- **Fly** runs the four apps, each on its own Machines, and their private network. The app and the docs call the API
  on Flycast, inside it; Fly's checks reach each Machine directly.
- **Postgres** is Fly's Managed Postgres, a cluster per environment. The API queries it as the app role through
  PgBouncer in transaction mode, where the plan has one, and migrates it as the owner directly
  ([deployment](deployment.md#behind-the-pooler)).
- **The routing engine** is two private Fly apps the API calls on Flycast alone, with no public address: Valhalla for
  travel times on one region's roads, and VROOM, the solver, each stopped when idle ([routing](routing.md)).
- **Tigris** keeps people's pictures, a bucket per environment; the browser uploads to it by a URL the API presigns
  ([data](#data)).
- **Resend** sends the API's email, from each environment's own domain.
- **PostHog** takes errors and analytics from every app ([observability](observability.md)); the browser's go through
  the app's own origin, `/ingest`.

## A modular monolith

The API is one Go module and one binary. By default one process hosts every service, each a package under
`services/<name>` that implements `service.Service`: its name, its migrations and its operations. Any set of them can
run as a process of its own, behind the API ([splitting a service out](#splitting-a-service-out)).

Each service owns its routes (its top-level collections, each name given to it once in
[`httpapi.Resources`](#requests)), its schema (named after it) and its migrations, embedded in
its package and recorded in its own version table. Services never import each other, read each other's tables or share
a schema. They talk only through each other's HTTP contracts ([how services talk](#how-services-talk-to-each-other)),
and, once it's built, through events each records in its own schema and others follow
([events and the outbox](events.md)). The platform in `internal/` never imports a service.
[`internal/service`'s test](../../internal/service/boundaries_test.go) checks both on every change, so a boundary can't
erode quietly.

When one service needs another, even in the same process, it calls it over HTTP, through the callee's client package
(`services/<name>/client`) and [`internal/rpc`](../../internal/rpc/rpc.go). The client is written against the callee's
internal endpoints, which aren't on the public API, and has two transports. In process, the default, a request is
handed straight to the service's internal handler, with no network and no retry. Remote, when `<NAME>_URL` names the
process running the service, it goes there over HTTP/2, with a deadline on each attempt and retries when the service
can't be reached. Internal endpoints are idempotent, so a retry is safe. A process serves its services' internal
endpoints to others only on its internal listener (`INTERNAL_PORT`), each under its name (`/apps/authenticate`),
meant for the private network and never routed publicly. Either way, every call carries a
[service token](#service-tokens) saying who it's for, checked before the endpoint runs: without a valid one it's 403,
never 401, which an endpoint answers about the credential it was asked to prove. A service imports nothing of
another's but its client, and a client imports nothing from `services/`, so it can't reach past the contract: the same
test checks both.

No service is called as Go, by the edge or another service. The edge proves a session's token or a
personal access token through the identity client, an OAuth access token through the apps client, a workspace access
token through the tenants client (`cmd/harbinger` routes each by its prefix), and asks whether a person belongs to a
workspace through the tenants client (`POST /memberships`). identity also emails a person for another service (`POST /messages`, accepted with 202 and sent through its outbox,
once per `Idempotency-Key`), so the address never
leaves it: the sender names the notification's category and the workspace it's about, and identity sends it where the
person's notification settings say, or not at all when they've turned it off.

That keeps every service movable. Any one can run as a process of its own (`harbinger serve --services=tenants`) or
move to its own database, without changing the others. We split one out only for a concrete reason: a different
scaling profile, a compliance boundary, its own deploy cadence. "It would be cleaner" isn't one.

One Go module, not one per service: our services ship together from one repository, so they're packages, not
separately versioned modules. A single `go.mod` means one set of dependency versions and one Dependabot entry.

[`services/example`](../../services/example/README.md) is the reference every service is copied from. It does each thing
a service does once, the way every service does it, and is never deployed.

| Service      | What it owns                                                                                                                                                   | State                                      |
| ------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| `identity`   | Who people are and how they sign in: their addresses, passwords, sessions, codes, tokens and avatars.                                                          | Users, sessions, tokens, avatars           |
| `tenants`    | The control plane: workspaces (tenants), who belongs to each with what role, and each one's plan.                                                              | Workspaces, plans                          |
| `webhooks`   | A workspace's webhooks: its endpoints and their secrets, delivering signed events with retries.                                                                | Endpoints, `ping`                          |
| `apps`       | The registry of apps, their manifests and installations, and the OAuth 2.1 authorization server ([apps](apps.md)).                                             | OAuth, registered and installed apps       |
| `billing`    | The payment provider's side of a workspace: its customer, its card, the webhook ([billing](billing.md)).                                                       | Cards; off unless configured               |
| `ai`         | Models behind a provider seam, the assistant's conversations, what they use, and each workspace's AI policy ([the assistant](assistant.md)).                   | The assistant; off without a provider      |
| `connectors` | Accounts connected at other systems ([connectors](connectors.md)): members' calendars synced both ways, busy times and calendar entries, and contacts imports. | Connections, calendar sync, test providers |
| `exports`    | A workspace's exports and imports, through every part's seam ([import and export](import-and-export.md)).                                                      | Export, import with dry run and undo       |
| `example`    | Notes: the reference, never deployed.                                                                                                                          | Complete, tested                           |
| Service              | What it owns                                                                                                                                 | State                                 |
| -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------- |
| `identity`           | Who people are and how they sign in: their addresses, passwords, sessions, codes, tokens and avatars.                                        | Users, sessions, tokens, avatars      |
| `tenants`            | The control plane: workspaces (tenants), who belongs to each with what role, and each one's plan.                                            | Workspaces, plans                     |
| `webhooks`           | A workspace's webhooks: its endpoints and their secrets, delivering signed events with retries.                                              | Endpoints, `ping`                     |
| `apps`               | The registry of apps, their manifests and installations, and the OAuth 2.1 authorization server ([apps](apps.md)).                           | OAuth, registered and installed apps  |
| `billing`            | The payment provider's side of a workspace: its customer, its card, the webhook ([billing](billing.md)).                                     | Cards; off unless configured          |
| `ai`                 | Models behind a provider seam, the assistant's conversations, what they use, and each workspace's AI policy ([the assistant](assistant.md)). | The assistant; off without a provider |
| `exports`            | A workspace's exports and imports, through every part's seam ([import and export](import-and-export.md)).                                    | Export, import with dry run and undo  |
| `applicationrecords` | Regulated application records, appended and never changed, and the jurisdictions whose rules they're kept by.                                | Records, corrections, CSV reports     |
| `example`            | Notes: the reference, never deployed.                                                                                                        | Complete, tested                      |
| Service      | What it owns                                                                                                                                            | State                                 |
| ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------- |
| `identity`   | Who people are and how they sign in: their addresses, passwords, sessions, codes, tokens and avatars.                                                   | Users, sessions, tokens, avatars      |
| `tenants`    | The control plane: workspaces (tenants), who belongs to each with what role, and each one's plan.                                                       | Workspaces, plans                     |
| `webhooks`   | A workspace's webhooks: its endpoints and their secrets, delivering signed events with retries.                                                         | Endpoints, `ping`                     |
| `apps`       | The registry of apps, their manifests and installations, and the OAuth 2.1 authorization server ([apps](apps.md)).                                      | OAuth, registered and installed apps  |
| `billing`    | The payment provider's side of a workspace: its customer, its card, the webhook ([billing](billing.md)).                                                | Cards; off unless configured          |
| `ai`         | Models behind a provider seam, the assistant's conversations, what they use, and each workspace's AI policy ([the assistant](assistant.md)).            | The assistant; off without a provider |
| `exports`    | A workspace's exports and imports, through every part's seam ([import and export](import-and-export.md)).                                               | Export, import with dry run and undo  |
| `agreements` | Service agreements: recurring work for a customer at a place, at a price, and the visits they make ([its README](../../services/agreements/README.md)). | Agreements, visits                    |
| `routing`    | Territories and route plans: a day's visits ordered into technicians' routes by the routing engine ([its README](../../services/routing/README.md)).    | Territories, plans                    |
| `example`    | Notes: the reference, never deployed.                                                                                                                   | Complete, tested                      |
| Service      | What it owns                                                                                                                                 | State                                 |
| ------------ | -------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------- |
| `identity`   | Who people are and how they sign in: their addresses, passwords, sessions, codes, tokens and avatars.                                        | Users, sessions, tokens, avatars      |
| `tenants`    | The control plane: workspaces (tenants), who belongs to each with what role, and each one's plan.                                            | Workspaces, plans                     |
| `webhooks`   | A workspace's webhooks: its endpoints and their secrets, delivering signed events with retries.                                              | Endpoints, `ping`                     |
| `apps`       | The registry of apps, their manifests and installations, and the OAuth 2.1 authorization server ([apps](apps.md)).                           | OAuth, registered and installed apps  |
| `billing`    | The payment provider's side of a workspace: its customer, its card, the webhook ([billing](billing.md)).                                     | Cards; off unless configured          |
| `ai`         | Models behind a provider seam, the assistant's conversations, what they use, and each workspace's AI policy ([the assistant](assistant.md)). | The assistant; off without a provider |
| `exports`    | A workspace's exports and imports, through every part's seam ([import and export](import-and-export.md)).                                    | Export, import with dry run and undo  |
| `catalog`    | What a workspace sells: its services and products, each with its price per unit, a foundation app.                                           | Items, the changes feed               |
| `scheduling` | What a workspace books, when each is open, the bookings and the open slots left, a foundation app.                                           | Resources, bookings, open slots       |
| `example`    | Notes: the reference, never deployed.                                                                                                        | Complete, tested                      |
| Service    | What it owns                                                                                                                                 | State                                 |
| ---------- | -------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------- |
| `identity` | Who people are and how they sign in: their addresses, passwords, sessions, codes, tokens and avatars.                                        | Users, sessions, tokens, avatars      |
| `tenants`  | The control plane: workspaces (tenants), who belongs to each with what role, and each one's plan.                                            | Workspaces, plans                     |
| `webhooks` | A workspace's webhooks: its endpoints and their secrets, delivering signed events with retries.                                              | Endpoints, `ping`                     |
| `apps`     | The registry of apps, their manifests and installations, and the OAuth 2.1 authorization server ([apps](apps.md)).                           | OAuth, registered and installed apps  |
| `billing`  | The payment provider's side of a workspace: its customer, its card, the webhook ([billing](billing.md)).                                     | Cards; off unless configured          |
| `ai`       | Models behind a provider seam, the assistant's conversations, what they use, and each workspace's AI policy ([the assistant](assistant.md)). | The assistant; off without a provider |
| `exports`  | A workspace's exports and imports, through every part's seam ([import and export](import-and-export.md)).                                    | Export, import with dry run and undo  |
| `objects`  | A workspace's objects and fields, and its configuration as versioned data ([objects and fields](objects-and-fields.md)).                     | Custom objects, versioned config      |
| `records`  | The records of custom objects, their values, numbers and periods, the directory references check, and the feed offline apps sync from.       | Records, offline sync                 |
| `catalog`  | What a workspace sells: its services and products, each with its price per unit, a foundation app.                                           | Items, the changes feed               |
| `example`  | Notes: the reference, never deployed.                                                                                                        | Complete, tested                      |

The platform serves one collection of its own beside them: the security log's (`securitylog.Reader`, in
[`internal/securitylog`](../../internal/securitylog/read.go)), a person's and a workspace's. It has a service's shape
and reads only its own schema. The names it shows come from identity, through identity's client, which `cmd/harbinger`
hands it as `securitylog.People`: the platform still imports no service.

### Apps own their parts

Every service, every page and every piece of code is one app's or the core's: never both, never two apps'. An app
isn't always one service: it's whatever services, pages and other files make it up, deployed and owned as a unit, so
the code still makes sense as the teams behind it grow.

**One map, in the apps registry.** Each first-party app's entry in the catalog
([`services/apps/catalog_data.go`](../../services/apps/catalog_data.go)) names its parts: `Services`, the services under
`services/` it's made of; `Paths`, anything else that's only its own (its docs, an image of its own); and `Team`, who
owns it, none yet. Its pages are its route group in the app, named for it (below). Whatever no app names is the
core's, whose services and page folders [`services/apps/owners.go`](../../services/apps/owners.go) names: today
`identity`, `tenants`, `webhooks`, `apps`, `billing`, `ai` and `exports`. A core entry in the catalog (Webhooks, API,
MCP and agents) is part of the core, so it names none. The names needn't match: the Pipeline app is the `sales`
service.

| Owner     | Services    | Pages                          |
| --------- | ----------- | ------------------------------ |
| Core      | the above   | members, teams, Add apps       |
| Contacts  | `contacts`  | its route group, `(contacts)`  |
| Customers | `customers` | its route group, `(customers)` |
| Pipeline  | `sales`     | its route group, `(pipeline)`  |
| Agreements | `agreements` | its route group, `(agreements)` |

**Checked on every change.** [`cmd/harbinger`'s `TestOwnership`](../../cmd/harbinger/owners_test.go) fails when a
service under `services/`, or one the API hosts, is no one's or claimed twice; when an app that's past planned names
no services; when an app's slug would mean another's service to `--services`; and when a folder of a workspace's pages
is neither the core's nor an app's route group. `services/example`, the reference, is no one's: it never runs. A new
service names its app in the change that adds it
([`services/example`](../../services/example/README.md#making-a-service-from-it)).

**Deployed as a unit.** `harbinger serve --services=` takes an app's slug for its services, a bundle's for its apps'
(`crm-bundle`), and `core` for the core's, beside services by name: `--services=pipeline` runs `sales`, and
`--services=api,core` runs the API and the core. A name that's a service's means that service, so an app named as a
service is made of that service alone, which the test holds to. Splitting an app out is
[splitting a service out](#splitting-a-service-out), for each of its services at once: a process (or a Fly process
group) running `--services=<app>`, `<NAME>_URL` set for each of its services in every other process, and, when it
needs one, a database of its own for each, through `<NAME>_DATABASE_URL` and `<NAME>_DATABASE_OWNER_URL`
([a service's own database](#a-services-own-database)).

**Its pages, together.** The app's pages are under `web/app/app/[workspace]/(workspace)/`, each app's in a route group
named for it (`(pipeline)/sales/`), which leaves its addresses as they are. Next.js splits one domain over several
deployments by path, as multi-zones: when an app needs its pages deployed on their own, its route group moves to a
Next.js app of its own in `web/`, with an `assetPrefix` of its own and the shared layout from `web/ui`, and the app's
rewrites send its paths (`/:workspace/sales/:path*`) there, under the same domain. Within an app a link is a soft
navigation; into another app's pages it's a full page load, which is why the seam is an app's edge. Until one needs
it, every app's pages ship in the one app. The core's own pages are outside any route group: the workspace's
overview, its people, Add apps, and its settings.

**Owned as a unit.** [`.github/CODEOWNERS`](../../.github/CODEOWNERS) is written from the map by `make generate`, a
section an app (its services, its route group and its paths) after the core's, which is everything else; a test keeps
it current. Giving an app a team is its entry's `Team`, one line.

## How services talk to each other

**A service calls another only over RPC: HTTP, against that service's own contract. Never as an in-process Go
function, even when both run in the same process.** So any service can move to its own deployment by setting a URL,
and every contract stays honest, since nothing reaches past it.

| Piece      | How it works                                                                                                                                                                             |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The client | Each service has a client package, written against its HTTP contract (its operations, its request and response bodies). A caller uses the client, never the service's Go package.        |
| In-process | The default transport. The client builds an HTTP request and hands it straight to the service's `http.Handler` in the same process: no network, no port, no serialization shortcuts.     |
| Remote     | Used when `<NAME>_URL` names the process running the service (`TENANTS_URL`). The client sends the same request over HTTP/2 on the private network, to that process's internal listener. |
| Failures   | In-process calls aren't retried and have no circuit breaker: the callee can't be unreachable. Remote calls get a deadline per attempt, within the request's, and retries with backoff.   |

Why HTTP even in one process:

- **Moving a service is a setting.** A service moved to a process of its own (`serve --services=<name>`) is reached by
  setting its URL in its callers' environments. No caller changes its code.
- **Contracts stay honest.** An in-process function call can pass anything: a pointer into the callee's state, a type
  only Go understands, a transaction. An HTTP request can pass only what the contract says, and the in-process
  transport runs exactly the handler a remote call would.
- **One way to call.** A caller doesn't know or care where the callee runs; tests exercise the same path production
  does.

## Splitting a service out

The modular monolith is the default, and a service moves out where the load is, for a concrete reason. Everything a
split needs is built and tested on every change: `make test-split` runs the platform's tests again with every service
in a process of its own, each forwarded to and called over HTTP/2 with service tokens. Moving one is a deploy, not a
project ([deployment](deployment.md#a-service-in-a-process-of-its-own)).

![A caller (the app, a script or an agent) reaches the API over HTTPS at api.useharbinger.com. Inside Fly's private network, the API process (serve --services=api) runs the edge on every request (the credential, its scopes, the membership, a recent sign-in, the rate limit), then hands a request for a service it hosts (apps, billing and more) on in process, and forwards one for a service another process runs, with a service token, over HTTP/2: to the tenants process and the identity process, each serving on its internal listener alone, which refuses anything without the token. The tenants service calls identity's process through its client. Each process uses Postgres: the shared database, or a service's own.](diagrams/service-processes.svg)

### Processes

One binary and one image run every process. `harbinger serve` runs what `SERVICES` names, or `--services`, which wins:
`all`, or a list of `api` and services' names (`api,apps,billing,webhooks`, or `tenants` alone), an app's slug
standing for its services ([apps own their parts](#apps-own-their-parts)). Outside local it's
required, and a name that isn't a service, or one named twice, stops the process before it starts; locally, unset is
`all`. `api` is a role of its own: the process with it serves the public API and the MCP server on `PORT`, and it's the
only one that does.

A process reaches each service it doesn't run at that service's `<NAME>_URL`, the internal listener of the process
that runs it, and checks as it starts that it can ([`config.Topology`](../../internal/config/internal.go)): the API
needs a URL for every service it doesn't run, a service for every service it calls that isn't beside it, a service it
runs mustn't have one, and a process without the API needs `INTERNAL_PORT`. Each process has its own probes: the
API's on `PORT`, and every process's at the root of its internal listener, with no token, so the platform checks one
that has no public listener (`harbinger healthcheck --internal`). Migrations stay in `harbinger migrate`, the release
command, which migrates every service's schema, wherever it runs.

### The API is the only door

Every request from outside comes to the API. For a service another process runs, the API still registers its
operations, so the OpenAPI document, and the reference rendered from it, is the same however the services are laid
out. Each runs the edge as any other (the credential, its scopes, the membership, a recent sign-in, the rate limit),
then, instead of the operation, the request is forwarded to the process's internal listener, under `/public`
([`internal/server/forward.go`](../../internal/server/forward.go)): its method, path and query, its body as it streams
in, and its headers, but never the caller's credential, its cookies, or the client-address and forwarding headers only
the API may set. What the edge proved goes in a service token instead. The answer comes back as the service gave it:
its status, its headers (`ETag`, `Link`, `Retry-After`) and its body. A GET or HEAD is sent again when the process
can't be reached; a request with a body never is, since its body is spent. Unreachable, it's 503 with `Retry-After`. A
service's plain routes (`service.Router`), which prove their own callers, are forwarded with `Authorization`.

A service's process serves its public operations on its internal listener alone, behind the token: without the
API's, it's 403 before anything reads the request. Its edge takes the request as the API proved it: the principal and
membership the token asserts, with no credential read and nothing counted twice, and the operation's own scopes
checked again against them. `database.InTenant` takes the tenant from the membership in the token, as it would from
the API's own edge. Idempotency keys are claimed by the operation, in its own transaction and schema, so they hold
wherever it runs.

### Service tokens

What the edge proved travels with every forwarded request and every internal call, as a short-lived JWT in
`Harbinger-Service-Token` ([`internal/servicetoken`](../../internal/servicetoken/servicetoken.go)):

- **Signed with Ed25519 (EdDSA).** Asymmetric, so a process that takes tokens can't make them, and fast both ways.
- **For one service, for 30 seconds.** Exactly one audience, the service's name; the issuer `harbinger`; its own ID
  (`jti`, a UUIDv7); and a `kid` naming its key. A token for another service, expired, signed by a key the process
  doesn't trust, tampered with, unsigned, or living longer than a token may is refused, and a request without one.
- **The principal, whole.** The user (`sub`, none for a credential acting for no one), the credential's kind and ID,
  its scopes, how and when its session signed in, an OAuth access token's app, grant and resource and the workspaces it
  reaches; under a workspace, the membership (the workspace and the role); and the client's address. The request's ID
  goes beside it, as `Request-Id`, so every log line of a request carries one ID, in every process.
- **Verified where it lands.** No call back to identity or tenants: the service builds from it the context its
  handlers read in the API's process (`auth.Principal`, `auth.Membership`, the tenant).

It's the fast path: signing and verifying each cost tens of microseconds, so each is done once. A token is reused for
the same principal and service for half its life, and one verified is remembered until it expires: a couple of
microseconds to sign again, and under 100ns, with no allocation, to verify again
(`go test -bench . ./internal/servicetoken`).

Keys rotate by `kid`. `SERVICE_TOKEN_PUBLIC_KEYS` lists every key a process trusts, so a new key is added there first,
everywhere, then signed with (`SERVICE_TOKEN_SIGNING_KEY`), then the old one dropped. `harbinger service-token-key
<file>` makes a pair, writing the signing key straight into a file only its owner reads. Outside local, a process that
calls another process needs a signing key, and one that takes calls needs the public keys, or it doesn't start; the
development key local uses with nothing set is refused everywhere else. A process running every service, which calls
no one, signs with a key made as it starts. The credentials people and apps hold stay opaque: sessions, personal
access tokens and OAuth access tokens are proved by identity and apps, and a JWT never leaves the private network.
The JOSE library is go-jose: maintained, and it covers JWS, JWT and JWK sets, which OpenID Connect needs too, so one
library serves both.

The app's own calls to the API carry `INTERNAL_TOKEN`: the API believes the person's address the app
forwards only with it, and the origin lock lets it through ([requests](#requests)). It's no part of the calls between
processes, which service tokens prove.

### The transport

[`internal/rpc`](../../internal/rpc/rpc.go) is the only place that knows the wire. A call is a service, an endpoint,
a body, a service token and a request ID; a `Transport` carries it, and a `Codec` encodes its body (JSON). In process,
the call is handed to the service's handler; remote, it's HTTP/2 without TLS (h2c) on the private network, over a few
connections kept open and shared, each attempt bounded by the request's own deadline. Without TLS because the private
network already encrypts everything between machines: TLS on top would add certificates to issue and rotate, and
protect nothing more. Forwarded requests travel the same way. A test swaps in a transport of its own.

We move the calls between processes to gRPC when one of these is measured, and not before:

- **Volume.** One path carries thousands of calls a second, and encoding JSON shows in its profile.
- **Size.** An endpoint's bodies grow past what JSON carries cheaply: hundreds of kilobytes, or long arrays of numbers.
- **Latency.** A call's budget at p99 is tighter than JSON over HTTP/2 meets on the private network.
- **Streaming.** A service consumes a stream (events, once the event spine lands) or answers with one.

Moving means protobuf contracts for the internal endpoints, generated clients behind the client packages (so no caller
changes), the in-process transport kept as it is, and the service token and request ID carried as gRPC metadata.
Nothing public changes: the API stays HTTP and JSON.

### What a split costs

Nothing about a credential or a membership is kept at the edge. Every request asks identity who its credential is,
and tenants whether the person belongs, so signing out, revoking a token or removing someone cuts them off at the next
request, in every process. In one process each answer is a query; with identity or tenants split out, it's a round
trip on the private network as well. That's the price of revocation taking effect at once, and we pay it. A service
token reuses what was proved for only as long as the request it was signed for; the next request is proved again.

If those lookups come to cost too much, the options are to keep each answer at the edge for a few seconds, so a
revoked credential or a removed member keeps working that long; or to keep them until identity or tenants says they've
changed, which waits on the event spine. Neither is built.

### A service's own database

A service can have a database of its own: `<NAME>_DATABASE_URL`, as the app role, through the pooler or straight to
Postgres, and `<NAME>_DATABASE_OWNER_URL`, as the owner, straight to Postgres, for migrations. Both, or neither, which
leaves it on the shared one (`DATABASE_URL`, `DATABASE_OWNER_URL`). Each opens a pool of its own, the same pooler rules
hold on every one ([data](#data)), and `harbinger migrate` migrates each database with what lives in it: the service's
schema, and the platform's that its transactions write to. Every owner URL is checked before any database is touched.

### What still couples them

The platform's own tables. A service writes the security log (`internal/securitylog`) and its idempotency keys inside
its own transaction, as it does its outbox and its jobs, which are already in its own schema; the rate limit counts in
the API's database, at the edge.
So:

- A split service without a database of its own shares the install's database with the API: its schema is still its
  alone, but it shares the connections, the capacity and any outage.
- One with its own database gets its own copy of the platform's schemas there (`securitylog`, `ratelimit`), so a
  workspace's security log is spread over the databases of the services that wrote it, until the log is read whole
  from the event spine ([open work](open-work.md#the-platforms-tables-in-each-service)).

## Tenancy

A tenant is a company using Harbinger. Its data lives in shared tables, every row carrying its `tenant_id`, and
Postgres keeps tenants apart. The code doesn't have to.

- **Two roles.** The owner role (`harbinger_owner` locally) owns the schemas and tables and runs migrations. The app role
  (`harbinger_app`) is what the API connects as. It can read and write rows but never change tables, and it's neither a
  superuser nor `BYPASSRLS`. [`database.Open`](../../internal/database/database.go) refuses a role that is either.
- **Row-level security, enabled and forced, on every tenant-owned table**, with one policy matching `tenant_id` to the
  transaction's `app.tenant_id`, read as `current_setting('app.tenant_id')::uuid`. With no tenant set, that errors,
  whether the setting was never made on the connection or a past transaction left it empty: a query that forgets its
  tenant fails, rather than quietly seeing no rows, and can write none. It fails closed.
- **`database.InTenant` is the only way work gets a tenant.** It runs a transaction that sets `app.tenant_id` with
  `SET LOCAL`, so the setting ends with the transaction and never stays on a pooled connection for the next caller.
- **The tenant comes from the caller's membership**, resolved once at the edge (`internal/server/edge.go`) and carried
  in the request's context (`internal/auth`, `internal/tenancy`). People call a tenant a workspace and may belong to
  several, like an account switcher: a request names its workspace by ID in the path
  (`/workspaces/{workspaceId}/...`), its session says who the caller is, and only a membership joining the two makes
  the workspace the request's tenant; where the workspace requires single sign-on, the caller must also have signed in
  through it lately, or it's 403 ([single sign-on](single-sign-on.md#requiring-it)); where it has a maximum token
  lifetime, a token made to work longer is 403 there too ([workspaces](workspaces.md#maximum-token-lifetime)). An ID that isn't a workspace's
  ([IDs](#ids)) is 422, before anything is asked; one of a workspace the caller isn't in is the same 404 as one that
  doesn't exist. It's never taken
  from a request's body or a header alone. A workspace's slug is a field, its address for people: the app keeps its own
  addresses (`/acme`), finds the workspace's ID in the caller's own list (`GET /workspaces?slug=acme`), and calls the
  API by the ID. So a workspace can later be a subdomain (`acme.useharbinger.com`) without the API changing, and a
  slug can change, its old one redirecting ([workspaces](workspaces.md)), without breaking anything stored.
  For that, no workspace may take a name the platform has, or may yet have, as a host or a page: `api`, `app`, `docs`,
  `mcp`, `www`, `status`, what mail and certificates ask a domain for (`mail`, `mta-sts`, `autoconfig`), the
  environments' names, and the sites' own pages. The tenants service refuses each as a taken slug
  (`reserved` in [`services/tenants`](../../services/tenants/tenants.go)); a new host is added there before it's served.
- **`harbinger migrate` refuses to finish** while any table with a `tenant_id` lacks forced row-level security and a
  policy, so a new table can't skip isolation by accident.
- **Another tenant's resource is 404**, exactly as if it didn't exist. A 403 would confirm it exists.
- **Every test involving tenants uses at least two**, and checks the second sees nothing of the first's.

Later, as the tenants service grows: a tenant is placed in a cell (a database), and the control plane routes it there.
A large or regulated tenant can then have a database of its own, and tenants can move between cells.

## Requests

- **The probes**, answered as the Kubernetes API server answers its own, so any tool that reads one reads ours
  ([`internal/server/health.go`](../../internal/server/health.go)). `/livez` checks only the process, so a dependency's
  outage never restarts it. `/readyz` adds `shutdown`, which fails the moment the instance is told to stop.
  `/healthz`, which Kubernetes deprecated, answers as `/livez` does. Each answers `ok` (200) or its checks (500);
  `?verbose` lists the checks, `?exclude=<check>` skips one, and `/<probe>/<check>` asks one alone. None checks a
  shared dependency: if every instance failed together, callers would get connection errors instead of a clean
  answer.
- **The icons**, at the paths a browser asks any host for: `/favicon.ico`, `/favicon.svg`, `/apple-touch-icon.png`
  and its `-precomposed` twin, on the API's host and the MCP server's
  ([`internal/server/icons.go`](../../internal/server/icons.go)). They're the sites' own files, which `make icons`
  writes into [`internal/brand`](../../internal/brand) too, so a tab on the API looks like a tab on any site. They
  aren't operations, so the edge and the rate limit never see them; they're served before launch too, kept out of the
  access log as the probes are, and cached `public, max-age=86400` with an `ETag`.
- **Headers.** Every response carries HSTS, `nosniff` and `X-Robots-Tag: noindex`, production's included: the API's
  JSON, its OpenAPI document and the MCP server's page are for clients and agents, and people find the API on the docs
  site.
- **Caching.** Every response says how it may be cached: `private, no-cache` (the client's own cache alone, revalidated
  before reuse) unless its operation says otherwise. Every error, and everything identity returns (codes, tokens, a
  person's own details), is `no-store`; the probes are too. Every GET's 200 carries a strong `ETag`, a hash of its
  body ([`internal/httpapi/etag.go`](../../internal/httpapi/etag.go)), and a request naming it in `If-None-Match` gets
  304 with no body, so revalidating costs a few bytes rather than the answer again; the operation still runs.
  A record's `ETag` is its version instead, which `If-Match` on its writes names
  ([offline-ready writes](#offline-ready-writes)).
- **`Request-Id`.** Every response carries one, a UUIDv7 the API issues (never one a caller sends), and every log line written for that request carries it as
  `request_id`, in every process it reaches: a service's process takes the API's with its service token. Someone
  reporting a problem quotes one value, and it finds everything.
- **Access log.** One JSON line per request (the probes excepted): method, route template, status, duration. A 5xx is
  logged at ERROR, everything else at INFO. Never the
  raw path or query string, which are data.
- **Operations.** Services register them with [Huma](https://huma.rocks) on the standard library's router
  ([`internal/httpapi`](../../internal/httpapi/httpapi.go)). Huma validates each request against the operation's Go types
  and writes the OpenAPI document from them, so the two can't drift. The API serves it at `/openapi.json` (and
  `.yaml`), and at `/` a link to every route it can GET, built from `PUBLIC_URL`, never from a request's `Host`.
  Every operation has a summary, a description and an example of every body it takes or answers with (the media
  type's, or one on every field), or the API doesn't start. The house rules are a test over the document
  ([`cmd/harbinger/openapi_test.go`](../../cmd/harbinger/openapi_test.go)): plural kebab-case paths, placeholders the
  resource's name plus `Id` (`{noteId}`), snake_case fields and query parameters, every example valid against its
  schema (by Huma's own validator), every list paginated, and every POST that creates taking an `Idempotency-Key`.
  The reference people read is
  the docs site's (`/api/reference`), rendered from the running API's document, so it's always what's deployed.
- **Schema names.** Each schema in the document is named for the service that owns its Go type, then the type:
  `customers.Customer`, `sales.Deal` ([`httpapi.SchemaName`](../../internal/httpapi/schemas.go)). A type is its
  package's service (`services/<name>/` or below), a generic platform type over a service's type is that service's,
  and a type with no name (an operation's `Body` struct, `customers.CreateCustomerInputBody`) is the service's that
  registers the operation. So two services may each have a `Customer` and neither can take the other's name. The
  platform's own types, under `internal/`, keep their name alone (`Error`, `Actor`): one name across every service,
  which two platform packages may not share, or the API won't start. The assistant's tool schemas use the same names
  (`httpapi.NewRegistry`), and the house-rules test refuses any other form, a prefix that isn't a service, and Huma's
  numbered fallback (`CreateInputBody1`) for two unnamed types given one name.
- **Paths, and who owns each name.** A resource's path is flat and has no app in it: a workspace's are
  `/workspaces/{workspaceId}/<name>/...` (`/customers`, `/deals`, `/route-plans`, `/members`), whichever service or
  first-party app serves them. So each top-level name is given out once, to one service, in
  [`httpapi.Resources`](../../internal/httpapi/resources.go), as each ID prefix is in `internal/typeid`. A name is the
  first segment after its space: the root (`/sessions`), a workspace (`/workspaces/{workspaceId}/`), the signed-in
  person's account (`/users/me/`) or the operators' console (`/operator/`); `/workspaces/{workspaceId}` and
  `/users/me` themselves are the root's `workspaces` and `users`. Each line names the service, and the first-party app
  it is, if it's one (`deals`: `sales`, the Pipeline app). A sub-resource (`/customers/{customerId}/places`) is its
  parent's and needs no line; one the design gives to another service (an object's records,
  `objects/{objectId}/records`, are the `records` service's, not `objects`') has a line of its own, and nothing else
  may add one under another's name. The API doesn't start with a service's operation under a name that isn't its own
  (`httpapi.ClaimResources`, as `server.New` registers each service), and the house rules check every path in the
  document is under a name given out, each once. Names the core's designs plan (`search`, `views`, `reports`, `files`,
  `tasks`, `notifications`, `workflows` and the rest) are given to the service that will serve them, with the design
  that plans each, so no app takes one first. Third-party apps never have paths under the API's: they run on their own
  servers and reach the API through its public operations, like any client ([apps](apps.md)).
- **Authentication.** Two kinds of credential, each sent as `Authorization: Bearer <token>` and each a security
  scheme in the document: a session's token (`session`: `hbs_` and 256 random bits, what the app holds for a
  person signed in), a personal access token (`personal_access_token`: `hbp_` with a checksum, what a script holds), an
  app's OAuth access token (`oauth_access_token`: `hba_` with a checksum, acting as the person who authorized it), and
  a workspace access token (`workspace_access_token`: `hbw_` with a checksum, acting as the workspace itself, with no
  person: [workspaces](workspaces.md#access-tokens)), each with a prefix secret scanners can match. A session holds
  every scope; a token only those its maker chose, or its person granted, from the catalog in [`internal/scope`](../../internal/scope/scope.go), which `GET /scopes` lists
  with each scope's level (`user` or `workspace`). An OAuth access token also reaches only the workspaces its grant
  does, among the person's (`auth.Principal.InWorkspace`), and only the resource it was issued for
  ([Apps, authorization and MCP](apps.md)). An operation declares what it takes in its `Security`
  ([`internal/auth`](../../internal/auth/security.go)): `auth.User(scopes...)`, a session or a person's token holding
  those scopes; `auth.Workspace(scopes...)`, the same or the workspace's own token, for what needs no person; or
  `auth.SessionOnly()`, for managing the account itself (its sessions,
  tokens, password and addresses), which no token may do. Declaring it is what enforces it: before the operation runs,
  the edge answers 401 to a request proving no one, and 403 to a credential of a kind it doesn't take or a token
  without its scopes, with `WWW-Authenticate` saying why (`error="insufficient_scope"`, and the scopes). A scope not in
  the catalog stops the API from starting. When identity can't answer whether a credential is good (its database or
  its process is down), the answer is 503 with `Retry-After`, never 401, which would tell the client to throw the
  credential away; so is it when tenants can't answer whether the caller belongs to the workspace. Every 401, whatever
  wrote it, carries `WWW-Authenticate: Bearer realm="harbinger"` and `resource_metadata`, the URL of its resource's OAuth
  metadata (RFC 9728; on the MCP server's host, its own), adding `error="invalid_token"` when the request sent
  a token that isn't live. One under a workspace that doesn't declare it stops the API from starting, and a test calls
  every operation signed out to check that those answering 401 are exactly those that declare it.
- **Confirming it's you.** What would let someone who isn't an account's owner keep or take it (making a personal
  access token, changing or removing a password, adding, removing or making primary an address) asks for a sign-in in
  the last 10 minutes ([`httpapi.RecentSignIn`](../../internal/httpapi/recent.go)). An older session is 401 with RFC
  9470's step-up challenge (`error="insufficient_user_authentication"`, `max_age=600`) and stays signed in; its holder
  signs in again and retries. A long-lived session is how most people stay signed in: this keeps one left open, or
  stolen, from doing what can't be undone.
- **The client's address.** The edge finds each request's client address once
  ([`internal/server/clientip.go`](../../internal/server/clientip.go)), for counting requests by client, never for
  proving who anyone is, and never logged. It's the connection's own address, or, as the deployment says
  (`CLIENT_IP_HEADER`), the header the proxy in front names the client in, believed only when the connection comes
  from a trusted proxy (`TRUSTED_PROXIES`); with `X-Forwarded-For`, the right-most address that isn't a trusted
  proxy's. From anyone else the header is ignored. The app calls the API for people, so the API sees the app's address:
  the app forwards the person's address in `Harbinger-Client-IP` with the internal token (`INTERNAL_TOKEN`), and the
  API believes that header only with the token. A service's process takes the address from the service token. Without an address, a request counts as "unknown", one client for all
  of them. Every setting, with the setups it serves:
  [Proxies](../../web/docs/content/docs/get-started/self-hosting/proxies.mdx).
- **The origin lock.** A deployment may take requests only through the proxy in front of it: the proxy adds a shared
  secret (`ORIGIN_SECRET`) to each request in a header the deployment names (`ORIGIN_SECRET_HEADER`). The API checks it
  in constant time and removes it before anything else reads the request
  ([`internal/server/origin.go`](../../internal/server/origin.go)), and the web apps check it in their proxies. A
  request without it came around the proxy, its cache and protections: with `ORIGIN_LOCK=enforce` it's 403, with
  `report` it's served and its access log line says `origin_lock`, which is how the lock is rolled out. The probes,
  which a platform's health checks ask directly, and calls carrying the internal token are let through. Ours is
  Cloudflare ([deployment](deployment.md#the-edge)).
- **Rate limits.** Every operation counts against one general limit
  ([`internal/ratelimit`](../../internal/ratelimit/ratelimit.go)), 5,000 requests an hour per signed-in user, per
  workspace for its own access tokens together, else per client network, at the edge before the operation runs: the generic cell rate algorithm, so an allowance spent comes
  back a request at a time. Every answer says where the caller stands (`RateLimit-Policy` and `RateLimit`, from the
  IETF draft, and the `X-RateLimit-*` trio); past it, 429 with `Retry-After`. The counts are the platform's, in its
  own schema (`ratelimit`), migrated beside the services': they count requests to every service alike and hold
  nothing any service owns. The limiter must never be why the API is down: when Postgres errors or takes over a
  second, it counts that request in the process's memory instead, and a caller it has refused is remembered there
  until they may go again, so a client hammering past its limit costs no query.
- **Limits.** Each counts what it limits whatever else the caller changes, in Postgres, so every Machine counts the same
  requests and a deploy forgets nothing: counted in memory, each Machine would count apart, multiplying every limit by
  however many run, and a restart would hand every client a fresh allowance. By address or account (identity): a sign-in
  code works for 10 minutes and 5 tries, and an address gets at most 5 in 15 minutes (past that, nothing more is sent,
  and the answer is the same); an address may have 10 passwords tried in 15 minutes, right or wrong, whether or not it
  has an account, so past that the answer (429, with `Retry-After`) never says one exists, and a code still signs in. By
  client network (an IPv4 address, an IPv6 /64), on top, so one client can't spread its tries across many accounts: 30
  tries at `POST /sessions`, right or wrong, and 10 codes by `POST /sign-in-codes` and `POST /sign-ups` together, each
  in 15 minutes, counted by the generic cell rate algorithm, so they come back one at a time rather than all at once.
  Past a client limit the answer is 429, in the one error shape, with `Retry-After`. The counts are kept by a hash of
  the network or the email address, never either itself, and only while they matter.
- **Responses.** Bare JSON in snake_case, and one error shape for every status, Huma's own errors included:
  `{"message": …, "errors": {field: [...]}}`, fields by dot path (`items.0.quantity`), never echoing what was sent. A
  body that doesn't parse, or names a field twice, is 400; values that are wrong, or a field or query parameter the
  API doesn't know, 422, naming each. A field's name matches only as written: `Name` isn't `name`. JSON is
  `encoding/json/v2` throughout, Huma's bodies included (`httpapi.JSONFormat`): an empty list is `[]` and an empty map
  `{}`, never `null`, and a map's keys are written sorted, so the same answer is the same bytes. An `Accept` naming nothing the API can produce is 406; none, or `*/*`, gets JSON. A path the
  API doesn't have is 404; a method a path doesn't take, 405 with `Allow`. A 500 says only that something went wrong:
  its cause goes to the log, with the request's ID.
- **Versions.** A caller pins one with `Api-Version`, a date ([`internal/httpapi/version.go`](../../internal/httpapi/version.go));
  without one, the oldest supported version answers, so a caller built before a newer one never breaks the day it
  ships. Every response says which answered, with `Vary: Api-Version`; a version the API doesn't have is 400, listing
  those it does. A breaking change ships only in a new version; an addition, in every one. Never in the path.
- **Retries.** Every write (`POST`, `PUT`, `PATCH`, `DELETE`) takes an `Idempotency-Key` ([`internal/idempotency`](../../internal/idempotency/idempotency.go)),
  claimed in the same transaction as the write it guards, so the key is kept exactly when the write is. A retry with
  the same key and body gets the first answer again, byte for byte, with `Idempotent-Replayed: true`, and nothing
  happens twice; the same key with another body is 400, and one still being answered is 409. A request refused before
  it runs keeps nothing. Keys are scoped to the caller (their workspace and user, or the workspace's own token, or their client network), kept for
  24 hours; the key and the request are kept only as hashes, the answer as it was, so an answer carrying a secret
  either takes no key (a session's token) or is kept without it (`idempotency.WithoutField`: a personal access token, an
  upload's presigned URL), and a replay answers without it. Each service keeps its keys in a table of its own, `<schema>.idempotency_keys`,
  made by its own migration: the claim must be in the write's transaction, and a service's writes are in its own
  schema, wherever it runs. Where the writes are a tenant's, so are the keys' rows, under row-level security
  (`services/example`); where they belong to no tenant yet (a sign-up, a new workspace), they have no `tenant_id`.
- **Lists.** Paginated by cursor ([`internal/httpapi/pagination.go`](../../internal/httpapi/pagination.go)): `limit` (25
  by default, 100 at most, past which is 422, never a silent clamp) and an opaque `cursor`, the body the bare array,
  and the next page's URL in `Link` (`rel="next"`), absent on the last. A cursor holds the last item's sort key, so
  each page is a keyset query an index answers as fast as the first, and rows added elsewhere never shift a page; one
  from another list, or with other filters, is 422. No total count.
- **Shutdown.** On SIGTERM, readiness fails, the listener closes, and requests in flight get 10 seconds to finish.

### Offline-ready writes

Every service's records are written as if the caller might have been offline for days, because the phone app's will
have been. So every operation that stores a record follows these, from its first version: none can be added later
without going through every operation again.

1. **The client may make the ID.** A create takes an optional `id`, a TypeID of the record's own type whose UUID is
   version 7; a wrong prefix or another version is 422. A create naming an ID that exists answers the record as it is
   (200, no change) when the body is the same, and 409 when it isn't. A record made offline keeps that ID for good, so
   records that refer to it need nothing rewritten. An ID is unique in its workspace, never across them (the table's
   primary key leads with `tenant_id`), so another workspace holding the same one is never a conflict, and never
   told; a record with a secret never shows it again on the retry. An import creates through the same writes, keeping
   each row's ID ([import and export](import-and-export.md)).
2. **Every write takes an `Idempotency-Key`** ([retries](#requests)), not only creates.
3. **Every record has a `version`**, an integer from 1 bumped by each change in its transaction, in every response
   and as its `ETag`. A write may send `If-Match` with it, and is 412 if the record has changed since. A `PATCH` is a
   merge patch of only the fields it sends, so changes to different fields never undo each other; a set field also
   takes `{"add": [...], "remove": [...]}`, and a field declared additive `{"increment": n}`. A replayed write (in a
   batch, 6 below) names the version it was made against and, for each field it changes, the
   value it saw; a field nobody else changed since is applied, and one changed on both sides is settled by its type:
   - **A single value** (text, a number, a date, a select, money, a reference, an address): the server's stands; the
     result lists the fields that didn't take, and the losing value goes into the record's history.
   - **A set** (multi-select, tags, files, associations), sent as added and removed: both apply.
   - **An additive number** (a quantity used), sent as an increment: both apply.
   - **A status**: the transition is checked from the current stage; one that's no longer allowed (completing what the
     office cancelled) is 409, and waits for a person.
4. **Every object has a changes feed**: `GET /workspaces/{workspaceId}/<objects>/changes?cursor=`, in the workspace,
   under the caller's permissions, as a list ([lists](#requests)): each record changed since the cursor, at its
   current version, or a tombstone (`{"id", "version", "deleted_at"}`) for one deleted. An empty page means caught up,
   and its `Link` is where to ask next. It's stable under concurrent writes: each row keeps the transaction that last
   wrote it (`pg_current_xact_id()`), the feed is ordered by it and the row's ID, and it returns only transactions
   older than every one still running (`pg_snapshot_xmin`), so nothing committed later can appear behind a cursor.
   **Deletes are soft**: a tombstone is kept 30 days, the sync window; a cursor older than that is 410, and the client
   takes the list again from the start.
5. **The server's clock is the record's.** `created_at`, `updated_at` and `deleted_at` are always the server's. What a
   client did offline also carries when it did it: `Harbinger-Recorded-At` on any write (an instant), kept beside the
   change in its history; a fact the record holds (a visit's `completed_at`) is a field the client sets. Nothing that
   grants value, ends a window or meets a deadline is decided by a client's clock.
6. **Queued writes replay as a batch**: `POST /workspaces/{workspaceId}/batches`, up to 100 requests (`id`, `method`,
   `path`, `base_version`, `base`, `recorded_at`, `body`), each run in order through the edge as if sent alone, as the
   same caller, with its `id` as its idempotency key. Each gets its own status and body; a request naming others in `depends_on` is
   skipped (424) when one of them failed, and the rest carry on.
7. **Append-only or mergeable, declared per object.** What records that something happened (a note or comment, an
   application or submission, a reading, a signature, a time punch, a payment, a ledger entry, a regulated record) is
   append-only: created, never changed; a correction is a new record pointing at the one it corrects; never a
   conflict, and always accepted when it arrives, whatever changed meanwhile. Everything else is mergeable, by the rules
   in 3. An append-only object has no `PATCH` or `PUT`.

Each one an operation's document can show (an `id` on creates, `Idempotency-Key` on writes, `version` and `If-Match`
on records, a changes feed per object) becomes a house rule in the test over the OpenAPI document
([operations](#requests)) with the first operation that needs it.

Built so far: contacts, customers and sales keep 1 to 4. Teams and webhooks keep 1 to 3: a client's `id`, and a
`version` as their `ETag`, which `If-Match` checks; their deletes are still final, with no changes feed. Batches
come with the phone app.

### Integration platforms

We don't build an integration platform: we publish Harbinger into the common ones, so a business connects it to
whatever else it runs there. They all expect the same few things of an API, and every service's operations keep to
them as they arrive:

- **REST hooks.** A subscription is a resource: subscribing is a POST naming the event and a target URL, answering 201
  with the subscription's ID; a DELETE of it unsubscribes. A target answering 410 Gone stops its deliveries, and the
  subscription with them. A subscription states when it expires, and is renewed by subscribing again. Deliveries are
  [the webhooks service's](apps.md#installable-apps), signed as every other.
- **Sample data per event.** Each event type has a list operation answering recent examples of its payload, real ones
  where the workspace has them, so a platform can show the fields while someone maps them.
- **Lists a poller can follow.** Every list can be read newest first, with stable IDs, so a platform polling for new
  records finds them by the IDs it hasn't seen.
- **An OAuth 2 app with refresh tokens**, on [the authorization server](apps.md#the-authorization-server), so a
  connection lasts without a person signing in again.
- **Fields from the objects' schemas.** A platform asks an object's schema for its fields, so a workspace's custom
  fields appear in its forms the moment they're made.
- **Idempotency keys and cursor pagination**, as above, already built.
- **Batch operations** for creating or changing many records in one request, each item answered on its own.

## The web apps

All three (www, the app and the docs) are Next.js on the App Router, in one pnpm workspace (`web/*`), with
`web/config` and `web/ui` shared between them:

- **At boot**, each checks its environment and exits on anything missing or unknown: `APP_ENV` (no default),
  `POSTHOG_KEY` ([observability](observability.md)), the install's addresses and, for the app, its policies and
  `API_ORIGIN` ([settings](../../web/docs/content/docs/get-started/self-hosting/settings.mdx)). A server that can't do its job stops,
  where it's noticed, rather than serving errors.
- **On every response**, each sends the security baseline (HSTS, `nosniff`, a strict referrer policy, a locked-down
  permissions policy, same-origin opener and resource policies). Everywhere but production it adds
  `X-Robots-Tag: noindex`, set from `APP_ENV` at runtime, never from a file someone has to remember to change.
  robots.txt never disallows crawling, since that would stop crawlers from reading the `noindex`.
- **A Content-Security-Policy** on every response, enforced: [below](#the-content-security-policy).

### The Content-Security-Policy

**Both apps enforce one strict policy on every response, in every environment, with no `Report-Only` phase**
(`contentSecurityPolicy` in [`web/config`](../../web/config/index.ts)). An injected script doesn't run, nor does an
inline event handler; the pages can't be framed; a form can't post anywhere else.

| Directive                                                        | What it allows                                                                                                     |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| `script-src 'nonce-…' 'strict-dynamic'`                          | Only a script carrying this response's nonce, and what it loads (Next's chunks). No inline allowance at all.       |
| `style-src 'self' 'nonce-…'`                                     | Stylesheets from the site, and style elements carrying the nonce.                                                  |
| `style-src-attr 'unsafe-inline'`                                 | Style attributes: code blocks color each token with one, and React writes `style` props as attributes.             |
| `default-src`, `font-src`, `img-src`, `connect-src`              | The site itself; for the app, also where people's pictures are shown from and where the browser uploads a file to. |
| `object-src 'none'`, `base-uri 'none'`, `frame-ancestors 'none'` | No plugins, no changing the base URL, no framing.                                                                  |
| `form-action 'self'`                                             | Forms post only to the site.                                                                                       |
| `upgrade-insecure-requests`                                      | Everything over HTTPS, outside local and test.                                                                     |

Each app's proxy makes the nonce and hands it to the page on the request: Next puts it on its own scripts, and the
root layout passes it to the theme's and to `CSPProvider` ([`web/ui`](../../web/ui/src/components/csp-provider.tsx)),
which hands it to the components that write their own: Base UI's, through its CSP provider (a Slider's and a Tabs
indicator's script before hydration), and input-otp's style element, through our `InputOTP`, which the apps' lint
makes them import instead of shadcn's. Base UI's one style element, which hides a Scroll Area's and a Select's
scrollbars, is turned off, its rule in `globals.css` instead: React hoists such an element into the head, and on the
server it does so without the nonce. Our `ChartContainer` sets a chart's series colors on its style attribute, light
and dark through `light-dark()`, where shadcn's writes a style element without the nonce; the lint makes the apps
import it too. A nonce must be fresh on every response, so every page renders per request, the
app's included, whose root layout says no part is static (`instant = false`): a page built ahead of any request couldn't
carry one.

Why it's built this way:

- **Enforced, with no `Report-Only` phase.** The policy is short, since the apps load almost nothing
  from another site, and there's no reporting endpoint, nor traffic but our own to report on. A violation shows only
  in the browser's console: a script or style added without the nonce breaks the page rather than raising a report, so
  a change to a page is checked in a browser.
- **Style attributes are the one inline allowance.** An attribute styles only its own element: it can't run script or
  load anything outside what `default-src`, `img-src` and `font-src` already allow. Style elements still need the
  nonce.
- **The local dev server is looser.** `next dev` alone, and only with `APP_ENV=local`, may `eval` (React rebuilds
  server errors' stacks in the browser with it) and insert style elements without the nonce (its error overlay does).
- **Every other origin is reviewed like code.** Anything that loads from another site (analytics, a payment widget,
  user content on a storage host) adds its origin to the policy in a change of its own.

Error tracking and analytics ([observability](observability.md)) changed nothing here: the browser sends to PostHog
through our own origin (`/ingest`), and PostHog's scripts load from it under the nonce. A violation still shows only in
the console; a `report-to` endpoint is for when one is worth collecting.

## Data

Postgres 18: locally in Docker (`compose.yml`), and on staging Fly's Managed Postgres, once a deployed service has
tables. Each service's migrations are goose SQL files. Its queries are SQL, compiled into Go by sqlc (`make generate`),
and CI fails if the generated code is out of date. Keys are UUIDv7, generated by Postgres (`uuidv7()`), and are the
standard library's `uuid.UUID` in Go; outside a service they're [TypeIDs](#ids). The platform keeps state of its own
only where it belongs to no service: the rate limit's counts, in the `ratelimit` schema, and the security log
(`internal/securitylog`), in `securitylog`, which `harbinger migrate` applies before the services'. What a service's
operations write, their idempotency keys included, stays in that service's schema, and so does a platform
component's table that each service keeps for itself (its job queue, [background jobs](#background-jobs)): the
component's own migrations, applied in the service's schema before the service's, recorded apart from them.

Migrations are forward-only and run before the code that needs them, as Fly's release command. Each must work with the
old code still running: a change that isn't backward-compatible is split into expand and contract, a deploy apart.
A migration is named for the UTC time it was written, `YYYYMMDDHHMMSS_name.sql` (`make migration IN=services/<name>
NAME=<what_it_does>`), so two branches written side by side never take the same version; the first migrations, numbered
`00001` and up, keep their numbers, and every timestamp comes after them. A test refuses a new numbered migration and
two of one version in a folder. Branches land in any order, so one written earlier may land after a later one is
applied: `harbinger migrate` applies it all the same (goose's out-of-order mode), then checks every tenant-owned table's
row-level security as always. Expand and contract keeps that safe: no migration may depend on one that hasn't landed.
Migration sessions have a 5-second `lock_timeout`, so a migration stuck behind a long transaction fails fast instead of
queueing every query behind it. The API's own connections bound each query to 5 seconds (`statement_timeout`) and a transaction left idle to 15 (`idle_in_transaction_session_timeout`), so nothing stuck holds a connection or its locks.
Both are the app role's defaults, which reach every connection a pooler opens for it.

The API reaches Postgres through a connection pooler in transaction mode (PgBouncer: hosted, and locally in
`compose.yml`), so consecutive transactions may run on different server connections, shared with other clients.
Nothing it runs may need a session: what a request sets is the transaction's (`SET LOCAL`, `set_config(..., true)`),
locks are transactions' (`pg_advisory_xact_lock`), and no statement is prepared by name. Never `SET` without `LOCAL`,
`LISTEN`, a temporary table, a cursor `WITH HOLD` or `pg_advisory_lock` on the app's pool: through the pooler, each
either vanishes or reaches another client. Migrations, which do need a session, connect straight to Postgres, and so
does `LISTEN`, on a connection of its own as the app role (`DATABASE_DIRECT_URL`,
[events](events.md#behind-a-transaction-mode-pooler)). A
service's own database is the same: its app role's URL may be the pooler's, its owner's never. The tests
run through the same pooler, and one checks that nothing a transaction sets reaches the next client
([deployment](deployment.md#behind-the-pooler)).

Files live in an S3-compatible bucket ([`internal/storage`](../../internal/storage/storage.go)): RustFS locally (in
`compose.yml`), Tigris on Fly. A client uploads straight to it by a presigned `PUT`, which signs the type and size the
API agreed to, so a file never passes through the API. The API checks what arrived before using it, and only then makes
it publicly readable. The database keeps an object's key, never a URL: a file's URL is `STORAGE_PUBLIC_URL` and its key,
built for each answer, so files can move to a domain of their own by a change of setting
([deployment](deployment.md)). Without a bucket the API still starts, and only what needs one answers 503.

### IDs

Outside a service an ID is a TypeID (the TypeID specification, v0.3.0): a prefix naming what it identifies, an
underscore, and the UUID in 26 characters of lowercase Crockford base32, such as `user_01kc54x3swfmn9p7jcbnq7z2mv`. A
stray ID in a log line or a support ticket says what it is, and one sent where another type belongs is refused rather
than quietly matching nothing. Storage never sees a prefix: columns stay native `uuid`, and sqlc's code `uuid.UUID`.

[`internal/typeid`](../../internal/typeid/typeid.go) does the work at each boundary. `typeid.ID[K]` is a UUID with
its type's prefix: `typeid.UserID(u)` and `uuid.UUID(id)` convert for free. A field, path or query parameter of one of
its types marshals with the prefix, documents itself in the OpenAPI document with its pattern and an example, and
refuses anything else, a bare UUID included, with 422 naming the field (the edge does the same for
`{workspaceId}`). Responses, request bodies, events, webhook payloads and internal calls' bodies all carry them; a
token, a session's cookie and anything else already opaque stays as it is. Another tenant's resource is still 404: a
well-formed ID of the right type that names nothing the caller can see is no different from one that doesn't exist.

A prefix is short, lowercase and singular, one per type of resource, and given out in one place,
[`prefixes.go`](../../internal/typeid/prefixes.go), whose test checks none is given twice:

| Prefix         | Identifies                                                                          |
| -------------- | ----------------------------------------------------------------------------------- |
| `user`         | A person's account. A workspace's member is named by their user ID too.             |
| `session`      | A signed-in session's record, never its token.                                      |
| `email`        | One of a person's email addresses, proven or not.                                   |
| `pat`          | A personal access token's record, never the token.                                  |
| `avatar`       | A picture a person uploaded.                                                        |
| `workspace`    | A workspace: a tenant.                                                              |
| `invite`       | An invitation to a workspace, never its link's token.                               |
| `team`         | One of a workspace's teams.                                                         |
| `domain`       | One of a workspace's domains.                                                       |
| `sso`          | A workspace's single sign-on connection to its identity provider.                   |
| `scimtoken`    | A directory sync token's record, never the token.                                   |
| `scimuser`     | A person a workspace's identity provider provisioned by directory sync.             |
| `scimreq`      | A request a workspace's SCIM endpoint answered, as its recent activity.             |
| `wat`          | A workspace access token's record, never the token.                                 |
| `app`          | An app, registered by a person or a workspace.                                      |
| `appver`       | One of an app's versions, its draft included.                                       |
| `client`       | An app's OAuth client. A registered app's `client_id` is its client's ID.           |
| `secret`       | An OAuth client's secret's record, never the secret.                                |
| `grant`        | A person's authorization of an app: what its tokens act under.                      |
| `authreq`      | An authorization request waiting for the person's consent, never its code.          |
| `family`       | The tokens issued from one authorization code, refreshed one from the next.         |
| `oat`          | An app's OAuth access token's record, never the token.                              |
| `install`      | An app installed on a workspace.                                                    |
| `installreq`   | A member's request to install an app, or to upgrade one.                            |
| `webhook`      | One of a workspace's webhooks: an endpoint it sends events to.                      |
| `event`        | An event a webhook is sent: its `webhook-id`, the same on every attempt.            |
| `delivery`     | One event's delivery to one webhook.                                                |
| `attempt`      | One attempt at a delivery.                                                          |
| `secevent`     | An entry in a person's or a workspace's security log.                               |
| `passkey`      | One of a person's passkeys or security keys, never its public key.                  |
| `ceremony`     | A passkey's registration or sign-in, waiting for the key's answer.                  |
| `opsession`    | An operator's session in the console, never its token.                              |
| `confirm`      | A challenge an operator's key answers to confirm one action.                        |
| `note`         | A note, the reference service's.                                                    |
| `contact`      | A contact: a person or an organization a business talks to.                         |
| `customer`     | A customer: the account a business bills, held by a person or an organization.      |
| `place`        | One of a customer's places, where work happens for it.                              |
| `custrole`     | A contact's role on a customer: billing, primary and the like.                      |
| `pipeline`     | A sales pipeline: the stages its deals move through.                                |
| `deal`         | A deal in a sales pipeline.                                                         |
| `conv`         | A person's conversation with the assistant, in a workspace.                         |
| `msg`          | One message in a conversation with the assistant.                                   |
| `prop`         | A change the assistant proposed, for the person to confirm or decline.              |
| `export`       | A workspace's export: everything it holds, built as an archive to download.         |
| `import`       | A workspace's import: an export's archive, checked, applied, and undone if need be. |
| `hold`         | A workspace's legal hold: what it keeps past its retention.                         |
| `agreement`    | A service agreement: recurring work for a customer at a place, at a price.          |
| `visit`        | A visit a service agreement made: one occurrence of its recurrence.                 |
| `visitevent`   | Something recorded at a visit, appended and never edited.                           |
| `item`         | One of a workspace's catalog items: a service or a product, with its price.         |
| `apprecord`    | An application record: a regulated product applied at a place, unchanged.           |
| `jurisdiction` | Where application records are kept by its rules: fields and retention.              |
| Prefix       | Identifies                                                                           |
| ------------ | ------------------------------------------------------------------------------------ |
| `user`       | A person's account. A workspace's member is named by their user ID too.              |
| `session`    | A signed-in session's record, never its token.                                       |
| `email`      | One of a person's email addresses, proven or not.                                    |
| `pat`        | A personal access token's record, never the token.                                   |
| `avatar`     | A picture a person uploaded.                                                         |
| `workspace`  | A workspace: a tenant.                                                               |
| `invite`     | An invitation to a workspace, never its link's token.                                |
| `team`       | One of a workspace's teams.                                                          |
| `domain`     | One of a workspace's domains.                                                        |
| `sso`        | A workspace's single sign-on connection to its identity provider.                    |
| `scimtoken`  | A directory sync token's record, never the token.                                    |
| `scimuser`   | A person a workspace's identity provider provisioned by directory sync.              |
| `scimreq`    | A request a workspace's SCIM endpoint answered, as its recent activity.              |
| `wat`        | A workspace access token's record, never the token.                                  |
| `app`        | An app, registered by a person or a workspace.                                       |
| `appver`     | One of an app's versions, its draft included.                                        |
| `client`     | An app's OAuth client. A registered app's `client_id` is its client's ID.            |
| `secret`     | An OAuth client's secret's record, never the secret.                                 |
| `grant`      | A person's authorization of an app: what its tokens act under.                       |
| `authreq`    | An authorization request waiting for the person's consent, never its code.           |
| `family`     | The tokens issued from one authorization code, refreshed one from the next.          |
| `oat`        | An app's OAuth access token's record, never the token.                               |
| `install`    | An app installed on a workspace.                                                     |
| `installreq` | A member's request to install an app, or to upgrade one.                             |
| `webhook`    | One of a workspace's webhooks: an endpoint it sends events to.                       |
| `event`      | An event a webhook is sent: its `webhook-id`, the same on every attempt.             |
| `delivery`   | One event's delivery to one webhook.                                                 |
| `attempt`    | One attempt at a delivery.                                                           |
| `secevent`   | An entry in a person's or a workspace's security log.                                |
| `passkey`    | One of a person's passkeys or security keys, never its public key.                   |
| `ceremony`   | A passkey's registration or sign-in, waiting for the key's answer.                   |
| `opsession`  | An operator's session in the console, never its token.                               |
| `item`       | One of a workspace's catalog items: a service or a product, with its price.          |
| `resource`   | Something a workspace books: a member, such as a technician, or equipment or a room. |
| `booking`    | Time booked on a resource, from a local start to a local end in a zone.              |
| `confirm`    | A challenge an operator's key answers to confirm one action.                         |
| `note`       | A note, the reference service's.                                                     |
| `contact`    | A contact: a person or an organization a business talks to.                          |
| `customer`   | A customer: the account a business bills, held by a person or an organization.       |
| `place`      | One of a customer's places, where work happens for it.                               |
| `custrole`   | A contact's role on a customer: billing, primary and the like.                       |
| `pipeline`   | A sales pipeline: the stages its deals move through.                                 |
| `deal`       | A deal in a sales pipeline.                                                          |
| `conv`       | A person's conversation with the assistant, in a workspace.                          |
| `msg`        | One message in a conversation with the assistant.                                    |
| `prop`       | A change the assistant proposed, for the person to confirm or decline.               |
| `export`     | A workspace's export: everything it holds, built as an archive to download.          |
| `import`     | A workspace's import: an export's archive, checked, applied, and undone if need be.  |
| `hold`       | A workspace's legal hold: what it keeps past its retention.                          |
| `agreement`  | A service agreement: recurring work for a customer at a place, at a price.           |
| `visit`      | A visit a service agreement made: one occurrence of its recurrence.                  |
| `visitevent` | Something recorded at a visit, appended and never edited.                            |
| Prefix       | Identifies                                                                          |
| ------------ | ----------------------------------------------------------------------------------- |
| `user`       | A person's account. A workspace's member is named by their user ID too.             |
| `session`    | A signed-in session's record, never its token.                                      |
| `email`      | One of a person's email addresses, proven or not.                                   |
| `pat`        | A personal access token's record, never the token.                                  |
| `avatar`     | A picture a person uploaded.                                                        |
| `workspace`  | A workspace: a tenant.                                                              |
| `invite`     | An invitation to a workspace, never its link's token.                               |
| `team`       | One of a workspace's teams.                                                         |
| `domain`     | One of a workspace's domains.                                                       |
| `sso`        | A workspace's single sign-on connection to its identity provider.                   |
| `scimtoken`  | A directory sync token's record, never the token.                                   |
| `scimuser`   | A person a workspace's identity provider provisioned by directory sync.             |
| `scimreq`    | A request a workspace's SCIM endpoint answered, as its recent activity.             |
| `wat`        | A workspace access token's record, never the token.                                 |
| `app`        | An app, registered by a person or a workspace.                                      |
| `appver`     | One of an app's versions, its draft included.                                       |
| `client`     | An app's OAuth client. A registered app's `client_id` is its client's ID.           |
| `secret`     | An OAuth client's secret's record, never the secret.                                |
| `grant`      | A person's authorization of an app: what its tokens act under.                      |
| `authreq`    | An authorization request waiting for the person's consent, never its code.          |
| `family`     | The tokens issued from one authorization code, refreshed one from the next.         |
| `oat`        | An app's OAuth access token's record, never the token.                              |
| `install`    | An app installed on a workspace.                                                    |
| `installreq` | A member's request to install an app, or to upgrade one.                            |
| `webhook`    | One of a workspace's webhooks: an endpoint it sends events to.                      |
| `event`      | An event a webhook is sent: its `webhook-id`, the same on every attempt.            |
| `delivery`   | One event's delivery to one webhook.                                                |
| `attempt`    | One attempt at a delivery.                                                          |
| `secevent`   | An entry in a person's or a workspace's security log.                               |
| `passkey`    | One of a person's passkeys or security keys, never its public key.                  |
| `ceremony`   | A passkey's registration or sign-in, waiting for the key's answer.                  |
| `opsession`  | An operator's session in the console, never its token.                              |
| `item`       | One of a workspace's catalog items: a service or a product, with its price.         |
| `confirm`    | A challenge an operator's key answers to confirm one action.                        |
| `compgrant`  | Capacity an install's operators granted a workspace without payment.                |
| `connection` | A connection to an account at another system: a member's own, or the workspace's.   |
| `connreq`    | A connect flow waiting for the other system to send the person back.                |
| `connact`    | Something a connection did: a test, a sync, an import.                              |
| `busy`       | A time a member is busy by their connected calendar.                                |
| `calentry`   | An entry an app put on a member's calendar.                                         |
| `note`       | A note, the reference service's.                                                    |
| `contact`    | A contact: a person or an organization a business talks to.                         |
| `customer`   | A customer: the account a business bills, held by a person or an organization.      |
| `place`      | One of a customer's places, where work happens for it.                              |
| `custrole`   | A contact's role on a customer: billing, primary and the like.                      |
| `pipeline`   | A sales pipeline: the stages its deals move through.                                |
| `deal`       | A deal in a sales pipeline.                                                         |
| `conv`       | A person's conversation with the assistant, in a workspace.                         |
| `msg`        | One message in a conversation with the assistant.                                   |
| `prop`       | A change the assistant proposed, for the person to confirm or decline.              |
| `export`     | A workspace's export: everything it holds, built as an archive to download.         |
| `import`     | A workspace's import: an export's archive, checked, applied, and undone if need be. |
| `hold`       | A workspace's legal hold: what it keeps past its retention.                         |
| `rec`        | A record of a workspace's custom object, or a configured app's.                     |
| `cfgrev`     | A revision of a workspace's configuration: one change set.                          |
| `agreement`  | A service agreement: recurring work for a customer at a place, at a price.          |
| `visit`      | A visit a service agreement made: one occurrence of its recurrence.                 |
| `visitevent` | Something recorded at a visit, appended and never edited.                           |
| `territory`  | A territory: where a team works, by postal codes or a drawn area.                   |
| `routeplan`  | A day's route plan: the visits it ordered into each technician's route.             |

A new type of resource adds its kind and alias in `prefixes.go` and its line in `typeid.Types`, and its line here.
The web apps check an ID they take from a URL before asking for it
([`web/config/typeid.ts`](../../web/config/typeid.ts)), answering a malformed one with their own 404.

## Every connection can be tested

A connection to something outside Harbinger (a workspace's identity provider, its directory, its verified domains,
its webhooks, and every connector and integration to come) fails out of sight: a certificate expires, a record is
taken down, a URL moves. So each one an owner sets up can be tested from its settings, and shows whether it's
working, in three parts:

- **A Test action, answered step by step.** It runs what the connection does, for real (a sign-in, a request, a
  lookup, a delivery), and answers each step in order: passed; failed, with a plain reason and what to fix, naming
  the exact value to enter or register where one is wrong; or not checked, an earlier step having failed. A step is
  passed only when it was checked: nothing is claimed for one the test never reached. The answer is in our words,
  never what the other side sent, so no secret, token, assertion or personal data is echoed. Tests are rate limited,
  per workspace or per resource, as their cost asks.
- **Recent activity.** What the connection did lately, as a list: when, what, how it ended and by which credential.
  Never what a request carried. Kept per workspace, under row-level security, the newest 50 from the last 30 days.
- **When it last worked.** The last test kept with its result, and per credential when it was last used, so an owner
  sees a connection going quiet before anyone else does.

The settings page shows the result where the action is, step by step, and says it once through a live region, so a
screen reader announces it as it arrives.

| Connection                                                 | Test                                                                                                                                                                         | Recent activity and last worked                                                                                                                   |
| ---------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| [Single sign-on](single-sign-on.md#test-before-requiring)  | Test configuration: a whole sign-in, by OpenID Connect or SAML, each check of it a step, kept as the connection's `last_test`.                                               | The last test, passed or failed, and `tested_at` for the last that passed.                                                                        |
| [Directory sync](single-sign-on.md#directory-sync)         | `POST .../scim-tests`: the workspace's own SCIM endpoint called over HTTP, as its provider calls it, with a credential of the test's own that only reads and lasts a minute. | `GET .../scim-requests`: each request's operation, resource type, status and token; each token's last request.                                    |
| [Verified domains](single-sign-on.md#check-now)            | `POST .../domains/{domainId}/checks`: the record looked up now, as the daily check looks.                                                                                    | `checked_at`, and `failing_since` while checks don't find it.                                                                                     |
| Webhooks                                                   | `POST .../webhooks/{webhookId}/pings`: a ping delivered, and its status, time and a short excerpt of the answer shown.                                                       | Its deliveries, each attempt's status, time and the first 4 KB of the answer.                                                                     |
| [Connectors](connectors.md#every-connection-can-be-tested) | `POST .../connections/{connectionId}/tests`: the provider's app, the access (refreshed if it must be), the account, what was granted, reading, and for a calendar, writing.  | `GET .../connections/{connectionId}/activities`: each connect, sync, write, import and test; `last_success_at`, `last_synced_at` and `last_test`. |

A new connection ships the three with it: a connector's test is its first request to the tool, made with the
workspace's credentials, and its activity is its sync's runs.

## Background jobs

Work a service does outside a request (checking each verified domain's record every day, sending each webhook
delivery, re-sealing secrets) is a job,
[`internal/jobs`](../../internal/jobs/jobs.go), never a goroutine started from a handler or a loop of a service's own.
No separate worker, broker or scheduler: every API machine runs every hosted service's jobs beside its requests, and
more machines run more of them. One thing done outside the database because of one change (an invitation's email) is
a side effect instead, through the service's outbox ([`internal/outbox`](../../internal/outbox/outbox.go),
[events](events.md#the-outbox)): delivered right after the commit, and swept beside the jobs.

**Each service's own.** A service keeps its queue in its own schema (`tenants.jobs`): the table is a platform
component, made by `internal/jobs`' own migrations, applied in the service's schema before the service's
(`service.Components`), and recorded apart from them. The service runs its own runner over it, paced to its own pool
(`service.Background`, which `serve` starts on every machine). So a service that moves to a database of its own takes
its jobs with it, and no service's jobs wait on another's.

**Enqueued with its change.** A job is written in the transaction of the change that needs it (`Queue.Enqueue`), so
it exists exactly when the change commits. Its payload carries IDs alone: the handler reads the rows as they are when it
runs, and nothing personal sits in the queue. `jobs.Key` keeps one queued or running job per thing (another is
`jobs.ErrDuplicate`, leaving the transaction usable); `jobs.RunAt` starts it later.

**Claimed under a lease, renewed.** Each kind's loop, while it has free slots, claims a batch of its due jobs in one
statement (`FOR UPDATE SKIP LOCKED`, by an index on kind and due time), so machines never wait on, or share, a job. A
claim leases the job, and the runner renews the lease every third of its length while the handler works, so the lease
bounds only how long a dead machine holds a job, never how long a job may run. A job whose lease ended is claimed
again; the attempt that lost it has its context ended (`jobs.ErrLost`) and can record nothing, as every outcome is
written only under the lease that claimed it. A job claimed again and again without an outcome (it stops its machine)
fails once its attempts are spent. Work runs at least once: a handler must be safe to run again.

**Retried, then failed and kept.** A failed attempt is retried with exponential backoff (the kind's first delay,
doubling to its maximum: 30 seconds to an hour by default), jittered a fifth either way so failures that happened
together don't retry together. The last attempt's failure (5 by default, `jobs.MaxAttempts`) fails a one-off job, kept
7 days with its last error, then deleted by the runner's hourly sweep. A handler can ask to run again later without a
failure counted (`jobs.Again`), end the job for good (`jobs.ErrStop`), or fail it for good, its own schedule spent,
whatever attempts it has left (`jobs.Fail`). A panic is a failure, not a crash.

**Periodic jobs** are rows too, one per thing to check (`Queue.Schedule`, keyed by kind and key), never a scan of a
table for what's due. Each runs at its own offset within its period, a hash of its key (`jobs.Next`), so 100,000 daily
checks spread over the day instead of landing at midnight. A periodic job never finishes: done or failed, it waits for
its next turn.

**Paced to the database.** A runner claims nothing while its service's database is busy (`jobs.Pacer`): three
quarters of the service's pool in use, a request having waited for a connection since the last look, or `SELECT 1`
taking over 100 milliseconds. It looks at most once a second, and while busy waits a pause that doubles from a second
to two minutes, jittered. A long job reads a page at a time, by keyset (never an offset, never one statement over
everything), and calls `jobs.Pace` between pages to wait the same way, so background work yields to requests.

**Behind the pooler.** Everything runs on the service's own pool, through the transaction-mode pooler, as requests
do: each claim, renewal and outcome is one statement, the claim's row locks held only within it; nothing sets session
state (the takeover's proven domain is `set_config(..., true)`, the transaction's), no session advisory lock, no
`LISTEN`, no temporary table, and statements are unnamed (`database.ExecMode`). A runner learns of new jobs by polling,
each kind once a second while idle, jittered so machines don't poll in step; a batch that fills its free slots claims
again at once. The tests run the runner through the pooler, as CI does.

**Observed.** Every minute each runner logs, for each kind, its runs since the last report by outcome (`done`,
`retried`, `failed`, `delayed`, `released`, `lost`) beside the queue's backlog: jobs queued, due, running and failed,
and how long the job due longest has waited (`oldest_wait_seconds`), so a queue falling behind shows before anyone
notices. Each failed attempt is logged with its kind, job ID and error.

**Stopping.** On `SIGTERM` the runner claims no more, gives running jobs up to 10 seconds to finish (the server drains
its requests over the same seconds, within Fly's 15), then ends their contexts and hands what's still running back, due
at once, its attempt uncounted, for another machine.

| Kind                   | Of                                              | Every                                                        | At once on a machine | Attempts, backoff           |
| ---------------------- | ----------------------------------------------- | ------------------------------------------------------------ | -------------------- | --------------------------- |
| `exports.build`        | each export                                     | once                                                         | 2                    | 3, 1 minute to 15 minutes   |
| `exports.expire`       | each ready export                               | once, when it expires                                        | 1                    | 5, the default              |
| `imports.check`        | each import's dry run                           | once, picking up where it stopped                            | 2                    | 5, 30 seconds to 10 minutes |
| `imports.apply`        | each import applied                             | once, picking up where it stopped                            | 2                    | 5, 30 seconds to 10 minutes |
| `imports.undo`         | each import undone                              | once                                                         | 1                    | 5, 30 seconds to 10 minutes |
| `imports.expire`       | each import                                     | once, 7 days after it starts                                 | 1                    | 5, the default              |
| `tenants.domain_check` | each verified domain                            | 24 hours; 6 hours while its record is missing                | 8                    | 8, 1 minute to 1 hour       |
| `tenants.reseal`       | each workspace with a single sign-on connection | 7 days                                                       | 1                    | 5, 30 seconds to 1 hour     |
| `webhooks.deliver`     | each webhook delivery                           | once, its attempts on the delivery's schedule (`jobs.Again`) | 16                   | 5, 5 seconds to 5 minutes   |
| `webhooks.reseal`      | each workspace with a webhook                   | 7 days                                                       | 1                    | 5, 30 seconds to 1 hour     |

A delivery's attempts are its own schedule's, not the runner's: a receiver's failure is an attempt recorded and the
next one asked for later, and only once the schedule is spent does the job fail (`jobs.Fail`), kept for an operator
beside the delivery. The runner's attempts and backoff are for the database's errors. The re-sealing jobs are
[secrets at rest's](secrets.md#rotating-a-key).

## Not built yet

Added when a change needs them, not before: two-factor authentication and signing in to the app with a passkey
(identity), tenants' placement, events beyond the outbox ([designed](events.md), being built step by step),
OpenTelemetry tracing, and the parts of [offline-ready writes](#offline-ready-writes) that come with the first record
more than one person changes: versions, `If-Match`, changes feeds and batches.
