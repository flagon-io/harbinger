---
title: Deployment
description: "How staging and production run on Fly.io: shipping, the smoke tests, launching and rolling back."
kind: how-to
owner: "@syntaqx"
reviewed: 2026-12-09
---

This is how Flagon runs Harbinger: one worked example, not a requirement. Self-hosting needs none of it: the
[self-hosting guide](../../web/docs/content/docs/get-started/self-hosting/index.mdx) installs it on any servers, behind
any reverse proxy, and its [settings reference](../../web/docs/content/docs/get-started/self-hosting/settings.mdx) has
every setting below.

Staging and production run on Fly.io, in the `flagon` organization: staging on `useharbinger.dev`, production on
`useharbinger.com`. Every environment is a parameter (`.deploy/fly/<environment>/`, the apps' names, the deploy
tokens' names), so the two are the same apps under different names.

Production is coming soon until launch (`COMING_SOON = "true"` in its fly.toml): www and the docs show the coming-soon
page and send every other page to it, the app sends every page of its own there too, and the API answers its probes
and nothing else. Staging is open.

## Staging, not previews

There's one long-lived staging, deployed from `main` on every push that passes CI, and no environment per pull request.
Harbinger has no production traffic yet and a team of a few, and every cost counts. Staging keeps to the terms that make
a long-lived environment trustworthy: only the pipeline changes it, never a hand; its configuration is code
(`.deploy/fly/staging/`); and it's redeployed from `main` with every change.

What that costs:

- A change is seen running only after it merges. Until then, `make dev` and CI are the checks.
- Two changes merged close together reach staging together; a problem is bisected by reverting.
- Staging's data is shared by everyone testing on it.

Revisit when several people change things at once, or once production has real users and staging becomes the last stop
before it. The pipeline is already parameterized by environment, so a preview is a new environment name, its apps, and
a workflow to create and destroy them per pull request.

## What runs where

| App                                | What                                         | Address                                                                                         |
| ---------------------------------- | -------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `harbinger-staging-api`            | The API, and its MCP server                  | `https://api.useharbinger.dev` and `https://mcp.useharbinger.dev`, and Flycast for the web apps |
| `harbinger-staging-www`            | The public site                              | `https://useharbinger.dev` (and `www.`)                                                         |
| `harbinger-staging-app`            | The signed-in product                        | `https://app.useharbinger.dev`                                                                  |
| `harbinger-staging-docs`           | The documentation site                       | `https://docs.useharbinger.dev`                                                                 |
| `harbinger-staging-sudo`           | The operators' console                       | `https://sudo.useharbinger.dev`                                                                 |
| `harbinger-staging-routing`        | The routing engine's travel times (Valhalla) | Flycast alone: `http://harbinger-staging-routing.flycast`                                       |
| `harbinger-staging-routing-solver` | The routing engine's solver (VROOM)          | Flycast alone: `http://harbinger-staging-routing-solver.flycast`                                |
| `harbinger-production-api`         | The API, and its MCP server                  | `https://api.useharbinger.com` and `https://mcp.useharbinger.com`, and Flycast for the web apps |
| `harbinger-production-www`         | The public site                              | `https://useharbinger.com` (and `www.`)                                                         |
| `harbinger-production-app`         | The signed-in product                        | `https://app.useharbinger.com`                                                                  |
| `harbinger-production-docs`        | The documentation site                       | `https://docs.useharbinger.com`                                                                 |
| `harbinger-production-sudo`        | The operators' console                       | `https://sudo.useharbinger.com`                                                                 |

Each app's config is `.deploy/fly/<environment>/<app>.fly.toml`.

The API is public, for its own callers. The app doesn't use that address: its server calls the API on Flycast
(`API_ORIGIN`), Fly's private load balancer inside the organization's WireGuard network, so its requests never leave
Fly. The browser never calls the API for it, and www doesn't call it at all.

Everything runs in `iad` on the smallest Machines (`shared-cpu-1x`: 256 MB for the API, 512 MB for each web app),
stopped when idle and started on the next request: one Machine each in staging, two in production. At rest both cost
next to nothing; the first request after a quiet spell waits a few seconds while a Machine starts. At launch,
production keeps one running (`min_machines_running = 1`).

The [routing engine](routing.md)'s two apps are private: deployed with `--flycast --no-public-ips`, they have no
public address, and only the API reaches them, over Flycast. They run on the smallest Machines too (512 MB for
Valhalla, 256 MB for the solver), none kept running: the first plan after a quiet spell waits a second or two while
they start. They're staging's alone until launch: production's configs are in `.deploy/fly/production/`, but its apps
aren't created, and production's API orders routes on straight lines (`ROUTING_TRAVEL_URL = "none"`). Their images
change only with their own files, so they're built and deployed by their own workflow,
[`routing.yml`](../../.github/workflows/routing.yml), not with every commit: on a push to `main` that changes them,
weekly for the base images' patches, and by hand. It smoke-tests from the API's Machine, over the private network:
`harbinger routing check` asks Valhalla for a matrix and VROOM for a solve.

Fly checks the API's Machines at `/readyz`, and the web apps' at their liveness probe, `/livez`, which answers
from the server alone and never calls the API: an API outage never fails their checks or gets them restarted. It's
open while an app is coming soon.

## How a deploy happens

Every push to `main` runs CI ([`.github/workflows/ci.yml`](../../.github/workflows/ci.yml)): the Go and web jobs, and
beside them, not after, one image job per app ([`.github/actions/image`](../../.github/actions/image/action.yml)). Each
app's image is **built** from the commit (`VERSION` is the commit's SHA, every log line's `version`), with the
build cache GitHub Actions keeps; **scanned** with Trivy (a critical vulnerability with a fix available fails it: take
the fix, then ship); and only then **pushed** to the staging app's own repository in Fly's registry
(`registry.fly.io/<app>`), which deploys nothing. On a pull request the images are built and scanned, never pushed, and only those its changes can affect
([Landing changes](landing-changes.md#each-pull-request-passes-on-its-own)).

Once every test and every image has passed, CI calls [`deploy.yml`](../../.github/workflows/deploy.yml) with the
images' digests, which takes the commit through both environments. Nothing is built there:

1. **Staging.** Each app is **deployed** by the digest CI pushed
   ([`.github/actions/deploy`](../../.github/actions/deploy/action.yml)), so what runs is exactly what was scanned. The
   apps deploy side by side: migrations are safe beside the old code, so the API needn't go first.
2. **Staging's smoke test**: [`scripts/smoke.sh staging`](../../scripts/smoke.sh), from outside, as a visitor, once all
   its deploys are done, even if one failed: the others are live, and the test says what staging is serving.
3. **Production.** Each app is promoted with [`.github/actions/promote`](../../.github/actions/promote/action.yml): the
   image staging just passed with is copied, by digest, into the production app's registry (the copy must keep the
   digest) and deployed there. It's never rebuilt: production runs byte for byte what staging tested. The apps
   side by side again.
4. **Production's smoke test**: `scripts/smoke.sh production`, once its deploys are done, even if one failed.

A failed deploy or smoke test in staging stops everything after it, so a change that breaks staging never reaches
production. A failed deploy or smoke test in production ends the run with an error, "Production deploy failed", in its
summary: production may then be serving the new commit from some apps and the previous one from others. Nothing is
rolled back on its own: decide, then [roll back](#rolling-back) or fix forward. Each deploy job's summary names the
image it deployed.

Before the API's new code starts, Fly runs its release command in a temporary Machine with the app's environment and
secrets: `harbinger migrate` in production, and in staging `harbinger release`, which migrates, then makes whichever
[seeded account](#seeded-accounts) is missing. Migrating applies every hosted service's migrations. If it fails, the
release stops and the old code keeps running. It connects as the database's owner (`DATABASE_OWNER_URL`, a secret set
when the database was [attached](#3-postgres)), straight to Postgres, never through the [pooler](#behind-the-pooler):
without it, or with the pooler's host, the release fails and the new code never starts. Fly's
release command is one command, with no shell in the image to chain two, hence `release`.

Since the apps deploy side by side, www, the app and the docs can be running a commit whose API release failed. So,
as with migrations, a change to a web app that needs something new from the API lands after the API's change, not in
it.

Deploys run one at a time, and each finishes. To redeploy `main` by hand: Actions, CI, Run workflow, on `main`. It
tests, builds and scans the commit again before deploying it.

Base images are pinned to a major or minor version, so their patches arrive with the next build. So that they arrive
when nothing changes too, CI runs on `main` every Monday at 06:00 UTC: it tests, rebuilds and scans the images again (a
critical vulnerability found since the last build fails it) and deploys them to staging alone. Production gets them
with the next change to `main`, through staging as always.

### Across a deploy

A page loaded before a deploy keeps running the old build's code in the browser while the server runs the new one, and
during a rolling deploy each request may reach either. Next.js handles a page's navigations itself: when the server's
build isn't the page's, it loads the next page in full. Server Actions, which every form in the app submits through,
are called by a name Next.js makes from a key, and unless it's given one, each build makes its own: every deploy
would rename every action, and any form open as it landed would fail.

So every image that ships is built with one key, `NEXT_SERVER_ACTIONS_ENCRYPTION_KEY`, the same for every build and
every environment ([`web/config/build.sh`](../../web/config/build.sh), from the GitHub Actions secret of that name). An
action keeps its name from one deploy to the next, even when its code changes, so a form opened before a deploy submits
to the new build as it would have to the old one. The key also encrypts the values an action closes over on their way
through the browser, so every server must hold the same one; it's in the build's output, never in a setting at runtime.
CI refuses to push a web app's image without it.

Only an action that's renamed, moved to another file or removed is gone for the pages loaded before: submitting one
says "Harbinger was just updated" and offers to reload the page (`ErrorBoundaryPage` in
[`web/ui`](../../web/ui/src/components/error-state.tsx)), rather than the error page. What was typed into that form is
lost on reload, so a change that renames or moves an action the app's forms call lands knowing it.

### Images: scanned and deployed by digest, not yet signed

Each image lives only in its app's repository in Fly's registry, and is neither signed nor attested.

- **What holds:** what's deployed is exactly what was scanned. The job that built and scanned an image pushes it only
  after the scan passes, the deploy runs it by the digest that job pushed, never by a tag, and the registry accepts
  pushes only with that app's deploy token.
- **What doesn't:** nothing proves later where an image came from. Someone holding an app's deploy token could push
  and deploy an image of their own. The tokens are scoped to one app each and kept only in GitHub's secrets.
- **Why Fly's registry:** the pipeline builds one image per app per deploy, about 300 MB for each web app, and Fly's
  registry keeps them beside the apps that run them, which is all deploying and rolling back need.

Revisit before launch: sign each image with cosign (keyless) and verify the signature before deploying, and attest its
build provenance. The public repository makes both possible on the free plan
([what GitHub's free plan gives us](#what-githubs-free-plan-gives-us)).

## Seeded accounts

Staging has the seeded accounts ([`internal/seed`](../../internal/seed/seed.go)): people to sign in as while trying
things, each in a situation worth trying (new, a workspace's owner, a member of one, someone in two, an app's
publisher), with fixed IDs, addresses on `.test` and published passwords. The app's sign-in page offers them from a
menu in the email field, locally and on staging, never in production. It has the seeded apps too, installed and asked
for ([seeded data](marketplace.md#seeded-data)).

Staging is public, with no gate in front of it, so their passwords sign anyone into staging as them. That's by choice:
staging holds only test data. Nothing real belongs there, and production never has them: `harbinger seed` refuses to
run anywhere but local, test and staging.

- **Every deploy** makes whichever seeded account, workspace or app is missing (`harbinger release`, staging's release
  command), and leaves every one that exists as it is, so nobody testing on staging is signed out by a merge. If that
  seeding fails, it's logged and the release goes on: the code's migrations are what it needs.
- **By hand**, [Seed staging](../../.github/workflows/seed-staging.yml) (Actions, Seed staging, Run workflow, on `main`)
  puts every seeded account back as written: its password, name and workspaces restored, and everyone signed in as it
  signed out; and every seeded app, with its installations and requests. It runs `harbinger seed --reset` on staging's API Machine over `flyctl ssh console`, with the API's
  staging deploy token (`FLY_DEPLOY_TOKEN_STAGING_API`).
- **Locally**, `make seed` resets them in local Postgres and `make seed-missing` makes what's missing; `make setup` runs
  the second.

### The seeds

Each seed has a plain name and one purpose (`runSeed` in [`cmd/harbinger`](../../cmd/harbinger/main.go) lists them):

| Seed            | What it's for                                                                                                                                                                                                                  |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| accounts        | The seeded people to sign in as, one for each situation worth trying, and their workspaces                                                                                                                                     |
| owners          | The Harbinger workspace's and the demo's real owners, the people `SEED_WORKSPACE_OWNERS` names                                                                                                                                 |
| harbinger       | Harbinger's own workspace as a working software company: its team, fifteen businesses at their offices, its catalog, and a pipeline of deals ([`harbinger.go`](../../internal/seed/harbinger.go))                              |
| apps            | Harbinger's own app and a developer's, installed and asked for, and Harbinger's apps the seeded workspaces have (Field service on the demo)                                                                                    |
| demo            | A sample recurring home-services company, for walkthroughs ([`demo.go`](../../internal/seed/demo.go))                                                                                                                          |
| demo catalog    | What the demo sells: five services and three products, in US dollars ([`demo_work.go`](../../internal/seed/demo_work.go))                                                                                                      |
| demo schedule   | The demo's four technicians, bookable weekdays 8:00 to 17:00 in Delaware's zone, and their jobs' visits                                                                                                                        |
| demo jobs       | A week of jobs around the day it's seeded: done, under way and scheduled, three a day for each technician, and six new ones to dispatch                                                                                        |
| demo photos     | What the technicians photographed on the last working day's visits, drawn by the seed and attached to their jobs in Files; none where files are off ([`demo_photos.go`](../../internal/seed/demo_photos.go))                   |
| demo messages   | What the demo sent its customers: the last working day's service reports and today's reminders, delivered, one bounced and one undeliverable                                                                                   |
| demo agreements | Fifty service agreements at a mix of frequencies, most active, four paused and two cancelled, their visits ahead made and the next four weeks' as jobs ([`demo_recurring.go`](../../internal/seed/demo_recurring.go))          |
| demo routes     | Three territories from the depot, and an applied route plan for each day of the jobs' visits                                                                                                                                   |
| demo billing    | The test payment provider where it's offered, Delaware's rate of no sales tax, and invoices: paid, one in part, two overdue, and the last working day's jobs billed ([`demo_billing.go`](../../internal/seed/demo_billing.go)) |
| demo tasks      | The office's and the technicians' to-dos, on customers and jobs ([`demo_office.go`](../../internal/seed/demo_office.go))                                                                                                       |
| demo workflows  | Five workflows the office manager owns, each making a task when something needs a person                                                                                                                                       |

The demo is its own workspace, **Demo: recurring home services** (`demo-home-services`), marked as sample data (the
workspace's `sample_data`, which only seeding sets), so the app says "Sample data" beside your role under its name. Everyone in it is made up: its technicians and office manager are on `example.com`, have no password and
never sign in; its sixty customers have fixed IDs, `example.com` addresses and `555-01xx` numbers, at made-up
addresses in and around Wilmington, Delaware, where the routing engine's map is. Avery owns it, as do the real owners.
The apps it uses seed their records into it from their own seeders, after the people. Reset it with the rest: Seed
staging, or `make seed` locally; both put it back as written. The demo's jobs are dated from the day they're first
seeded and stay there after (staging seeds only what's missing on each deploy), so reset it to bring its week back
around today.

A seeded workspace's slug is fixed. If someone on staging has made a workspace with one of those slugs, seeding that
workspace stops there, saying which; the other workspace is never taken from its owner. Change the seeded slug. A
seeded app's slug is fixed the same way, and an app registered on staging with one stops its seeding the same way.

### Real owners

The people working on Harbinger sign in to staging as themselves, as owners of the seeded Harbinger workspace and the
demo. `SEED_WORKSPACE_OWNERS` lists their addresses, bare or with a name, comma-separated
(`ada@example.com,Grace Hopper <grace@example.com>`), set on staging's API app (never committed: they're personal
data).

With `SEED_WORKSPACE_OWNER_PASSWORD` set too, a secret, the seed makes their accounts itself, as it makes every
seeded account: their name (the entry's, or the address's local part), their address verified, that password, and
owners of both workspaces. Staging's database can then be reset from nothing and they sign in again at once, the
password kept in a password manager. Each account's ID is made from its address. A reset puts the account back as
written, its password and name too, signing it out, and takes it out of any workspace it made, as for every seeded
account. An account someone made by signing up with one of the addresses is another account, and stops seeding there:
reset the database, or sign up with another address. They're never offered on the sign-in page's menu.

```sh
fly secrets set --app harbinger-staging-api SEED_WORKSPACE_OWNERS="Ada Lovelace <ada@example.com>" SEED_WORKSPACE_OWNER_PASSWORD="..."
```

Without the password, every seeding, the release's and Seed staging's, missing and reset alike:

- makes the account that has verified one of those addresses an owner of Harbinger's workspace and of the demo's, whatever role it had
  there, and a reset keeps it one. The account itself is theirs: seeding never makes it, never sets its password, name,
  sessions or second factors, never takes it out of a workspace and never deletes it.
- invites an address no account has verified yet to be an owner of each, once, from Avery, their seeded owner. The
  invitation isn't emailed, and isn't sent again or extended on later runs. Sign up with the address, then accept it
  from the app's invitations, or wait for the next seeding (every deploy), which makes the new account an owner.

Setting it redeploys the app, whose release seeds what's missing, so the owners are in once it's up. Logs count them
(`owners`, `owners_invited`), never naming anyone. Taking an address out of the setting leaves its person where they
are until the next reset, which takes them out of the workspace as it does everyone the seed doesn't name. Both settings belong where seeding runs: either set in production, an entry that isn't an
address, repeats one, or is a seeded account's, or a password with nobody named, and the API and the release refuse
to start, the error naming the entry's position, never its value.

## The smoke tests

[`scripts/smoke.sh`](../../scripts/smoke.sh) (`make smoke ENV=staging`) checks an environment over its public addresses:
the API's probes, each web app's liveness probe, `www.` redirecting to the bare domain, `noindex` on the API in every environment, and on the web apps everywhere
but production. Then, by whether the
environment's fly.toml says it's coming soon:

- **Open** (staging): the API's root and OpenAPI document; the MCP server's host, with its landing page, its 401
  challenge, its resource metadata and none of the API's routes; the app reaching the API over Flycast (its /readyz, checked coming soon or not),
  its `/` sending you to sign in, its sign-in page, and www sending an old signed-in address there (308); the docs' pages,
  a page's markdown and its `Link` header; each host's `llms.txt` (www's, the app's, the API's and the docs'), linking to
  that environment's own addresses; and, on staging, the team's own docs, which the docs' `llms.txt` lists there and
  nowhere else.
- **Coming soon** (production, until launch): the API answers 404 "Harbinger isn't open yet." past its probes, and so does the MCP
  server's host, everywhere, its `llms.txt` included; www
  and the docs show the coming-soon page at `/` and redirect everything else there, the docs' search, markdown and
  each `llms.txt` included; and the app redirects every page, its `/` and its `llms.txt` included, to www's.

So every deploy proves production is still closed, for as long as it's meant to be.

## Launching

Launching is a change like any other: in each of `.deploy/fly/production/*.fly.toml` but the operators' console's
(which has no coming-soon page: its gate keeps it closed), set `COMING_SOON = "false"` and
`min_machines_running = 1`. It deploys through staging as usual, and production's smoke test then checks it's open.
`COMING_SOON` is optional for an install, open when unset, so ours always say it: `web/config/deployments.test.ts` fails
if any of our fly.tomls leaves it out, and production never opens by a line someone dropped.

Before that, every item in [Before real users](go-live.md) is done.

## Rolling back

- **A bad change:** revert it on `main`. The revert deploys like any other change. This is the default, because the
  history then says what happened.
- **Right now, without waiting for CI:** redeploy the previous image. Every image is in the app's registry, tagged with
  its commit:

  ```sh
  fly releases --app harbinger-production-www --image     # the releases, with their images
  fly deploy --config .deploy/fly/production/www.fly.toml --image registry.fly.io/harbinger-production-www@sha256:…
  ```

  Then revert on `main` too, or the next push deploys the bad change again.

- **A production deploy that failed partway:** some apps run the new commit and some the previous one. Roll back each
  app the run's summary says was deployed, as above: `fly releases --app <app> --image` lists its releases, newest
  first, and the image of the last one before this run's is the one to deploy. An app whose deploy failed may have
  stopped with some Machines on the new image (a rolling deploy replaces them one at a time): `fly status --app <app>`
  shows each Machine's image, and if any has the new one, roll that app back too. Rolling the API back runs its release
  command again, which is safe: migrations are forward-only and already applied.

Migrations don't roll back. They're forward-only and written to work beside the previous code (expand, then contract,
a deploy apart), so rolling the code back never needs the schema rolled back with it.

## A service in a process of its own

Both environments run every service in the API's Machines (`SERVICES = "all"`). When one needs to move, because it
needs to scale apart or deploy apart ([splitting a service out](architecture.md#splitting-a-service-out)), it runs as
a process of its own from the same image, with every request still coming through the API. Shown for tenants on
staging.

**Where it runs.** A process group of the API's app first: one deploy, one release command, the same secrets, and
Machines of its own that scale apart. An app of its own (`harbinger-staging-tenants`, the same image, deployed by the
same workflow) once it needs its own deploy cadence, secrets or region. As a process group, in `api.fly.toml`:

```toml
[processes]
  app = "serve --services=api,identity,apps,billing,webhooks"
  tenants = "serve --services=tenants"

[http_service]
  processes = ["app"] # the public service stays the API's alone
  # ...as before

[checks.tenants] # the tenants Machines, which have no public port, checked on their internal listener
  processes = ["tenants"]
  type = "http"
  port = 8081
  path = "/readyz"
  interval = "15s"
  timeout = "2s"
  grace_period = "5s"
```

**Settings,** in `[env]`, which every process group shares: each process ignores the URL of a service it runs itself.
`INTERNAL_PORT = "8081"`, so the API takes tenants' calls to identity, apps and billing, and tenants takes the API's;
`TENANTS_URL = "http://tenants.process.harbinger-staging-api.internal:8081"`; and `IDENTITY_URL`, `APPS_URL` and
`BILLING_URL` at `http://app.process.harbinger-staging-api.internal:8081`. `SERVICES` stays `all` for anything run
without `--services` (`harbinger release`, a console). An app of its own is the same, at
`http://harbinger-staging-tenants.internal:8081`. The internal listener answers on every interface, IPv6 included, as
Fly's private network needs; it's never in `[http_service]` or `[[services]]`, so nothing outside the private network
reaches it.

**Service token keys,** one pair per environment, or one per app once a service has an app of its own, so each app's
secrets hold only its own signing key. Make the pair without printing the signing key, import it, and add the public
key to every process that takes calls:

```sh
harbinger service-token-key signing.env      # prints the public key
fly secrets import --stage --app harbinger-staging-api < signing.env
rm signing.env
fly secrets set --stage --app harbinger-staging-api SERVICE_TOKEN_PUBLIC_KEYS="<the public key>"
```

To rotate: add the new public key to `SERVICE_TOKEN_PUBLIC_KEYS` everywhere and deploy, then the new signing key, then
drop the old public key. A token lives 30 seconds, so a deploy apart is plenty.

**Its own database,** if it gets one: `TENANTS_DATABASE_URL` (the app role, through the pooler),
`TENANTS_DATABASE_OWNER_URL` (the owner, direct) and `TENANTS_DATABASE_DIRECT_URL` (the app role, direct, for
`LISTEN`), as `scripts/database-secrets.sh` sets the shared three. `harbinger
migrate` then migrates that database too; the data moves over first, by a migration of its own, expand then contract.

## Setting up an environment

Done once per environment, by hand, by someone in the `flagon` Fly organization. Shown for staging; production is the
same with `production` in each name.

### 1. The apps

```sh
fly apps create harbinger-staging-api --org flagon
fly apps create harbinger-staging-www --org flagon
fly apps create harbinger-staging-app --org flagon
fly apps create harbinger-staging-docs --org flagon
fly apps create harbinger-staging-routing --org flagon
fly apps create harbinger-staging-routing-solver --org flagon
fly apps create harbinger-staging-sudo --org flagon
```

The routing engine's two apps get no public address: their deploys pass `--flycast --no-public-ips`, which allocates
the Flycast one.

Then the API's addresses: public ones for `api.useharbinger.dev`, and a Flycast one for the app (its deploys pass
`--flycast` too, which allocates it if it's missing):

```sh
fly ips allocate-v4 --shared --app harbinger-staging-api
fly ips allocate-v6 --app harbinger-staging-api
fly ips allocate-v6 --private --app harbinger-staging-api
```

### 2. Secrets

Each app gets a deploy token of its own, able to deploy that app and nothing else, stored as a GitHub Actions secret:

| Secret                                    | Token                                                                      |
| ----------------------------------------- | -------------------------------------------------------------------------- |
| `FLY_DEPLOY_TOKEN_STAGING_API`            | `fly tokens create deploy --app harbinger-staging-api -x 8760h`            |
| `FLY_DEPLOY_TOKEN_STAGING_WWW`            | `fly tokens create deploy --app harbinger-staging-www -x 8760h`            |
| `FLY_DEPLOY_TOKEN_STAGING_APP`            | `fly tokens create deploy --app harbinger-staging-app -x 8760h`            |
| `FLY_DEPLOY_TOKEN_STAGING_DOCS`           | `fly tokens create deploy --app harbinger-staging-docs -x 8760h`           |
| `FLY_DEPLOY_TOKEN_STAGING_SUDO`           | `fly tokens create deploy --app harbinger-staging-sudo -x 8760h`           |
| `FLY_DEPLOY_TOKEN_STAGING_ROUTING`        | `fly tokens create deploy --app harbinger-staging-routing -x 8760h`        |
| `FLY_DEPLOY_TOKEN_STAGING_ROUTING_SOLVER` | `fly tokens create deploy --app harbinger-staging-routing-solver -x 8760h` |

Production's are the same, `FLY_DEPLOY_TOKEN_PRODUCTION_*`. Promoting reads the image with the staging app's token
and writes it with the production app's, so no token can reach more than its one app.

Pipe each token straight into GitHub, so it's never printed or kept anywhere else:

```sh
fly tokens create deploy --app harbinger-staging-api -x 8760h | gh secret set FLY_DEPLOY_TOKEN_STAGING_API --repo flagon-io/harbinger
```

They expire after a year (`-x 8760h`): put the renewal in the calendar. A missing token fails the deploy, naming it.

They're repository secrets, so any workflow in the repository can read them. The repository is public, so GitHub's
free plan gives it deployment environments: moving each environment's tokens into a `staging` or `production`
environment, which only that environment's deploy jobs can read, is a follow-up
([what GitHub's free plan gives us](#what-githubs-free-plan-gives-us)).

The apps' own secrets are set on Fly, never in a file. Each is described in the
[settings reference](../../web/docs/content/docs/get-started/self-hosting/settings.mdx). The
API's three database connections, `DATABASE_URL`, `DATABASE_OWNER_URL` and `DATABASE_DIRECT_URL`, are set by attaching its
[Postgres](#3-postgres), or by [`scripts/database-secrets.sh`](#behind-the-pooler), never by hand.

`RESEND_API_KEY` is the API's key for sending email: one per environment, with Sending access to that environment's
domain alone (`useharbinger.dev`, `useharbinger.com`), both verified in Resend. Copy it in Resend and set it from the
clipboard, so it's never on screen or in your shell's history:

```sh
fly secrets set --stage --app harbinger-staging-api "RESEND_API_KEY=$(pbpaste)"        # macOS
fly secrets set --stage --app harbinger-staging-api "RESEND_API_KEY=$(cat /dev/clipboard)" # Git Bash
```

`--stage` leaves the running Machines alone; the next deploy picks it up.

`POSTHOG_KEY` is PostHog's project key, on every app of each environment, for error tracking and analytics
([observability](observability.md)); each refuses to start without it, so it's set before the change that reads it
deploys. Set it from a file, never on screen:

```sh
for app in api www app docs; do
  fly secrets set --stage --app "harbinger-staging-$app" POSTHOG_KEY="$(cat posthog-project-token)" > /dev/null
done
```

`INTERNAL_TOKEN` is the environment's internal token, on the API, the app, the docs and the operators' console: the
app's and the console's calls to the API
carry it with the address of the person they're for, which the API believes only with it, and it lets the app's and
the docs' calls past the API's [origin lock](#the-origin-lock). The app, the docs and the console refuse to start
without it. Made
once per environment, set from a file:

```sh
openssl rand -hex 32 > internal-token
for app in api app docs sudo; do
  fly secrets set --stage --app "harbinger-staging-$app" INTERNAL_TOKEN="$(cat internal-token)" > /dev/null
done
rm internal-token
```

`ENCRYPTION_KEY` is the API's keys for the secrets it keeps and must use, a workspace's single sign-on client secret
and its webhooks' signing secrets ([secrets at rest](secrets.md)): 32 random bytes in base64, named, as `k1:<base64>`,
one per environment, on every app or process group that runs tenants or webhooks. The API refuses to start without
it. Made and set without printing it:

```sh
fly secrets set --stage --app harbinger-staging-api ENCRYPTION_KEY="k1:$(openssl rand -base64 32)" > /dev/null
```

Lose it and every sealed secret is lost with it: each workspace's single sign-on fails until an owner saves its client
secret again, and its webhooks until their secrets are rotated. To rotate, put a new key first, keeping the old after
it (`k2:<new>,k1:<old>`): the first seals, the rest only open. Then `harbinger reseal` seals everything under the new
key, and says when the old one can be dropped ([rotating a key](secrets.md#rotating-a-key)).

`POSTHOG_PERSONAL_API_KEY` is a GitHub Actions secret, not Fly's: a PostHog personal API key with the "Source map
upload" scope alone, which CI uploads the web apps' source maps with ([observability](observability.md#source-maps)).

`NEXT_SERVER_ACTIONS_ENCRYPTION_KEY` is a GitHub Actions secret too: the key every web app that ships is built with
([across a deploy](#across-a-deploy)), 32 random bytes in base64, made once and never printed. Changing it renames
every Server Action, as a build without it would, so it's changed only when it must be:

```sh
openssl rand -base64 32 | gh secret set NEXT_SERVER_ACTIONS_ENCRYPTION_KEY --repo flagon-io/harbinger
```

### 3. Postgres

Each environment has a Managed Postgres cluster, `harbinger-staging` and `harbinger-production`, on Postgres 18 in
`iad`, on the smallest plan (`Dev-256`; production moves up a plan before launch):

```sh
fly mpg create --name harbinger-staging --org flagon --region iad --plan Dev-256 --pg-major-version 18 >/dev/null
fly mpg users create <cluster-id> --username harbinger_app --role writer >/dev/null
fly mpg attach <cluster-id> --app harbinger-staging-api --variable-name DATABASE_OWNER_URL >/dev/null
fly mpg attach <cluster-id> --app harbinger-staging-api --username harbinger_app --variable-name DATABASE_URL >/dev/null
scripts/database-secrets.sh staging <cluster-id> direct
```

Each prints a connection string with its password, hence `>/dev/null`: `attach` stores it as the app's secret, and
nothing else needs it. Which host it stores depends on the plan, so
[`scripts/database-secrets.sh`](#behind-the-pooler) then sets all three on the host each needs, `DATABASE_DIRECT_URL`
(`harbinger_app`, for `LISTEN`) among them, and again once the cluster has a pooler. The cluster's default user owns the schemas and runs migrations (`DATABASE_OWNER_URL`, the
release command's). The API connects as `harbinger_app`, a Writer, which can read and write rows but never change
tables, under row-level security (`DATABASE_URL`). Managed Postgres can't create other roles, which is why every
service shares the one app role and keeps to its own schema.

The API keeps its connections warm. Opening one costs a TLS handshake, SCRAM authentication and a new Postgres
backend, on small shared CPUs at both ends: on staging, a request that had to open one took about 190ms where its
neighbours took 30. So `harbinger serve` opens its pool with
[`database.OpenWarm`](../../internal/database/database.go), which keeps three connections open however quiet it gets
(what one page of the app asks for at once) and one spare beside those in use, replacing any that break within a second.
Connections are replaced after an hour, give or take ten minutes, so they don't all close at once and leave the pool
cold. A query whose caller stops waiting (the rate limiter gives Postgres a second) is cancelled on the server, and its
connection kept: dropping it, pgx's default, left the query holding its locks and the next requests opening
connections, and turned one slow second into a burst of them. Keeping connections open matters twice on the Developer plan: it has no connection pooler, and a cluster with no connection
for 15 minutes pauses, so the next request would wait 15 to 25 seconds for it to wake. The plan allows 20
connections, which the API's pool (at most four on its one CPU, twice that while a rolling deploy overlaps two
Machines) and the release command's stay well under. Commands that run and exit (`migrate`, `seed`, `release`)
use `database.Open`, which keeps nothing open while idle.

#### Behind the pooler

Every plan but Developer puts PgBouncer in front of the cluster, in transaction mode: each transaction, or statement
outside one, may run on a different Postgres connection, shared with other clients. Managed Postgres gives two
connection strings, one per host:

| Host                             | What                                    | Which secret                                                                     |
| -------------------------------- | --------------------------------------- | -------------------------------------------------------------------------------- |
| `pgbouncer.<cluster>.flympg.net` | Through the pooler, in transaction mode | `DATABASE_URL` (`harbinger_app`)                                                 |
| `direct.<cluster>.flympg.net`    | Postgres itself, a session of your own  | `DATABASE_OWNER_URL` (the default user), `DATABASE_DIRECT_URL` (`harbinger_app`) |

The API serves through the pooler, and works there because nothing it runs needs a session
([`internal/database`](../../internal/database/database.go)): a tenant's and a user's settings are the transaction's,
its advisory locks are transactions', no statement is prepared by name (each is unnamed, its description cached by
pgx), and the timeouts are `harbinger_app`'s own role defaults, which `database.Open` sets if they're missing, since a
pooler refuses settings sent as a connection starts. Migrations need a session (an advisory lock held across them,
long DDL), so `DATABASE_OWNER_URL` is always the direct host, and `harbinger migrate` refuses the pooler's. So does
`LISTEN`, which hears events the moment they're relayed ([events](events.md#behind-a-transaction-mode-pooler)):
`DATABASE_DIRECT_URL` is `harbinger_app` on the direct host, required wherever a service runs, and `harbinger serve`
refuses the pooler's. Until a cluster has the pooler, all three are the direct host. Locally and in CI, compose.yml's PgBouncer stands in for it, as
strictly configured, so a change that needs a session fails there first.

The three secrets are set by [`scripts/database-secrets.sh`](../../scripts/database-secrets.sh), never by hand and never
printed: `fly mpg attach` won't replace a secret, and prints the connection string, password and all. The script
captures what it prints, rewrites the host, and stages each with `fly secrets import`. Attaching reads a user's current
password; it never rotates it (`fly mpg users rotate-password` does). Which host each secret names is shown by kind
alone, never the URL: in `harbinger serve`'s `hosting` log line and `harbinger migrate`'s `migrated` one
(`database_host`), and by the binary on a Machine:

```sh
scripts/database-secrets.sh staging <cluster-id> direct    # all three on the direct host
scripts/database-secrets.sh staging <cluster-id> pooled    # DATABASE_URL on the pooler, the other two direct
fly secrets deploy --app harbinger-staging-api
fly ssh console --app harbinger-staging-api -C "/harbinger database-hosts"
# DATABASE_URL: pooled
# DATABASE_OWNER_URL: direct
# DATABASE_DIRECT_URL: direct
```

To move a cluster onto a plan with the pooler:

1. Deploy this code while the cluster is still on Developer, and check `database-hosts`. Its first start gives
   `harbinger_app` its timeouts, before any pooler connection exists.
2. Point the secrets at the direct host (`direct`), deploy them, and check `database-hosts` says `direct` for each.
   Nothing then uses the pooler's host, so the upgrade can't change what the API connects through.
3. Upgrade the plan in the dashboard. The pooler restarts; the API, on the direct host, doesn't notice.
4. Point `DATABASE_URL` at the pooler (`pooled`), deploy it, and check `database-hosts` says `pooled` for it and
   `direct` for the other two, the `hosting` line says `pooled`, and `/readyz` answers.

To back out, point `DATABASE_URL` at the direct host again: the API works on either.

### 4. The avatars' bucket

People's pictures are kept in a Tigris bucket (S3-compatible, Fly's own object storage; locally RustFS in
`compose.yml`), one per environment: `harbinger-staging-avatars` and `harbinger-production-avatars`. The browser
uploads straight to it, by a URL the API presigns for one file, and the bucket stays private: once the API has
checked a picture and it's set as someone's avatar, the API publishes that one object (a canned `public-read` ACL on
it alone), and anyone reads it at `STORAGE_PUBLIC_URL` and its key. An upload nobody has set is never public.
Tigris has no bucket policies, so a public prefix isn't possible there; a whole public bucket would expose uploads
before they're checked. The database keeps only each picture's key (`avatars/<id>.webp`), never a URL: `avatar_url`
is built when it's answered, from `STORAGE_PUBLIC_URL`.

`fly storage create`, given the API's app, makes the bucket and its key and sets them as the app's secrets, which the
API reads by those names: `AWS_ENDPOINT_URL_S3`, `BUCKET_NAME`, `AWS_REGION`, `AWS_ACCESS_KEY_ID` and
`AWS_SECRET_ACCESS_KEY`. `STORAGE_PUBLIC_URL`, not secret, is in the API's fly.toml. It prints the secret, hence
`>/dev/null`. Staging's exists, made private (no `--public`); production's is, when it's wanted:

```sh
fly storage create --name harbinger-production-avatars --app harbinger-production-api --yes >/dev/null
```

then uncomment `STORAGE_PUBLIC_URL` in `.deploy/fly/production/api.fly.toml`. Bucket names are global across Tigris:
if the name is taken, choose another and change `STORAGE_PUBLIC_URL` to match.

Two settings on each bucket, once, in Tigris's dashboard or with any S3 client holding the bucket's key:

1. **Object ACLs on.** Tigris ignores an object's ACL until the bucket allows them, a setting in its dashboard
   (console.storage.dev, the bucket's settings). Without it, publishing does nothing and avatars don't show.
2. **CORS for the app**, so its pages can upload from the browser: `PUT`, the `Content-Type` header, from the app's
   origin alone (the AWS CLI shown):

   ```sh
   aws s3api put-bucket-cors --endpoint-url https://fly.storage.tigris.dev --bucket harbinger-staging-avatars \
     --cors-configuration '{"CORSRules":[{"AllowedOrigins":["https://app.useharbinger.dev"],"AllowedMethods":["PUT"],"AllowedHeaders":["Content-Type"],"MaxAgeSeconds":3600}]}'
   ```

The app's Content-Security-Policy must allow both: uploads to the S3 endpoint (`connect-src`) and pictures from
`STORAGE_PUBLIC_URL`'s origin (`img-src`).

Tigris serves a published object only at its public address, `https://<bucket>.t3.tigrisbucket.io/<key>`: its S3
endpoint (`fly.storage.tigris.dev`) answers 403 to anyone without the key, published or not. So `STORAGE_PUBLIC_URL`
is the public address, and uploads go to the S3 endpoint.

What's verified: on staging, the presigned upload, publishing, and reading a published avatar at its public address;
against RustFS, the upload's size and type enforced and the checks (RustFS takes an object's ACL but ignores it, so
locally the bucket lets anyone read `avatars/` instead).

**Storage is optional, so an environment without a bucket has avatars off.** With neither credential set, the API
starts anyway, says at INFO as it starts that avatars are off, and answers 503 "Avatars aren't available yet." to
uploading or setting one; every other operation runs, and `avatar_url` is null. A self-hosted install may run without
storage for good. It still fails closed for what's configured: once either credential is set, every storage setting is
required, and a missing one stops it from starting.

#### The files' bucket

The files attached to records (`services/files`) are kept in a second bucket, one per environment
(`harbinger-staging-files`, `harbinger-production-files`; locally `harbinger-files` in `compose.yml`'s RustFS), and
nothing in it is ever public: the browser uploads by a presigned `PUT` and reads by a presigned `GET` that lasts five
minutes. The API reads it from `FILES_AWS_ENDPOINT_URL_S3`, `FILES_BUCKET_NAME`, `FILES_AWS_REGION`,
`FILES_AWS_ACCESS_KEY_ID` and `FILES_AWS_SECRET_ACCESS_KEY`, and scans uploads as `FILES_SCANNER` says (`none`, or
`clamd://host:port`). Make it as the avatars' (`fly storage create --name harbinger-staging-files`, without
`--public`), but on an app of its own or by hand, then set its settings on the API under the `FILES_` names, and give
it the same CORS rule as the avatars' bucket. It needs no ACLs. Its endpoint is the same as the avatars' bucket's, so
the app's `connect-src` already allows the uploads.

Like the avatars, files are optional and fail closed: with neither files credential set the API starts, says at INFO
that files are off, and answers 503 to every file operation; once either is set, every files setting is required.

#### Moving files to their own domain

User files are to move to a domain of their own (`harbingerusercontent.dev`, `harbingerusercontent.com`), apart from
the product's, so nothing uploaded is ever served from a domain with its cookies. It's a configuration change, since
nothing stores a URL:

1. Point a CNAME for the domain at the bucket's public address (`harbinger-staging-avatars.t3.tigrisbucket.io`), DNS
   only: Tigris issues the domain's certificate itself, so nothing may terminate TLS in front of it.
2. Attach the domain to the bucket in Tigris (its settings, Custom Domains), which issues its certificate. The CNAME
   stays: Tigris renews the certificate through it.
3. Set `STORAGE_PUBLIC_URL` to `https://harbingerusercontent.dev` in the API's fly.toml, and deploy: every
   `avatar_url` changes with it.
4. Change the app's `img-src` to the new origin. Uploads are unchanged: they still go to the S3 endpoint.

None of it is verified yet: the domains aren't bought.

### 5. The domains

DNS for both domains is on Cloudflare, which is also the edge in front of every host ([the edge](#the-edge)). Fly
issues each host's certificate:

```sh
fly certs add useharbinger.dev --app harbinger-staging-www
fly certs add www.useharbinger.dev --app harbinger-staging-www
fly certs add app.useharbinger.dev --app harbinger-staging-app
fly certs add docs.useharbinger.dev --app harbinger-staging-docs
fly certs add sudo.useharbinger.dev --app harbinger-staging-sudo
fly certs add api.useharbinger.dev --app harbinger-staging-api
fly certs add mcp.useharbinger.dev --app harbinger-staging-api
```

and the same for `useharbinger.com` on the production apps. Each host has an `A` and an `AAAA` record pointing at its
app, proxied by Cloudflare (orange cloud) once it's [behind the edge](#putting-a-host-behind-the-edge), DNS only (grey
cloud) before:

| Name                    | Type        | Value                                       |
| ----------------------- | ----------- | ------------------------------------------- |
| `useharbinger.dev`      | `A`, `AAAA` | `66.241.124.25`, `2a09:8280:1::244:7971:0`  |
| `www.useharbinger.dev`  | `A`, `AAAA` | `66.241.124.25`, `2a09:8280:1::244:7971:0`  |
| `app.useharbinger.dev`  | `A`, `AAAA` | `66.241.125.12`, `2a09:8280:1::247:e425:0`  |
| `docs.useharbinger.dev` | `A`, `AAAA` | `66.241.124.59`, `2a09:8280:1::244:7974:0`  |
| `sudo.useharbinger.dev` | `A`, `AAAA` | `66.241.124.45`, `2a09:8280:1::249:a2a6:0`  |
| `api.useharbinger.dev`  | `A`, `AAAA` | `66.241.125.207`, `2a09:8280:1::244:7960:0` |
| `mcp.useharbinger.dev`  | `A`, `AAAA` | `66.241.125.207`, `2a09:8280:1::244:7960:0` |
| `useharbinger.com`      | `A`, `AAAA` | `66.241.125.5`, `2a09:8280:1::244:a127:0`   |
| `www.useharbinger.com`  | `A`, `AAAA` | `66.241.125.5`, `2a09:8280:1::244:a127:0`   |
| `app.useharbinger.com`  | `A`, `AAAA` | `66.241.125.80`, `2a09:8280:1::247:e42d:0`  |
| `docs.useharbinger.com` | `A`, `AAAA` | `66.241.124.164`, `2a09:8280:1::244:a129:0` |
| `sudo.useharbinger.com` | `A`, `AAAA` | `66.241.124.219`, `2a09:8280:1::249:a2a8:0` |
| `api.useharbinger.com`  | `A`, `AAAA` | `66.241.124.99`, `2a09:8280:1::244:a108:0`  |
| `mcp.useharbinger.com`  | `A`, `AAAA` | `66.241.124.99`, `2a09:8280:1::244:a108:0`  |

The IPv4 addresses are Fly's shared ones, the IPv6 each app's own (`fly ips list --app <app>`). The mail records (MX,
and the TXT records Resend verifies) are always DNS only: Cloudflare proxies HTTP alone.

**Certificates renew by DNS.** Behind the proxy, Fly can't prove a host is its by answering for it (TLS-ALPN or HTTP):
Cloudflare answers instead. So each host has an `_acme-challenge` CNAME, DNS only, to the target Fly gives it, and Let's
Encrypt's challenge is answered in Fly's DNS (DNS-01). `fly certs show <host> --app <app> --json` gives the target
(`dns_requirements.acme_challenge`); the pattern is `<host>.<app's id>.flydns.net`:

| Name                                    | Target (CNAME)                             |
| --------------------------------------- | ------------------------------------------ |
| `_acme-challenge.useharbinger.dev`      | `useharbinger.dev.j9nxgq5.flydns.net`      |
| `_acme-challenge.www.useharbinger.dev`  | `www.useharbinger.dev.j9nxgq5.flydns.net`  |
| `_acme-challenge.app.useharbinger.dev`  | `app.useharbinger.dev.j9rj51m.flydns.net`  |
| `_acme-challenge.docs.useharbinger.dev` | `docs.useharbinger.dev.dr9xo8r.flydns.net` |
| `_acme-challenge.sudo.useharbinger.dev` | `sudo.useharbinger.dev.9mwnq2x.flydns.net` |
| `_acme-challenge.api.useharbinger.dev`  | `api.useharbinger.dev.egq6n0k.flydns.net`  |
| `_acme-challenge.mcp.useharbinger.dev`  | `mcp.useharbinger.dev.egq6n0k.flydns.net`  |
| `_acme-challenge.useharbinger.com`      | `useharbinger.com.kql03kx.flydns.net`      |
| `_acme-challenge.www.useharbinger.com`  | `www.useharbinger.com.kql03kx.flydns.net`  |
| `_acme-challenge.app.useharbinger.com`  | `app.useharbinger.com.wk1wdye.flydns.net`  |
| `_acme-challenge.docs.useharbinger.com` | `docs.useharbinger.com.g5813oo.flydns.net` |
| `_acme-challenge.sudo.useharbinger.com` | `sudo.useharbinger.com.dr1qg2n.flydns.net` |
| `_acme-challenge.api.useharbinger.com`  | `api.useharbinger.com.egqe3ek.flydns.net`  |
| `_acme-challenge.mcp.useharbinger.com`  | `mcp.useharbinger.com.egqe3ek.flydns.net`  |

`fly certs check <host> --app <app>` says whether a certificate is issued, and with `--json`, `dns_configured: true`
once the CNAME is seen: renewal is ready.

`mcp.` is the API app's second host, so its records are the API's: the app tells the MCP server's requests from the
API's by `Host`, against `MCP_PUBLIC_URL` in its fly.toml ([the MCP server](apps.md#the-mcp-server)). The smoke test
checks it, so its certificate and records must be in place before the change that sets `MCP_PUBLIC_URL` deploys.

The bare domain is the address: `www.` is served by the same app, which redirects it permanently (308) to the bare
domain, keeping the path and query (`web/www/proxy.ts`). Each page has one address.

Before submitting a domain to the HSTS preload list, every subdomain must serve HTTPS. That's why the header doesn't
ask for preload yet: preloading is hard to undo.

## The edge

Cloudflare is the edge in front of every public host of both environments, for its cache and its protection, each
host put behind it as [below](#putting-a-host-behind-the-edge). A visitor's request goes to Cloudflare, and
Cloudflare's to the Fly app over HTTPS, checked against the app's own certificate. One zone per
environment (`useharbinger.dev`, `useharbinger.com`), configured alike.

### The zone's settings

| Setting                                                       | Value                    | Why                                                                                                                                 |
| ------------------------------------------------------------- | ------------------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| SSL/TLS encryption mode                                       | Full (strict)            | Cloudflare reaches Fly over HTTPS and checks Fly's certificate, so nothing between them can read or change a request.               |
| Always Use HTTPS                                              | On                       | Plain HTTP is redirected at the edge.                                                                                               |
| Minimum TLS version                                           | 1.2                      |                                                                                                                                     |
| Rocket Loader, Email Address Obfuscation, Web Analytics (RUM) | Off                      | Each adds a script to the page, which the [Content-Security-Policy](architecture.md#the-content-security-policy) refuses: no nonce. |
| Bot Fight Mode, and JavaScript detections                     | Off                      | Neither can skip a path, and both challenge or script clients that aren't browsers: MCP and OAuth clients, the API's callers.       |
| Transform Rule: set `Harbinger-Origin-Secret`                 | The environment's secret | [The origin lock](#the-origin-lock).                                                                                                |
| Cache Rules                                                   | Below                    | [Caching](#caching).                                                                                                                |
| WAF custom rule: skip for machine paths                       | Below                    | [Not challenged](#not-challenged).                                                                                                  |

### The origin lock

Each app takes requests only through Cloudflare. A Transform Rule (Rules, Transform Rules, Modify Request Header) sets
`Harbinger-Origin-Secret` to the environment's secret on every request, matching all of them (`true`), and every app
checks it: the API in [`internal/server/origin.go`](../../internal/server/origin.go), the web apps in their proxies
([`web/config/origin.ts`](../../web/config/origin.ts)). Each app's fly.toml names the header (`ORIGIN_LOCK_HEADER`),
and the secret is `ORIGIN_SECRET`, the same on the environment's five apps, a secret on Fly and the rule's value in
Cloudflare, nowhere else:

```sh
openssl rand -hex 32 > origin-secret                      # paste it into the Transform Rule, then delete the file
for app in api www app docs sudo; do
  fly secrets set --stage --app "harbinger-staging-$app" ORIGIN_SECRET="$(cat origin-secret)" > /dev/null
done
```

`ORIGIN_LOCK` in each fly.toml says what an app does with a request that doesn't carry it:

- `report` serves it, and logs it: the API's access log line says `origin_lock`, the web apps log "request without the
  origin secret". That's how the lock rolls out: with the rule in place and every host proxied, the only such lines
  left are checks someone made at Fly directly
  (`fly logs --app harbinger-staging-www | grep -e origin_lock -e "without the origin secret"`).
- `enforce` refuses it, 403: someone at `<app>.fly.dev`, or at Fly's addresses, is turned away.
- `off`, for a deployment with nothing in front.

Fly's checks (the probes: `/livez`, `/readyz`) reach the Machines directly and are always served, and so are the app's
and the docs' calls to the API over Flycast, which carry `INTERNAL_TOKEN` and never leave Fly.

To change the secret: set every app to `report` and deploy, change the rule and the four secrets and deploy, then
`enforce` again.

### The client's address

Rate limits count each client by its address, which comes from the header each fly.toml names (`CLIENT_IP_HEADER`),
believed from the networks in `TRUSTED_PROXIES`. A Machine is reachable only through Fly's proxy and the private
network, so every connection is trusted (`0.0.0.0/0,::/0`), and the header is one a client can't write past its proxy:

- **While any host is DNS only**: `Fly-Client-IP`, the address Fly's proxy took the connection from, set by Fly over
  anything a client sent.
- **Once every host is proxied and the lock enforced**: `CF-Connecting-IP`. Behind Cloudflare, `Fly-Client-IP` is
  Cloudflare's address, the same for many people; Cloudflare names the visitor in `CF-Connecting-IP`, and since
  `enforce` refuses every request that didn't pass Cloudflare, no one else can set it.

The API and the app read it; the app forwards the address to the API in `Harbinger-Client-IP`, with `INTERNAL_TOKEN`.
Every setting, and the other setups a self-hoster may run, is in
[Proxies](../../web/docs/content/docs/get-started/self-hosting/proxies.mdx).

### Caching

Cloudflare keeps static assets alone. Two Cache Rules (Caching, Cache Rules), in this order:

1. **Bypass**: the MCP host (each zone names its own), `/.well-known/`, `/oauth/`, and anything that isn't a static asset. Expression:
   `http.host eq "mcp.useharbinger.dev" or starts_with(http.request.uri.path, "/.well-known/") or starts_with(http.request.uri.path, "/oauth/") or not (starts_with(http.request.uri.path, "/_next/static/") or http.request.uri.path.extension in {"woff2" "woff" "png" "jpg" "jpeg" "webp" "avif" "gif" "svg" "ico"})`.
   Cache eligibility: Bypass cache.
2. **Static assets**: `starts_with(http.request.uri.path, "/_next/static/") or http.request.uri.path.extension in {"woff2" "woff" "png" "jpg" "jpeg" "webp" "avif" "gif" "svg" "ico"}`.
   Eligible for cache; edge and browser TTL: respect the origin's.

What the apps send decides how long (checked on staging): Next's build output under `/_next/static/` (scripts, styles,
fonts), named by its content, is `public, max-age=31536000, immutable`; files from `public/` (icons, brand images) are
`public, max-age=0, must-revalidate`, so the edge asks the app whether they changed; every page is rendered per request,
with a nonce of its own, and is `private, no-cache, no-store`; the API's answers are `private, no-cache` or
`no-store`. Nothing personal is ever kept at the edge.

### Not challenged

Programs fetch some addresses from cloud networks, with no browser to answer a challenge, and a challenge there locks
them out. A WAF custom rule (Security, WAF, Custom rules) skips every challenge and managed rule for them:
`http.host in {"api.useharbinger.dev" "mcp.useharbinger.dev"} or starts_with(http.request.uri.path, "/.well-known/") or starts_with(http.request.uri.path, "/oauth/")`,
action Skip, all remaining custom rules, rate limiting rules, managed rules and Super Bot Fight Mode. That's the API's
and the MCP server's hosts, the OAuth endpoints (`/oauth/token`, `/oauth/revoke`, and the app's `/oauth/authorize`)
and every metadata document (`/.well-known/oauth-authorization-server`, `/.well-known/oauth-protected-resource`,
`security.txt`).

### Long requests

Cloudflare closes a request whose answer hasn't started within 100 seconds (a 524), and an open stream that sends
nothing for as long. Nothing here waits that long: the MCP server answers each message with JSON and has no event
stream ([the MCP server](apps.md#the-mcp-server)), a query is cut off after 5 seconds, and so a tool call answers well
inside it. A stream added later (a tool's SSE, a GET stream) must send a comment line (`:`) at least every 30 seconds.

### Putting a host behind the edge

Staging first, one host at a time, production only once staging has run clean. For each host, in order, checking each
step before the next:

1. **The `_acme-challenge` CNAME**, DNS only ([the domains](#5-the-domains)). Check: `fly certs check <host> --app <app> --json`
   says `"dns_configured": true`.
2. **Once per zone**: SSL/TLS Full (strict), the zone's settings above, the Transform Rule, the Cache Rules and the WAF
   rule. Check: `curl -sI https://<host>/` still answers as before (it's DNS only yet).
3. **Proxy the `A` and `AAAA` records** (orange cloud). Check: `curl -sI https://<host>/` carries `cf-ray` and answers as
   before; the app's sign-in works; `curl -s https://api.<domain>/.well-known/oauth-authorization-server` and
   `https://mcp.<domain>/.well-known/oauth-protected-resource` answer JSON, not a challenge; a static asset's second
   request says `cf-cache-status: HIT`, a page's `DYNAMIC` or `BYPASS`; and the app's logs say nothing of
   `origin_lock` for requests through it.
4. **Once every host of the environment is proxied**: in one pull request, `ORIGIN_LOCK = "enforce"` in its four
   fly.toml files, and `CLIENT_IP_HEADER = "CF-Connecting-IP"` in the API's and the app's
   ([the client's address](#the-clients-address)). Check: `curl -sI https://<app>.fly.dev/` is 403, the host itself
   still 200, `make smoke ENV=<environment>` passes, and the API's access log lines (`fly logs --app <api>`) show no
   `origin_lock`.

To back a host out before step 4, turn its records grey again: the lock in `report` serves it straight from Fly.
After step 4, revert that pull request first (`report`, `Fly-Client-IP`), then turn the records grey.

## Staging stays out of search

Every response from www, the app and the docs outside production carries `X-Robots-Tag: noindex`, set from `APP_ENV`
when the app runs. The API carries it in every environment, production's included, since nothing it serves is meant for
search. robots.txt never disallows crawling, since a crawler that can't fetch a page never reads its `noindex`.
Signing up on staging will be by invitation only, once there's sign-up.

## What GitHub's free plan gives us

The organization is on GitHub's free plan, and the repository is public. GitHub gives public repositories on every
plan the features it keeps from private ones on the free plan, so each of these is available to us now. None is turned
on yet; each is a follow-up:

| Feature                         | What it would give us                                                                                                                                                                                                                                                     |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Rulesets** on `main`          | A pull request, CI passing and a code owner's review (`CODEOWNERS`) required to change it. Until then, `main` changes only through a reviewed pull request, by agreement.                                                                                                 |
| **Deployment environments**     | `staging` and `production`, each holding its own deploy tokens as environment secrets, readable only by its deploy jobs ([Secrets](#2-secrets)), and production's able to ask for a required reviewer or a wait before it deploys.                                        |
| **Artifact attestations**       | Signed build provenance for each image (`actions/attest-build-provenance`), recorded in the public Sigstore instance, and checked before deploying ([Images](#images-scanned-and-deployed-by-digest-not-yet-signed)).                                                     |
| **GitHub's container registry** | Free storage and transfer for public packages, so images could also be kept, signed, in `ghcr.io`. A public package can be pulled by anyone: the images hold only what the public repository already does, but check that before publishing them, since they'd be public. |
