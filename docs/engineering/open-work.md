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
provider idempotently, reconciliation over them, and the "Your terms" card. The founding template's terms are the
owner's choice ([decisions](billing.md#decisions-for-the-owner)).

**Waits on:** the owner's decisions, complimentary capacity in the console, and the subscription and metering in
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

### Which archetype goes first

[Universal capabilities](../product/universal-capabilities.md#sequencing) puts the CRM first, since it's the
archetype that's most the core. If field service goes first instead, scheduling, the portal and offline sync move up;
if placement does, the portal, the time and invoicing building blocks, SMS, and text from files with search by
meaning.
Decide it, and change the sequence to match.

**Waits on:** the owner's call.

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
  **Waits on:** single sign-on and directory sync.

### Each service's own outbox

Designed in [Events and the outbox](events.md#the-tables-each-service-keeps): each service records its side effects and
events in its own schema, and webhooks follows every service's public events. When it's built, correct
[the apps design's data model](apps.md#the-data-model), which still shows `webhooks.outbox`, and move the security log
into each service's schema ([the security log moves](events.md#the-security-log-moves)).

**Waits on:** the event spine's first pull requests ([delivery plan](events.md#delivery-plan)).

### Single sign-on

Build [the design](single-sign-on.md#single-sign-on): a workspace's OpenID Connect connection in tenants, the sign-in
in identity (PKCE, state, nonce, the ID token's checks, the address at a verified domain of that workspace), sessions
recording that they came through it, the edge asking for one where it's required, testing before requiring, and
owners' recovery codes. Its tests run the whole flow against a fake provider in Go, with two workspaces.

**Waits on:** [its decisions](single-sign-on.md#decisions-it-waits-on), encryption at rest first: there's nowhere to
keep a client secret yet.

### Joining at a verified domain

Someone with a verified address at a workspace's verified domain joins it without an invitation, as a member: the
workspace's owners turn it on per domain, and it's offered on Your workspaces and after signing up. Later, with
single sign-on, an account made on the provider's word for someone without one.

**Waits on:** nothing but the owner's call on whether it's on by default.

### Checking verified domains again

A verified domain stays verified while its record is gone ([verified domains](single-sign-on.md#verified-domains)).
Check each again now and then (a job, once there's somewhere to run one), marking it unverified after its record has
been gone for a while, with its owners emailed first; and let a workspace whose record is found take a domain from
one whose record is gone, at verification. The second needs a way to find the holder: `claimed_domains` deliberately
says only the domain.

**Waits on:** somewhere to run periodic jobs.

### SAML and directory sync

SAML 2.0 beside OpenID Connect as a connection's protocol, and SCIM 2.0 directory sync (provisioning and removing
members from the provider), on [single sign-on's](single-sign-on.md#single-sign-on) model: tenants keeps the
workspace's settings, identity proves the person, and only verified domains' addresses. Free on every plan.

**Waits on:** single sign-on.

### Events for a workspace's webhooks

A workspace's webhooks deliver only `ping` today ([services/webhooks](../../services/webhooks/README.md)): the event
type registry lists only what's actually sent. Each of the core's events joins it with its producer, declaring the
scope a subscriber needs, once a change can record its event in its own transaction:

| Event type                      | When                               | Scope a subscriber needs |
| ------------------------------- | ---------------------------------- | ------------------------ |
| `workspace.updated`             | Its name, slug or settings change. | `workspaces:read`        |
| `workspace.member.added`        | Someone joins.                     | `members:read`           |
| `workspace.member.role_changed` | A member's role changes.           | `members:read`           |
| `workspace.member.removed`      | Someone leaves or is removed.      | `members:read`           |
| `workspace.invitation.created`  | An invitation is sent.             | `invitations:read`       |
| `workspace.invitation.accepted` | An invitation is accepted.         | `invitations:read`       |
| `workspace.invitation.revoked`  | An invitation is withdrawn.        | `invitations:read`       |

The webhooks service then reads each service's outbox through the bus, and enqueues a delivery for each active
endpoint subscribed to the event's type, the way it enqueues a ping now.

**Waits on:** the event spine.

### Webhook delivery on `internal/jobs`

The webhooks service polls its own queue (`webhooks.queue`, with `FOR UPDATE SKIP LOCKED` and a lease) in a worker
the API runs. Once `internal/jobs` lands, delivery moves onto it: the job calls the worker's one seam,
`deliver(ctx, workspace, deliveryID)`, which sends a delivery and settles or reschedules it, and the queue table and
its poller go.

**Waits on:** `internal/jobs`.

### Webhook secrets encrypted at rest

A webhook's signing secret is stored as it is, under row-level security, since signing needs the key itself, not a
hash. Encrypting it with a key the database never holds would keep a database dump from forging deliveries.

**Waits on:** a key management design, which the first other secret kept for use (not only checked) shares.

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
