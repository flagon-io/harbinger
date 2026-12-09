---
title: Deployment
description: "How staging and production run on Fly.io: shipping, the smoke tests, launching and rolling back."
kind: how-to
owner: "@syntaqx"
reviewed: 2026-12-09
---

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

| App                         | What                        | Address                                                                                         |
| --------------------------- | --------------------------- | ----------------------------------------------------------------------------------------------- |
| `harbinger-staging-api`     | The API, and its MCP server | `https://api.useharbinger.dev` and `https://mcp.useharbinger.dev`, and Flycast for the web apps |
| `harbinger-staging-www`     | The public site             | `https://useharbinger.dev` (and `www.`)                                                         |
| `harbinger-staging-app`     | The signed-in product       | `https://app.useharbinger.dev`                                                                  |
| `harbinger-staging-docs`    | The documentation site      | `https://docs.useharbinger.dev`                                                                 |
| `harbinger-production-api`  | The API, and its MCP server | `https://api.useharbinger.com` and `https://mcp.useharbinger.com`, and Flycast for the web apps |
| `harbinger-production-www`  | The public site             | `https://useharbinger.com` (and `www.`)                                                         |
| `harbinger-production-app`  | The signed-in product       | `https://app.useharbinger.com`                                                                  |
| `harbinger-production-docs` | The documentation site      | `https://docs.useharbinger.com`                                                                 |

Each app's config is `.deploy/fly/<environment>/<app>.fly.toml`.

The API is public, for its own callers. The app doesn't use that address: its server calls the API on Flycast
(`API_ORIGIN`), Fly's private load balancer inside the organization's WireGuard network, so its requests never leave
Fly. The browser never calls the API for it, and www doesn't call it at all.

Everything runs in `iad` on the smallest Machines (`shared-cpu-1x`: 256 MB for the API, 512 MB for each web app),
stopped when idle and started on the next request: one Machine each in staging, two in production. At rest both cost
next to nothing; the first request after a quiet spell waits a few seconds while a Machine starts. At launch,
production keeps one running (`min_machines_running = 1`).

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
things, each in a situation worth trying (new, a workspace's owner, a member of one, someone in two), with fixed IDs,
addresses on `.test` and published passwords. The app's sign-in page offers them from a menu in the email field, locally
and on staging, never in production.

Staging is public, with no gate in front of it, so their passwords sign anyone into staging as them. That's by choice:
staging holds only test data. Nothing real belongs there, and production never has them: `harbinger seed` refuses to
run anywhere but local, test and staging.

- **Every deploy** makes whichever seeded account or workspace is missing (`harbinger release`, staging's release
  command), and leaves every one that exists as it is, so nobody testing on staging is signed out by a merge. If that
  seeding fails, it's logged and the release goes on: the code's migrations are what it needs.
- **By hand**, [Seed staging](../../.github/workflows/seed-staging.yml) (Actions, Seed staging, Run workflow, on `main`)
  puts every seeded account back as written: its password, name and workspaces restored, and everyone signed in as it
  signed out. It runs `harbinger seed --reset` on staging's API Machine over `flyctl ssh console`, with the API's
  staging deploy token (`FLY_DEPLOY_TOKEN_STAGING_API`).
- **Locally**, `make seed` resets them in local Postgres and `make seed-missing` makes what's missing; `make setup` runs
  the second.

A seeded workspace's slug is fixed. If someone on staging has made a workspace with one of those slugs, seeding that
workspace stops there, saying which; the other workspace is never taken from its owner. Change the seeded slug.

## The smoke tests

[`scripts/smoke.sh`](../../scripts/smoke.sh) (`make smoke ENV=staging`) checks an environment over its public addresses:
the API's probes, each web app's liveness probe, `www.` redirecting to the bare domain, and `noindex` everywhere but
production. Then, by whether the
environment's fly.toml says it's coming soon:

- **Open** (staging): the API's root and OpenAPI document; the MCP server's host, with its landing page, its 401
  challenge, its resource metadata and none of the API's routes; the app reaching the API over Flycast (its /readyz, checked coming soon or not),
  its `/` sending you to sign in, its sign-in page, and www sending an old signed-in address there (308); the docs' pages and `llms.txt`, and, on staging, the team's own docs.
- **Coming soon** (production, until launch): the API answers 404 "Harbinger isn't open yet." past its probes, and so does the MCP
  server's host, everywhere; www
  and the docs show the coming-soon page at `/` and redirect everything else there, the docs' search, markdown and
  `llms.txt` included; and the app redirects every page, its `/` included, to www's.

So every deploy proves production is still closed, for as long as it's meant to be.

## Launching

Launching is a change like any other: in each of `.deploy/fly/production/*.fly.toml`, set `COMING_SOON = "false"` and
`min_machines_running = 1`. It deploys through staging as usual, and production's smoke test then checks it's open.
`COMING_SOON` has no default in production, so production never opens by a setting someone forgot.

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

## Setting up an environment

Done once per environment, by hand, by someone in the `flagon` Fly organization. Shown for staging; production is the
same with `production` in each name.

### 1. The apps

```sh
fly apps create harbinger-staging-api --org flagon
fly apps create harbinger-staging-www --org flagon
fly apps create harbinger-staging-app --org flagon
fly apps create harbinger-staging-docs --org flagon
```

Then the API's addresses: public ones for `api.useharbinger.dev`, and a Flycast one for the app (its deploys pass
`--flycast` too, which allocates it if it's missing):

```sh
fly ips allocate-v4 --shared --app harbinger-staging-api
fly ips allocate-v6 --app harbinger-staging-api
fly ips allocate-v6 --private --app harbinger-staging-api
```

### 2. Secrets

Each app gets a deploy token of its own, able to deploy that app and nothing else, stored as a GitHub Actions secret:

| Secret                          | Token                                                            |
| ------------------------------- | ---------------------------------------------------------------- |
| `FLY_DEPLOY_TOKEN_STAGING_API`  | `fly tokens create deploy --app harbinger-staging-api -x 8760h`  |
| `FLY_DEPLOY_TOKEN_STAGING_WWW`  | `fly tokens create deploy --app harbinger-staging-www -x 8760h`  |
| `FLY_DEPLOY_TOKEN_STAGING_APP`  | `fly tokens create deploy --app harbinger-staging-app -x 8760h`  |
| `FLY_DEPLOY_TOKEN_STAGING_DOCS` | `fly tokens create deploy --app harbinger-staging-docs -x 8760h` |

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

The apps' own secrets are set on Fly, never in a file. Each is listed in [`.env.example`](../../.env.example). The
API's two database connections, `DATABASE_URL` and `DATABASE_OWNER_URL`, are set by attaching its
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
```

Each prints a connection string with its password, hence `>/dev/null`: `attach` stores it as the app's secret, and
nothing else needs it. Which host it stores depends on the plan: replace both with
[`scripts/database-secrets.sh`](#behind-the-pooler) once the cluster has a pooler. The cluster's default user owns the schemas and runs migrations (`DATABASE_OWNER_URL`, the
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

| Host                             | What                                    | Which secret                            |
| -------------------------------- | --------------------------------------- | --------------------------------------- |
| `pgbouncer.<cluster>.flympg.net` | Through the pooler, in transaction mode | `DATABASE_URL` (`harbinger_app`)        |
| `direct.<cluster>.flympg.net`    | Postgres itself, a session of your own  | `DATABASE_OWNER_URL` (the default user) |

The API serves through the pooler, and works there because nothing it runs needs a session
([`internal/database`](../../internal/database/database.go)): a tenant's and a user's settings are the transaction's,
its advisory locks are transactions', no statement is prepared by name (each is unnamed, its description cached by
pgx), and the timeouts are `harbinger_app`'s own role defaults, which `database.Open` sets if they're missing, since a
pooler refuses settings sent as a connection starts. Migrations need a session (an advisory lock held across them,
long DDL), so `DATABASE_OWNER_URL` is always the direct host, and `harbinger migrate` refuses the pooler's. Until a
cluster has the pooler, both are the direct host. Locally and in CI, compose.yml's PgBouncer stands in for it, as
strictly configured, so a change that needs a session fails there first.

The two secrets are set by [`scripts/database-secrets.sh`](../../scripts/database-secrets.sh), never by hand and never
printed: `fly mpg attach` won't replace a secret, and prints the connection string, password and all. The script
captures what it prints, rewrites the host, and stages both with `fly secrets import`. Attaching reads a user's current
password; it never rotates it (`fly mpg users rotate-password` does). Which host each secret names is shown by kind
alone, never the URL: in `harbinger serve`'s `hosting` log line and `harbinger migrate`'s `migrated` one
(`database_host`), and by the binary on a Machine:

```sh
scripts/database-secrets.sh staging <cluster-id> direct    # both on the direct host
scripts/database-secrets.sh staging <cluster-id> pooled    # DATABASE_URL on the pooler, DATABASE_OWNER_URL direct
fly secrets deploy --app harbinger-staging-api
fly ssh console --app harbinger-staging-api -C "/harbinger database-hosts"
# DATABASE_URL: pooled
# DATABASE_OWNER_URL: direct
```

To move a cluster onto a plan with the pooler:

1. Deploy this code while the cluster is still on Developer, and check `database-hosts`. Its first start gives
   `harbinger_app` its timeouts, before any pooler connection exists.
2. Point both secrets at the direct host (`direct`), deploy them, and check `database-hosts` says `direct` twice.
   Nothing then uses the pooler's host, so the upgrade can't change what the API connects through.
3. Upgrade the plan in the dashboard. The pooler restarts; the API, on the direct host, doesn't notice.
4. Point `DATABASE_URL` at the pooler (`pooled`), deploy it, and check `database-hosts` says `pooled` for it and
   `direct` for the owner, the `hosting` line says `pooled`, and `/readyz` answers.

To back out, point both at the direct host again: the API works on either.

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

What's verified: the presigned upload, its size and type enforced, the checks, publishing as a call the bucket takes,
and reading by the public URL, all against RustFS (which takes an object's ACL but ignores it, so locally the bucket
lets anyone read `avatars/` instead). Not verified until it runs on staging: that Tigris serves a published object at
`https://<bucket>.fly.storage.tigris.dev/<key>`, and the two settings above.

**Until a bucket exists, avatars are off, and that's deliberate.** With neither credential set, the API starts anyway,
logs at ERROR on every start that avatars are off, and answers 503 "Avatars aren't available yet." to uploading or
setting one; every other operation runs, and `avatar_url` is null. That's a temporary exception to failing closed, so
the API needn't wait on a bucket nobody's made: it fails closed for what's configured, since once either credential is
set, every storage setting is required and a missing one stops it from starting. Once both environments have their
buckets, make the credentials required like every other setting, and remove the exception
(`storage.ErrNotConfigured`).

#### Moving files to their own domain

User files are to move to a domain of their own (`harbingerusercontent.dev`, `harbingerusercontent.com`), apart from
the product's, so nothing uploaded is ever served from a domain with its cookies. It's a configuration change, since
nothing stores a URL:

1. Point a CNAME for the domain at the bucket (`harbinger-staging-avatars.fly.storage.tigris.dev`), DNS only.
2. Attach the domain to the bucket in Tigris (its custom domains), which issues its certificate.
3. Set `STORAGE_PUBLIC_URL` to `https://harbingerusercontent.dev` in the API's fly.toml, and deploy: every
   `avatar_url` changes with it.
4. Change the app's `img-src` to the new origin. Uploads are unchanged: they still go to the S3 endpoint.

None of it is verified yet: the domains aren't bought. Tigris's steps for a custom domain may differ in detail; check
its documentation when doing it.

### 5. The domains

DNS for both domains is on Cloudflare. Fly issues the certificates, so the records point straight at Fly (DNS only,
not proxied by Cloudflare):

```sh
fly certs add useharbinger.dev --app harbinger-staging-www
fly certs add www.useharbinger.dev --app harbinger-staging-www
fly certs add app.useharbinger.dev --app harbinger-staging-app
fly certs add docs.useharbinger.dev --app harbinger-staging-docs
fly certs add api.useharbinger.dev --app harbinger-staging-api
fly certs add mcp.useharbinger.dev --app harbinger-staging-api
```

and the same for `useharbinger.com` on the production apps. Each command prints the records to create, which go in
Cloudflare as DNS only (grey cloud), never proxied:

| Name                    | Type        | Value                                       |
| ----------------------- | ----------- | ------------------------------------------- |
| `useharbinger.dev`      | `A`, `AAAA` | `66.241.124.25`, `2a09:8280:1::244:7971:0`  |
| `www.useharbinger.dev`  | `A`, `AAAA` | `66.241.124.25`, `2a09:8280:1::244:7971:0`  |
| `app.useharbinger.dev`  | `A`, `AAAA` | `66.241.125.12`, `2a09:8280:1::247:e425:0`  |
| `docs.useharbinger.dev` | `A`, `AAAA` | `66.241.124.59`, `2a09:8280:1::244:7974:0`  |
| `api.useharbinger.dev`  | `A`, `AAAA` | `66.241.125.207`, `2a09:8280:1::244:7960:0` |
| `mcp.useharbinger.dev`  | `A`, `AAAA` | `66.241.125.207`, `2a09:8280:1::244:7960:0` |
| `useharbinger.com`      | `A`, `AAAA` | `66.241.125.5`, `2a09:8280:1::244:a127:0`   |
| `www.useharbinger.com`  | `A`, `AAAA` | `66.241.125.5`, `2a09:8280:1::244:a127:0`   |
| `app.useharbinger.com`  | `A`, `AAAA` | `66.241.125.80`, `2a09:8280:1::247:e42d:0`  |
| `docs.useharbinger.com` | `A`, `AAAA` | `66.241.124.164`, `2a09:8280:1::244:a129:0` |
| `api.useharbinger.com`  | `A`, `AAAA` | `66.241.124.99`, `2a09:8280:1::244:a108:0`  |
| `mcp.useharbinger.com`  | `A`, `AAAA` | `66.241.124.99`, `2a09:8280:1::244:a108:0`  |

The IPv4 addresses are Fly's shared ones, the IPv6 each app's own (`fly ips list --app <app>`). `fly certs check
<hostname> --app <app>` says whether a certificate is issued.

`mcp.` is the API app's second host, so its records are the API's: the app tells the MCP server's requests from the
API's by `Host`, against `MCP_PUBLIC_URL` in its fly.toml ([the MCP server](apps.md#the-mcp-server)). The smoke test
checks it, so its certificate and records must be in place before the change that sets `MCP_PUBLIC_URL` deploys.

The bare domain is the address: `www.` is served by the same app, which redirects it permanently (308) to the bare
domain, keeping the path and query (`web/www/proxy.ts`). Each page has one address.

Before submitting a domain to the HSTS preload list, every subdomain must serve HTTPS. That's why the header doesn't
ask for preload yet: preloading is hard to undo.

## Staging stays out of search

Every response from www, the app and the docs outside production carries `X-Robots-Tag: noindex`, set from `APP_ENV`
when the app runs. robots.txt never disallows crawling, since a crawler that can't fetch a page never reads its `noindex`.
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
