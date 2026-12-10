---
title: Open work
description: What's decided or found but not built yet, so anyone can pick it up from the repository on any machine.
kind: reference
owner: "@syntaqx"
reviewed: 2026-12-09
---

This page lists work that's been decided on or found, and isn't built yet: enough on each item to start it without
the conversation it came from. Launch blockers live in [Before real users](go-live.md) instead.

When you leave something for later, add it here: what to do, why it waits, and where to start. When it lands, take it
off in the same pull request.

## Product

### The plans' promises

The plans in [Pricing](../product/pricing.md) promise things the platform doesn't do yet. Each is part of billing, so
it's listed under [Billing](go-live.md#billing) in Before real users.

### The operators' console

Build [the design](operators.md): passkeys and security keys for every account first, then operators in identity
(`identity.operators`, `harbinger operators`), their own session and per-action confirmations, `auth.Operator` with
its roles, the `operator` actor and the operator log, and `web/sudo` at `sudo.<domain>`, behind its gate: finding
people and workspaces, their pages, revoking sessions, locking accounts. Its delivery plan is
[on the page](operators.md#delivery-plan), steps 1 to 5. Every test with two workspaces.

**Waits on:** nothing; it comes before the two items below.

### Complimentary capacity in the console

Make `harbinger complimentary` first-class ([complimentary capacity](operators.md#complimentary-capacity)):
`tenants.complimentary_grants` with a reason, an optional end it lapses at by the clock, and who granted it; the lapse
job; the console's controls; the note on owners' Billing page; and the command's `--reason` and `--until`.

**Waits on:** the operators' console.

### Deals

Build [deals](billing.md#deals): the terms type, templates and their versions, deals offered and accepted, the
catalog's versions, `Bill` rating in its order with worked examples, discount lines and credit grants reported to the
provider idempotently, reconciliation over them, and the "Your terms" card, with the founding template's terms
([the founding offer](billing.md#the-founding-offer-and-the-rules-around-deals)).

**Waits on:** complimentary capacity in the console, and the subscription and metering in
[Before real users](go-live.md#billing): there's nothing to discount until usage is billed.

### An optional step after making a workspace

After /new creates a workspace, an optional, skippable step offers the packages from
[Pricing](../product/pricing.md): Support, Assurance and Retention. Packages sell service and commitments, never
features. Every feature is part of every workspace on every plan, SSO, SAML, 2FA and SCIM included.

**Waits on:** billing. Until then, the step can only say "Talk to us", so it isn't worth a step of its own.

### Single-workspace mode

For self-hosting: one setting runs Harbinger as a single workspace.

- `WORKSPACE_MODE=single|multi`, `multi` by default. It's checked at boot like every other setting.
- The first person to sign up creates the one workspace and owns it. After that, the API refuses to create another.
- After that first workspace, signing up is by invitation only.
- The UI hides the workspace switcher, "New workspace" and Settings › Workspaces. The landing page goes to the one
  workspace, and the marketing pages are hidden.
- Paths stay `/<slug>/...`, so nothing else changes shape.
- The self-hosting docs describe it.

**Waits on:** nothing: it's approved.

### Modules become apps

Retire "modules": what a business installs is an app, and Harbinger's own are Harbinger's apps. One pull request
changes every user-facing word and the identifiers beside it, as [the marketplace's naming](marketplace.md#naming-apps-not-modules)
lists them: www's copy and its catalog (`web/www/lib/modules.ts` and what renders it), pricing, the app's sidebar
(whose Modules group becomes an Add apps item), the workspace's overview, the public docs, AGENTS.md, README.md,
CONTRIBUTING.md and the product docs. The brand's module (a square) and Go's modules stay.

**Waits on:** nothing: [decided](marketplace.md#decided).

### A design partner for placement

Wave 3 is field operations', and placement takes it instead only if a business filling openings from a pool of people
commits as a design partner ([Sequencing](../product/core-and-apps.md#sequencing)). Find one before wave 2 ends. Apply early to
job boards' and background-check providers' partner programs, and find the partner who checks work eligibility as the
employer's agent: each takes months to approve, whichever archetype goes first.

**Waits on:** nothing.

### The vertical kit's designs

Design [the eight primitives](../product/universal-capabilities.md#the-vertical-kit) and
[Checkout](../product/universal-capabilities.md#checkout), each in the engineering docs before its pull requests:
Scheduling first, specified wide (typed resources, pools, dependencies, every shape, holds and the exclusion
constraints), since the rest lean on it. Checkout's design settles whether it's a foundation app of its own or part of
Invoicing. Then build a bundle from public configuration alone, someone outside the core team doing it, as the kit's
test.

**Waits on:** the foundation's designs, below, and the Catalog, Invoicing and Customers apps.

### Customers that nest, and entities on money

Two things decided for wave 0, because what's stored can't take them on later
([Core and apps](../product/core-and-apps.md#foundation-apps)): a customer's parent, so customers nest (client,
division, cost centre), with consolidated invoices and a remit-to per invoice; and an entity on every record that
holds money, as many entities as a workspace runs. Put both in the first schemas of Customers and Invoicing.

**Waits on:** Customers and Invoicing's first designs.

### The enterprise hooks

What [Not now, never precluded](../product/core-and-apps.md#not-now-never-precluded) asks the foundation to keep:
effective dating in `internal/fields` before the first object ships; declared conflicting permissions in the
permissions design, so segregation of duties can be checked later; and approvals designed to take conditions,
delegation and escalation without a new model. The rest (the organization, scoped roles, sandboxes with a preview
channel, SFTP files, the security log streamed out) are built in their waves.

**Waits on:** the foundation's designs, below; effective dating with objects and fields.

### Commerce connectors

The back office for a business whose store runs elsewhere (catalog, orders, stock and customers, synced through a
connector) in wave 4, before a full Storefront. In the same wave, checkout by agents on both open agentic-commerce
protocols, booking through search engines' reservation programs, a consumer-financing connector, and publishing our
integrations into the common integration platforms ([their conventions](architecture.md#integration-platforms)).

**Waits on:** Checkout, and installable apps.

### Compliance paperwork

Flagon's side of [compliance by default](../product/universal-capabilities.md#compliance-by-default), as the
processor for workspaces' data and the controller for its own accounts:

- **A data processing agreement on every plan.** The pricing page, the docs' plans page and the terms list a DPA under
  Assurance today (`web/www/lib/pricing.ts`); move it to every plan, and say so in
  [our promises](../product/pricing.md#our-promises).
- **A public subprocessor list**, with notice before a change. The privacy page's processors
  ([/privacy](https://useharbinger.com/privacy#processors)) are where it starts.
- **Data Privacy Framework self-certification**, with standard contractual clauses and a transfer impact assessment
  as the fallback.
- **The privacy notice** split into what Harbinger does as a controller and what it does as a processor.
- **An accessibility statement** on the site, from [ACCESSIBILITY.md](../../ACCESSIBILITY.md).
- **Registering as a platform that sends texts for many businesses** with the carriers' registry, before text messages
  ship in wave 2.
- **The shared-responsibility statement**, published from
  [the line](../product/universal-capabilities.md#shared-responsibility): what Harbinger guarantees, what each business
  answers for, and that the rules are not legal advice.
- **Switching at no charge**, written into the terms before January 12, 2027, when the EU Data Act bans switching
  charges.

**Waits on:** nothing; legal review of each.

## Platform

What [Universal capabilities](../product/universal-capabilities.md) found the core needs before its first module.
Each is a design of its own first, in the engineering docs, then its pull requests.

### The foundation's designs

Four designs, in this order, each following the page's
[decisions](../product/universal-capabilities.md#the-decisions-to-get-right-early):

1. **Objects and fields:** the `objects` registry, `internal/fields` and its types, custom fields on any object,
   references and the directory in `records`, numbering.
2. **The event spine:** designed in [Events and the outbox](events.md): the outbox, the event log and its relay,
   followers and their cursors, the registry, and [its delivery plan](events.md#delivery-plan). Change events come with objects and fields.
3. **Permissions:** module permissions, custom roles and teams, and the object, record and field levels, the record
   level as a Postgres policy.
4. **The filter language:** its JSON form, its operators by field type, and every list operation taking it.

**Waits on:** nothing. Configuration as versioned data is decided with the first, since it shapes how every
definition is stored.

### What teams wait for

[Teams](workspaces.md#teams) are named groups of a workspace's members, with maintainers and members, and nothing
more yet. What's left, each where it starts:

- **Permissions through a team.** A permission granted to a team adds to its members' roles, and a record shared with a
  team is seen by its members ([roles and permissions](../product/universal-capabilities.md#roles-and-permissions)).
  **Waits on:** the permissions design, above. Start in `services/tenants/permissions.go`, where a membership's
  permissions are asked.
- **Teams within teams.** A team with a parent team, whose members its permissions reach too. **Waits on:**
  permissions through a team: until a team grants something, nesting changes nothing anyone can see. Start with a
  nullable `parent_id` on `tenants.teams`, kept free of cycles.
- **Mentioning a team.** Naming a team in a thread notifies its members. **Waits on:** threads and notifications.
- **Teams from the identity provider.** Directory sync (SCIM) adds, changes and removes teams and who's in them.
  **Waits on:** directory sync.

### Each service's own outbox

Designed in [Events and the outbox](events.md#the-tables-each-service-keeps): each service records its side effects and
events in its own schema, and webhooks follows every service's public events. When it's built, correct
[the apps design's data model](apps.md#the-data-model), which still shows `webhooks.outbox`, and move the security log
into each service's schema ([the security log moves](events.md#the-security-log-moves)).

**Waits on:** the event spine's first pull requests ([delivery plan](events.md#delivery-plan)).

### The marketplace

Build [the marketplace](marketplace.md#phasing): its additions to phase 2's installations (visibility, installing by
link, members' requests, declining an upgrade), then listings, review and publisher verification by command, the
catalog's search and its pages, then first-party apps' registration from the binary, before the first of them.

**Waits on:** phase 2's installations for everything past
listings.

### Seeding listings

The seed has Harbinger's app Daily Digest and Kestrel Labs' Form Relay, installed and asked for
([seeded data](marketplace.md#seeded-data)). When listings land, add theirs to the apps service's seeder
(`services/apps/seed.go`, from `seed.Apps`): both listed and published, a third app's listing as a draft so the review
queue has something in it, and Harbinger verified as a publisher.

**Waits on:** listings (phase 2½).

### The platform's tables in each service

A service can run in a process of its own and on a database of its own
([splitting a service out](architecture.md#splitting-a-service-out)), but the platform's tables still sit beside
everyone's: a service writes the security log (`internal/securitylog`) inside its own transaction, the rate limit
counts at the API, and a service on its own database gets its own copy of `securitylog` and `ratelimit`. So a split
service with no database of its own shares the install's, and a workspace's security log is spread over every database
that wrote it. Each service should keep the platform's tables it writes in its own schema (`<service>.security_events`,
as each already keeps `<service>.idempotency_keys`), its outbox beside them, and the log be read whole from the event
spine.

What's in place: a pool per service (`pools.of` in `cmd/harbinger`), each database migrated as its own target with
the platform's sources (`targets`), and the pooler rules on every pool. What it needs: `internal/securitylog` (and the
outbox, when it comes; the job queue already does) to take the schema they write to, a migration source a service embeds for
it, as `services/example` does its idempotency keys, and one move per service, expand then contract. A consumer that
needs `LISTEN` needs the app role's direct URL as well, a setting beside `<NAME>_DATABASE_URL`, since the pooler
drops it.

**Waits on:** the event spine's design. Start with `securitylog.ForWorkspace` and `ForUser` taking the schema, and tenants' writes.

### Single sign-on

[Single sign-on](single-sign-on.md#single-sign-on) by OpenID Connect is in place. What's left of it:

- **Offered by the address.** The sign-in page links to single sign-on; it doesn't yet offer it as soon as the
  address typed is at a workspace's verified domain with a connection.
- **`private_key_jwt`**, for providers that take it, so no client secret is stored.
- **Accounts on the provider's word**: an address with no account is refused for now
  ([joining at a verified domain](#joining-at-a-verified-domain)).
- **Re-sealing** what an old `ENCRYPTION_KEY` key sealed, so a rotated-out key can be dropped without owners saving
  their secrets again.

**Waits on:** nothing.

### Joining at a verified domain

Someone with a verified address at a workspace's verified domain joins it without an invitation, as a member: the
workspace's owners turn it on per domain, and it's offered on Your workspaces and after signing up. Later, with
single sign-on, an account made on the provider's word for someone without one.

**Waits on:** nothing but the owner's call on whether it's on by default.

### SAML and directory sync

SAML 2.0 beside OpenID Connect as a connection's protocol, and SCIM 2.0 directory sync (provisioning and removing
members from the provider), on [single sign-on's](single-sign-on.md#single-sign-on) model: tenants keeps the
workspace's settings, identity proves the person, and only verified domains' addresses. Free on every plan. Through
maintained libraries, each checked against its conformance suite in CI
([protocols](single-sign-on.md#protocols-by-maintained-libraries)).

**Waits on:** nothing: [single sign-on](single-sign-on.md#single-sign-on) is in place.

### A workspace's own issuer

Each workspace an OpenID Connect issuer at its subdomain or verified domain, with its own signing keys rotated on the
key ring and its own JWKS ([the decision](single-sign-on.md#a-workspaces-own-issuer)), and sign-in on custom
hostnames at the edge with bot and rate-limit controls. The portal's external accounts are its first users. Design
it before the first ID token is issued.

**Waits on:** a key management design, shared with [webhook secrets](#webhook-secrets-encrypted-at-rest), and the
portal's external accounts.

### Passkeys and step-up

Two-factor authentication's design includes passkeys and step-up: a workspace's policy asking for a fresh second
factor before a given action, agents' sensitive writes included ([the decision](single-sign-on.md#passkeys-and-step-up)).
Passkeys for every account come first, with [the operators' console](#the-operators-console).

**Waits on:** passkeys in identity, the console's first step.

### Managed accounts

A workspace with a verified domain claiming and governing the accounts at it
([the decision](single-sign-on.md#managed-accounts)).

**Waits on:** SCIM.

### The API's conventions for integration platforms

REST hooks, sample data per event, lists a poller can follow, fields from objects' schemas, and batch operations
([the conventions](architecture.md#integration-platforms)), each with the first operations that need it: REST hooks
and sample data with the event catalog, fields with objects, batches with the first bulk writes. Then publish
Harbinger into the common integration platforms, in wave 4.

**Waits on:** the event spine and objects and fields.

### Webhook delivery on the job runner

The webhooks service polls its own queue (`webhooks.queue`, with `FOR UPDATE SKIP LOCKED` and a lease) in a worker the
API runs. Move it onto [the job runner](architecture.md#background-jobs): a delivery is a one-off job
(`webhooks.deliver`, its payload the delivery's ID, keyed by it) in the webhooks service's own queue (`webhooks.jobs`),
enqueued in the transaction that records the delivery, calling the worker's one seam,
`deliver(ctx, workspace, deliveryID)`, which sends a delivery and settles or reschedules it. The runner's leases,
backoff, pacing and draining replace the poller's, the queue table and its poller go, and a delivery out of attempts
is kept failed for an operator to see.

**Waits on:** nothing.

### Webhook secrets encrypted at rest

A webhook's signing secret is stored as it is, under row-level security, since signing needs the key itself, not a
hash. Encrypting it with a key the database never holds would keep a database dump from forging deliveries.

**Waits on:** a key management design, which the first other secret kept for use (not only checked) shares.

### Installation tokens and the app's own identity

An installed app can't act in a workspace yet: it has an installation, and nothing to call the API with. Build
[delivery items 19 and 21](apps.md#delivery-plan): app keys and the app's JWT (RFC 7523, with `private_key_jwt` at the
token endpoint), then `POST /workspaces/{workspaceId}/installations/{installationId}/access-tokens` minting an `hbi_`
for an hour, the edge proving it through the installation's row in its tenant, and per-installation rate limits. Its
scopes are the installation's `scopes` column, which installing and upgrading already keep; a suspended installation,
or a deleted app, mints nothing. The manifest's installation scopes then need the `installation_token` kind in the
scope catalog, so an installation can't ask for a scope only a person may hold.

**Waits on:** the principal without a user: `internal/auth`, `internal/scope` and `cmd/harbinger`'s credential router
learning a caller that isn't a person, which the workspace access tokens' work lays. Build `hbi_` as one more route on
it.

### What an installed app hears

Installing records an app's `events` and `webhook_url`, and nothing is delivered. [Delivery item
23](apps.md#delivery-plan), the event catalog, the outbox and the webhooks service's signed delivery, then the
installation's subscriptions (item 24), with a `whsec_` secret per app shown in Developer settings › Apps.

**Waits on:** the event spine's design ([Each service's own outbox](#each-services-own-outbox)).

### The developer surface's rough edges

What registering and installing apps left for later, none blocking:

- **Emails.** Owners and admins get no email when an app is installed, asks for more, or gets a new client secret;
  the security log has each. Send them through the identity service's mail when the workspace's notification
  preferences exist.
- **Publishing to many workspaces.** Publishing walks every installation in its transaction. Once an app has
  hundreds, move the walk to a job fed by the outbox.
- **Tokens on these operations.** Registering, installing and their requests are session-only. Give them scopes
  (`apps:write`, `installations:write`) when a script or an app needs to call them.
- **The owner on the install screen.** It names the app, not the workspace that owns it, since apps can't read
  tenants' names. Show it once the install page asks tenants for the owner's display name.
- **Moving an app to another workspace.** Not possible: register it again in the other. Build a transfer, owners of
  both agreeing, when someone asks.
- **The accessibility checks skip an app's pages** (`web/a11y/lib/pages.ts`), since they need a registered app's ID.
  Seed one for the check.

**Waits on:** nothing.

### A workspace's maximum token lifetime

A workspace setting, owners alone, capping how long a token may reach the workspace: its own access tokens (`hbw_`),
and its members' personal access tokens (`hbp_`) and apps' grants where they act in it. It's an organization policy,
as requiring single sign-on is: a token past the cap, or with no expiry, is refused in that workspace (403, saying the
workspace's policy), while it keeps working everywhere else its holder reaches. The forms for a workspace's tokens
then offer only what the policy allows, and stop offering "No expiration".

- Tenants keeps the setting (`tenants.workspaces`, say `max_token_lifetime`, null for none).
- The edge already knows the workspace and the principal's credential; it needs the credential's creation and expiry
  times to decide, so `auth.Principal` carries them, as it does `SignedInAt`.
- The settings page is under Developers, beside Access tokens.

**Waits on:** nothing. Today any token may be made with no expiry ([access tokens](workspaces.md#access-tokens)),
warned against, and owners are emailed when one of the workspace's is made.

## Engineering

### Published images for self-hosting

Publish the API's and the web apps' images to GitHub's container registry (`ghcr.io/flagon-io/harbinger-api` and the
app's, the docs' and the site's beside it), one tag a release, so an install pulls a version rather than building one
from a checkout. Then the self-hosting guides (`web/docs/content/docs/get-started/self-hosting/`) and
`.deploy/compose/compose.yml` name the image and its tag, and keep building from a checkout as the other way. Deploy's
images are built once in CI and promoted by digest (`.github/workflows/deploy.yml`): publishing tags those same images.

**Waits on:** versioned releases. Until there's a version to tag, the guides say images are built from the checkout.

### An end-to-end MCP test on staging

Connect a real MCP client to `mcp.useharbinger.dev`. Go through OAuth consent and call each tool. Check that a
second workspace's data never shows up, and that `api.useharbinger.dev/mcp` answers 404 (the smoke test checks the
last part).

**Waits on:** someone at a machine with an MCP client. It's a manual check first; automate it if it finds anything.

### The audit log's address and location

When the audit log is built, every audit event records the client's IP address and an approximate location, as the
privacy policy says it will. Take the address from the request's context (`auth.WithClientIP`, set at the edge),
never from a header read again. Look the location up on our own servers, from a GeoIP database file shipped with the
API, read behind one small interface so the provider changes by configuration: DB-IP Lite first, MaxMind GeoIP2 later
if accuracy needs it. DB-IP Lite is under CC BY 4.0, so credit it on the privacy page when it ships. Keep the address
and location only as long as the audit history (90 days included, longer when a workspace pays for it,
[Pricing](../product/pricing.md)).

**Waits on:** the audit log itself. The security log keeps only a hash of the client's network, and stays that way.

### Telling a person who left a workspace of their apps

[The security log's table](apps.md#the-security-log) says `oauth.authorization.workspace_removed` emails the person,
whether an owner or admin removed the workspace from their grant or they left it. The first does; a departure
(`POST /departures`) logs it and sends nothing. Email the person from the departure too, once per grant changed, with
the workspace's name from tenants' roster, after the departure commits.

**Waits on:** nothing.

### The dev-mode error in the root layout

In `make dev`, Next.js reports an error from the root layout's metadata (`generateMetadata` and `connection()`). It
doesn't appear in production builds. Find out whether it's our code or Next's dev server, and fix it or write down
why it's harmless.

### The consent API's notes

The work that built the consent page (#52 to #55) left notes on the consent API's shape that weren't written down
anywhere durable. Reread those pull requests' descriptions, and either change the API or record why it stays as it
is.

### The API reference matches operations loosely

On the docs site's API reference, a link or search for one operation, such as `post /workspaces`, also matches
others on the same path, such as `delete /workspaces/{workspaceId}`. Matching should take the method and the whole
path into account.

## Design

### Pages that scroll sideways on a phone

At 375 px, these pages are wider than the screen:

- `/brand/typography` is 536 px wide;
- the carousel page in the design system is 396 px wide.

Inline code wraps, so it isn't the cause. Look for the widest element on each page.

### The email preview's theme toggle

On the design system's Emails page, with the site in dark mode, the preview's Light and Dark buttons don't show which
one is pressed. The toggle's pressed state needs a visible difference in both themes.

### The marketing site in the new brand

Once the brand foundation (tokens, faces and the mark in Acid) is on `main`, build the marketing site out to it, as
the brand canvas shows: one streak and one acid band per page, illustrated cards, and the footer. The app stays
restrained.
