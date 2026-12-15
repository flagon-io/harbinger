---
title: Universal capabilities
description: >-
  What the core gives every app and every business, where the line between the core and an app falls, and the
  order it's built in.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Harbinger should be able to stand in for very different software: a marketing-and-sales CRM suite, a field-service
operations platform for service businesses, a general CRM, a customer journey orchestration platform, ERP-style
operations, or a platform that fills openings from a pool of people. None of them is the core. This page works out what all of them rely on that isn't any one's domain, so the
core builds it once and every app, and every business, gets it the same way.

It's for the team, deciding what the core owns. Each capability says what it is, which archetypes need it, what it
means for the architecture, how far along it is, and the questions it leaves open.
[Assembling the archetypes](#assembling-the-archetypes) builds each one from the core and apps, and
[Sequencing](#sequencing) says what comes first and [which decisions](#the-decisions-to-get-right-early) are
expensive to get wrong.

## The archetypes

| Short name    | What it is                                           | What sets it apart                                                                                                                                                                                                                               |
| ------------- | ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| The suite     | A marketing-and-sales CRM suite                      | Contacts, companies and deals in pipelines; marketing email, forms, landing pages and sequences; lead scoring and attribution.                                                                                                                   |
| Field service | A field-service operations platform                  | Customers and service locations, recurring service under agreements, scheduling and dispatch, routes, people in the field on phones, stock on vehicles, a portal.                                                                                |
| The CRM       | A general CRM                                        | Contacts, organizations, deals or cases, activities and tasks, shaped to the business with custom objects and views.                                                                                                                             |
| Journeys      | A customer journey orchestration platform            | Real-time events from sites and apps, unified profiles, audiences, journeys with waits and decisions, many channels, consent, frequency caps, experiments.                                                                                       |
| Operations    | ERP-style operations                                 | Orders, catalog, inventory at locations, purchasing, invoicing and a ledger, approvals, multi-currency, documents.                                                                                                                               |
| Placement     | A platform that fills openings from a pool of people | People and the organizations with openings; each person put forward for an opening moving through stages of its own; interviews, placements, time billed at a margin; outreach with consent; people matched to openings by what their files say. |

Each capability's status is one of:

- **Built**: on `main`.
- **Planned**: designed in another of our docs, and not built. The capability links to it.
- **New**: named here first; it needs a design of its own before it's built.

## The line

### What makes a capability the core's

A capability belongs to the core when it passes all three tests:

1. **It can be said without a domain's words.** "A record has an owner" can; "a deal has an amount" can't. If
   describing it needs a noun from one kind of business, it's an app's.
2. **More than one archetype needs it**, and each would build it differently if the core didn't. Two is the bar, not
   six.
3. **It has to work across apps.** A timeline shows the email, the invoice and the visit together; a permission is
   checked the same way on every record; a workflow reacts to any app's event. Built inside one app, it stops at
   that app's edge.

One reason overrides the count: **a guarantee the platform makes** is the core's even if only one app needs it at
first. Tenancy, permissions, the audit trail, consent and usage metering are promises to a business, and an app
can't be trusted to keep a promise it could also forget. Consent is the example: only marketing apps send today,
but any app, workflow or agent may send tomorrow, and every one of them must pass the same check.

For a borderline case, ask: _if two apps built this separately, would a business notice?_ Two timelines, two tag
lists, two ways to filter, a person unsubscribed in one place and emailed from another: if it would, it's the core's.

### Three tiers

| Tier             | What it is                                                                                                                                                         | Its rules                                                                                                                                                       |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The core         | The platform's services and `internal/`. It knows records, people, time, places and money as types, never a domain.                                                | Always on in every workspace. It never depends on an app.                                                                                                       |
| Foundation apps  | Domain-neutral apps others build on: the people and organizations a business deals with, a catalog, invoicing and payments, scheduling, inventory and time worked. | Apps in every way: their own service, schema, events and client. Other apps may call them; they call only the core and other foundation apps, never in a cycle. |
| First-party apps | A domain: deals, agreements and visits, journeys, purchasing.                                                                                                      | Depend on the core and foundation apps. An app never calls another app: what two apps both need is a foundation app, and we promote it to one.                  |

Both are Harbinger's apps, made by Harbinger and installed from the same marketplace as third-party apps. [Core and apps](core-and-apps.md) carries this line into that model: what every
workspace gets as the core, the first-party catalog, how apps require each other, what our own apps may do that
others' can't, and the bundles a workspace starts from.

**Why the people a business deals with aren't core.** A contact is nearly universal, but not quite: a workspace that
runs only purchasing and inventory needs suppliers, not leads. Keeping them in a foundation app (call it parties)
keeps the core free of a domain's words. So the core's messaging and consent address an **endpoint** (an email
address, a phone number, a device) about a **subject** (any record), never a contact, and they work the same whether
the person is a customer, a supplier or someone who filled in a form.

A foundation app passes its own test: apps in different areas need the same domain-neutral object, and a business
would notice two copies of it (two customer lists, two price lists). Then it's one foundation app, never duplicated.

### How an app gets the core

The rules in [AGENTS.md](../../AGENTS.md) hold: services talk only over HTTP, and the platform never imports a
service. An app reaches the core in five ways, and only these:

- **Clients.** Each core service's client package, in process or remote
  ([how services talk](../engineering/architecture.md#how-services-talk-to-each-other)).
- **Events.** It publishes its own on the bus, and subscribes to the core's and foundation apps'.
- **Registries.** At startup it registers what it contributes, under its own namespace: objects, fields, permissions,
  scopes, events, tools, extension points, notification types, merge fields and offline data sets. The registries are
  the core's, as [Apps, authorization and MCP](../engineering/apps.md#one-vocabulary) already has it for scopes.
- **Platform packages.** The libraries in `internal/` every service uses: field types and validation, the filter
  language, the outbox, sequences, money, templates.
- **UI slots.** Harbinger draws an app's objects (lists, boards, record pages) from their registered schemas, and the
  app adds its pages and panels at extension points.

**The core never depends on an app.** It imports none, holds no client of one, and learns about apps' records
from their events: search, the timeline and reports are projections built from them. Where the core acts on a
app's records for someone (a workflow step, an agent's tool call, a form's submission), it calls the app's
public operations through the edge, as that someone, the way an [MCP tool call](../engineering/apps.md#each-tool-call-is-an-api-request)
does. Permissions and tenancy then apply exactly as they would to a person.

### Coded and configured apps

An app can be made two ways. A **coded app** is a service: Go, its schema, its operations. A **configured
app** is a package of definitions only (objects, fields, pipelines, views, workflows, templates, forms, roles),
versioned and installed into a workspace the way an app is. Much of what sets an archetype apart is configuration:
a service agreement is an object with a recurrence and a price, a renewal is a pipeline, a reminder is a workflow. A
coded app is for what configuration can't express: a route solver, a ledger's double entry, a journey engine at
volume.

That sets the standard the core's model is held to: **it must be complete enough to express a configured app.** A
capability that only code can use is half built.

## The capabilities

Grouped as a business meets them. Where a capability names a new core service, it's a proposal: the service list is
settled in the design that builds it.

### The data model

#### Objects and records

An **object** is a kind of thing a business keeps (a contact, a deal, a visit, a part), with a stable key, its fields,
a display name and the views it has. A **record** is one of them. An app's objects live in its own tables; a
workspace's **custom objects** live in the core's.

- **Needed by:** all six. Custom objects are how the CRM and the suite fit a business, and how field service tracks
  what no app predicted.
- **In Harbinger:** a new `objects` service keeps the registry of object types. An app registers its objects at
  startup (`<app>.<object>`); a workspace adds custom objects. A new `records` service stores custom objects'
  records in generic tenant-owned tables and serves them through generic operations
  (`/workspaces/{workspaceId}/objects/{objectKey}/records`). `records` also keeps a **directory** of every record in
  the workspace (object, ID, display name, owner, deleted or not), built from change events, which references, search
  and the timeline read.
- **Status:** New. The reference service's notes are a hard-coded object.
- **Hard questions:** the OpenAPI document is one for every workspace, so custom objects' operations are generic, and
  their schemas come from a per-workspace endpoint (`GET .../objects/{objectKey}` answering JSON Schema); MCP tools
  per custom object need tool lists per workspace. How a custom object becomes an app's when one is built for it.
  How many custom records before a workspace's custom data needs tables of its own.

#### Fields and field types

A field has an immutable key, an editable label, a type, its validation, and flags: required, filterable,
restricted, sensitive. The types: text, long text, rich text, number, decimal, percentage, boolean, date, date and
time, duration, select, multi-select, email, phone, URL, money, quantity, address, geo point, area, reference, member,
team, status, recurrence, file, and computed (formula, rollup).

- **Needed by:** all six.
- **In Harbinger:** one type system, a platform package (`internal/fields`): each type's JSON form, validation,
  normalization (phones in E.164, addresses lowercased), filter operators, sorting, and how search, exports and
  templates render it. Every service uses it, so money means the same in every app. **Custom fields on any
  object**, an app's included: definitions in `objects`, values on the owning row in a `custom_fields` `jsonb`
  column keyed by field key, validated by the owner against the definition it caches from `objects` by its ETag. A
  record and its custom values are one row and one transaction, never a side table another service owns.
- **Status:** New.
- **Hard questions:** changing a field's type (don't: make a new field, convert in a job, archive the old one).
  Limits per object. A filterable custom field needs an index made at runtime, per workspace, which the app role
  can't make: a privileged job, or a search projection instead. A restricted field's values in events, for
  subscribers without its permission.

#### Relationships

A **reference** field points at one record of a given object. Many-to-many relationships with a label (a person is
the billing contact of one organization and an employee of another) are **associations**: edges between any two
records, of types an app or a workspace defines. An association is only a label: when a link between two records
needs fields, stages or permissions of its own, it's a [link object](#link-objects).

- **Needed by:** all six. Every archetype's value is in what's connected: the visit to the location to the customer,
  the order to its lines to its stock, the person to the opening they were put forward for.
- **In Harbinger:** references are fields, stored on the row as the target's ID with its object's key. Across services
  there's no foreign key, so a reference is checked on write against the directory in `records`, and each reference
  field declares what happens when its target is deleted (clear it, or refuse the delete), acted on from the
  `record.deleted` event. Associations are `records`' too, one tenant-owned table of edges, so a record page can show
  what's related across apps.
- **Status:** New.
- **Hard questions:** the directory is eventually consistent, so a reference to a record made a moment ago may not
  check yet: wait briefly, or ask the owner when it's a foundation app. Refusing a delete across services needs a
  synchronous question the owner asks `records` before deleting.

#### Link objects

Some links between two records are things in their own right. A person put forward for an opening has stages of its
own (put forward, interviewed, offered, placed or turned down), its own dates and notes, documents, who may see it,
and a history; so does a contact's part in a deal, with their influence, or a member on a visit, with their hours. A
**link object** is an object whose records each join two others, by two required references.

- **Needed by:** placement (the submission, a person put forward for an opening, is most of its work), the suite and
  the CRM (a contact's part in a deal), field service (the people on a visit), operations (a supplier's price and lead
  time for an item).
- **In Harbinger:** a link object is an object like any other, in an app's tables or in `records`, registered in
  `objects` as a link: its two references, and whether a pair may repeat (once only, or again over time). Being an
  object, it gets everything an object gets: fields and custom fields, a pipeline, the timeline, comments, files,
  permissions, search, history and change events. The record pages at both ends list it. Associations stay plain
  labelled edges; a link that needs more is a link object from the start
  ([decided below](#the-object-and-field-model)).
- **Status:** New.
- **Hard questions:** who may see a link: its own owner and team, or whoever may see either end (an organization's
  portal account sees who was put forward for its openings, never those people's other submissions). Deleting an end:
  each reference refuses it, or deletes the links too. Merging two people moves their links, and two links to one
  opening then collide. Counts at the ends (how many people were put forward) are rollups, so they lag across
  services. Turning an association type into a link object once a workspace wants a field on it.

#### Identifiers and numbering

IDs are TypeIDs. People also need **numbers** (`INV-2027-00042`), per object and per workspace, in a format the
workspace sets; some must have no gaps (invoices, in many places, by law). And records carry **external IDs**, their
IDs in other systems, so imports and syncs update rather than duplicate.

- **Needed by:** all six; gapless numbers by operations, field service and the suite's quotes; external IDs by
  placement above all, whose openings arrive from other systems and go out to others.
- **In Harbinger:** a platform package, `internal/sequence`, with its counters in each service's own schema, the way
  idempotency keys are, so a number is taken in the same transaction as its record: gapless by a row lock where the
  format asks for it, from a Postgres sequence otherwise. Formats are definitions in `objects`. External IDs are
  unique by object, source and ID, kept by the owner.
- **Status:** TypeIDs Built; numbering and external IDs New.
- **Hard questions:** a gapless counter serializes every insert of its object in a workspace; it's right only where
  it's required.

#### History and versions

Every change to every record, field by field: who made it (a person, an app, an agent, a workflow), when, through
what, and the values before and after. And versions of definitions (an object's fields, a workflow, a template), so a
run uses the version it started with.

- **Needed by:** all six; operations, field service and placement for compliance, the suite and the CRM to see what
  changed.
- **In Harbinger:** the change event carries each changed field's before and after; the `activity` service keeps a
  record's history from it. It's distinct from the security log, which records access and grants. Definitions are
  versioned rows, immutable once published, as app versions are.
- **Status:** the security log Built ([the security log](../engineering/apps.md#the-security-log)); record history New.
- **Hard questions:** sensitive fields' history (kept redacted). Restoring a record to a past version. How long
  history is kept, and metered.

#### Effective dating

A field's value as of a date: a pay rate that changes from the first of next month, a price from a season's start, a
manager from a reorganization's day. Future-dated values are kept, never purged, and take effect on their day; a
**correction** (the value was always wrong) is told apart from an **update** (the value changes from a date), so the
past stays as it was known; and any record can be read as of any date.

- **Needed by:** placement (pay and bill rates), operations (prices, costs), field service (agreements' prices), and
  every later app that models an organization or pays people.
- **In Harbinger:** a capability of `internal/fields`, turned on per field, built before the first object ships, since
  stored values can't take it on afterwards. Reads default to today; read operations and the filter language take an
  as-of date.
- **Status:** New.
- **Hard questions:** how corrections show in history beside updates. Rollups and search as of a past date.

#### Deleting, restoring and concurrent edits

Deleting moves a record to a trash it can be restored from for a time, then purges it. Two people editing one record
don't overwrite each other.

- **Needed by:** all six; concurrent edits matter most offline.
- **In Harbinger:** a deleted marker by convention, through `internal/fields`, and `record.deleted`, `.restored` and
  `.purged` events. `If-Match` on writes, already planned with the first resource more than one person changes.
- **Status:** trash New; `If-Match` Planned ([requests](../engineering/architecture.md#requests)).
- **Hard questions:** unique fields and records in the trash. Restoring a record whose references were cleared.

### People and access

#### Identity, workspaces and members

People, sign-in, sessions and tokens are identity's; workspaces, memberships, invitations and roles are tenants'.

- **Needed by:** all six.
- **Status:** Built ([workspaces and their members](../engineering/workspaces.md)), passkeys and security keys
  included, added in account settings. Two-factor authentication and signing in with a passkey Planned
  ([not built yet](../engineering/architecture.md#not-built-yet)).

#### Roles and permissions

Who may do what, at four levels:

1. **Object and action**: read, create, edit, delete, export, per object, per role.
2. **Record**: own records, the team's, or all; plus a record shared with a person or a team.
3. **Field**: a restricted field is hidden or read-only for roles without its permission, everywhere it goes.
4. **Actions an app registers** (`crm.deals:approve-discount`).

- **Needed by:** all six. Operations hides cost prices; the suite limits reps to their own deals; field service shows
  people in the field only their day's work; placement hides pay rates and margins.
- **In Harbinger:** tenants keeps roles, teams and permission sets, and answers "what may this membership do" once per
  request at the edge, into the principal. The record level is enforced in Postgres, like tenancy: on an object that
  turns it on, a second policy reads the caller, their teams and their reach (`app.member_id`, `app.team_ids`,
  `app.reach`), set in `database.InTenant`, so a forgotten filter fails closed. The field level is the owner's projection, through a helper in `internal/fields`. Search,
  reports and AI retrieval index who may see each record and filter before ranking. A token's scopes still bound what
  an app may ask; the person's permissions bound what they may do; both must allow it
  ([what a token may do](../engineering/apps.md#what-a-token-may-do)).
- **Status:** three roles Built; app permissions and custom roles Planned
  ([roles](../engineering/workspaces.md#roles)); object, record and field levels New.
- **Hard questions:** the record policy's cost on large tables. Managers seeing their reports' records (teams in a
  hierarchy). An installed app's bot has no team: it sees what its scopes allow, all of it.
- **Later, never precluded:** roles scoped to a part of [the organization](#the-organization) or an entity; groups by
  intersection (the managers in one entity); restrictions by field on top of a role. **Segregation of duties:** pairs
  of permissions declared as conflicting (raising a supplier's bill and approving it), checked when a role is given,
  and refused or flagged. The permission model keeps the hooks now; the controls come in wave 7
  ([Core and apps](core-and-apps.md#not-now-never-precluded)).

#### Teams

Groups of members, for record access, assignment, notifications and territories.

- **Needed by:** all six.
- **Status:** groups with their maintainers and members, what they grant and teams within teams Built
  ([teams](../engineering/workspaces.md#teams)); record access by team Planned
  ([the record level](../engineering/permissions.md#the-record-level)).

#### The organization

How a business is put together, apart from who's in its workspace: **positions** apart from the people who hold them,
organizations and cost centres, **entities** (the legal companies it runs), and reporting lines, a matrix where one
person reports two ways. Every part effective-dated, so a reorganization is planned ahead and history reads as it was.

- **Needed by:** operations and the suite at size; placement (clients' divisions and cost centres); every approval
  that goes up a line.
- **In Harbinger:** entities first, since money can't take them on later: every record that holds money names its
  entity from the first one stored, as many entities as a workspace runs and no fee for any of them
  ([Pricing](pricing.md#our-promises)). Positions, organizations and reporting lines in wave 5, beside Employees;
  approvals, roles and delegation then reach along them.
- **Status:** New.
- **Hard questions:** what's core (entities, the tree permissions and approvals walk) and what's Employees' (positions
  and the people in them). Consolidation across entities, with Accounting.

#### Single sign-on and SCIM

Sign-in is the workspace's choice, in either direction, and neither is required. Being an identity provider isn't a
goal of Harbinger's; letting a business choose is, [swappable both ways](#replace-or-integrate) like every other
capability:

- **Their identity provider for Harbinger.** A workspace's members sign in to Harbinger through its own identity
  provider, and are added, changed and removed by it (SCIM), teams included.
- **Harbinger as the identity provider for their other tools.** A workspace may sign its members in to its other tools
  through [its own issuer](../engineering/single-sign-on.md#a-workspaces-own-issuer), and provision their accounts
  there by SCIM out ([the identity provider for connected tools](../engineering/single-sign-on.md#the-identity-provider-for-connected-tools)).

Every plan includes both ([Pricing](pricing.md)).

- **Needed by:** every archetype, once a business is big enough.
- **In Harbinger:** OpenID Connect, SAML and SCIM through maintained libraries, each conformance-tested in CI, with
  OpenID Certification as a goal. Passkeys and step-up are part of two-factor authentication's design: a workspace's
  policy may ask for a fresh second factor before a given action, an agent's sensitive writes included. A workspace
  with a verified domain may claim the accounts at it and govern them as managed accounts, after the managed-users
  pattern ([managed accounts](../engineering/single-sign-on.md#managed-accounts)).
- **Status:** domain verification and single sign-on by OpenID Connect Built
  ([verified domains and single sign-on](../engineering/single-sign-on.md)); SAML, SCIM, managed accounts and step-up
  New, and Harbinger as the identity provider for other tools New, for wave 2.

#### People outside the workspace

A business's customers sign in to its portal; partners and subcontractors see some records.

- **Needed by:** field service (customers see visits, pay and sign), the suite and the CRM (customer and partner
  portals), journeys (a preference center), operations (a supplier portal), placement (two portals: people see their
  submissions and enter their time; organizations see who's put forward for their openings and approve time).
- **In Harbinger:** they're neither identity's people nor members. A workspace's own **external accounts**,
  tenant-owned, sign in by an emailed code at the workspace's portal address, as a new principal kind the edge proves.
  It reaches only operations that declare it, and only the records linked to its subject (a contact, an
  organization) by an explicit grant. Kept by `identity`, apart from members; what each may reach is a new `portal` service's. Outside collaborators who are people with
  accounts stay a grant on records, as planned.
- **Status:** external accounts Planned ([external accounts](../engineering/forms-portal-documents.md#external-accounts)); outside collaborators Planned
  ([where what comes later fits](../engineering/workspaces.md#where-what-comes-later-fits)).
- **Two populations, never merged.** Identity keeps members and each workspace's external accounts apart, for good:
  the same person as a customer of two workspaces has two external accounts, since workspaces share nobody outside
  them. A workspace signs its external accounts in under
  [its own issuer](../engineering/single-sign-on.md#a-workspaces-own-issuer), on its subdomain or a verified domain,
  with bot and rate-limit controls at the edge; in wave 5, a business's customers may bring their own single sign-on.
  External accounts are never priced per person: they count only through the meters they already move (records,
  requests) ([Pricing](pricing.md#our-promises)).
- **Hard questions:** whether an external account can become a member. Abuse of the portal's sign-in.
- **Core, and not:** signing a workspace's members in to its other tools, as an OpenID Connect and SAML provider on
  its own issuer, with SCIM out, is the core's, an optional capability in wave 2
  ([single sign-on and SCIM](#single-sign-on-and-scim)). Governing that access (requests, reviews and certifications,
  birthright access, joiners, movers and leavers) is **Access**, a first-party app for wave 5
  ([Core and apps](core-and-apps.md#sequencing)).

#### Workspace settings and apps

A workspace's locale, time zone, base currency, fiscal year, business hours, its brand (logo and colors on the
portal, emails and documents), its domains (the portal's, those it sends email from), and **which apps are on**.

- **Needed by:** all six.
- **In Harbinger:** tenants. An app that's off answers 404 in that workspace, and switching one on switches on the
  foundation apps it needs.
- **Status:** name and slug Built; the rest New.

### A record's life

#### Timeline and activity

One stream per record of what happened to it and around it: its changes, emails sent and received, calls, visits,
invoices, comments, form submissions, journey steps. From every app, on the record and on related records: the
visit shows on the customer and on the location.

- **Needed by:** all six.
- **In Harbinger:** a new `activity` service, built from events. An app registers which of its event types are
  timeline entries, and how each reads; it may also post an entry directly (a logged call). Each entry lists the
  records it's about, from the event's subjects and their references.
- **Status:** Planned ([A record's life](../engineering/records-life.md)).
- **Hard questions:** fan-out (an organization with a hundred thousand contacts). Volume: tracked events are summed
  up, not each an entry. An entry about a restricted record is restricted too.

#### Comments, mentions and notes

Threads on any record, mentioning members or teams, which notifies them; notes in rich text on any record. Internal
by default; a comment shared to the portal says so. **Reactions**: a member marks a record or a comment with one of a
small set, counted and shown with who reacted, so a record can be a post others answer and cheer, as recognition is.

- **Needed by:** all six.
- **In Harbinger:** `activity`.
- **Status:** Planned ([A record's life](../engineering/records-life.md)). The reference service's notes stand in for the idea, nothing more.

#### Tasks

Work for a member or team, due by a time, with reminders and checklists, on any record, made by hand, recurring, or
by a workflow.

- **Needed by:** all six: a follow-up on a deal, a visit's checklist, a purchase order to receive.
- **In Harbinger:** a new core `tasks` service. The Tasks app on the product page is its pages.
- **Status:** Planned ([A record's life](../engineering/records-life.md)).

#### Files and attachments

Files attached to any record, with versions and previews; photos from the field with when and where they were taken.

- **Needed by:** all six.
- **In Harbinger:** a new `files` service, on the bucket `internal/storage` already reaches, in the private bucket
  [Before real users](../engineering/go-live.md#files-on-their-own-domain) plans: short-lived links, checked by
  membership and the record's permissions. Storage is metered.
- **Status:** storage Built (avatars); private files and attachments planned ([A record's life](../engineering/records-life.md)).
- **Hard questions:** a file attached to two records follows which record's permissions. Uploads from phones on bad
  networks need to resume. Scanning what's uploaded. The text inside a file is [its own capability](#text-from-files).

#### Tags, owners and assignment

Workspace-wide labels on any record. An owner (a member) and a team on every object that wants one, and rules that
assign (round robin, by territory, by load).

- **Needed by:** all six.
- **In Harbinger:** tags in `records`; owner and team as system fields from `internal/fields`; assignment rules as
  automation.
- **Status:** Planned ([A record's life](../engineering/records-life.md)).

#### Statuses and pipelines

A neutral sequence of stages, each in a category (not started, in progress, done, abandoned), with what a record needs
to enter a stage, the transitions allowed, and time in each. An object may have several (new business and renewals).
Deals, jobs, orders, purchase orders, tickets and submissions are all a record moving through one.

- **Needed by:** all six.
- **In Harbinger:** definitions in `objects`, a `status` field type in `internal/fields` that enforces transitions on
  the owner's write, and a `record.stage_changed` event. The board view draws it.
- **Status:** Planned ([A record's life](../engineering/records-life.md)).
- **Hard questions:** a stage that waits on an approval. Moving records when a stage is removed.

#### Renewal clocks

Any record can carry a **renewal clock**: a start, a term, a notice period, whether it renews on its own, an owner, and
reminders before each date. Contracts, subscriptions, certificates, warranties and suppliers' documents all keep
one, so "what renews or lapses in the next 90 days" is one list across apps.

- **Needed by:** operations (suppliers' contracts and documents), field service (agreements, warranties), the suite
  and the CRM (customers' contracts), placement (credentials), and every business's own software and subscriptions.
- **In Harbinger:** a core field type, its dates triggering [workflows](#triggers-and-workflows). Contract extraction,
  an [AI](#ai) step, reads dates, parties, renewal terms and price-uplift clauses from a document into the clock,
  metered as all AI is ([pass-through](pricing.md#pass-through-rates)).
- **Status:** New, for wave 3 with Agreements.

### Search and views

#### Global search

Every record a person may see, across apps, by name, number, email, phone or address, forgiving typos.

- **Needed by:** all six.
- **In Harbinger:** a new `search` service, a projection of each object's searchable fields from change events, on
  Postgres's full-text and trigram indexes first. Filtered by permission before ranking.
- **Status:** New.
- **Hard questions:** how far behind the index may run. When Postgres stops being enough.

#### Text from files

The text inside what's uploaded (documents, spreadsheets, PDFs, and images by optical character recognition), pulled
out and kept with the file's version, so search finds a record by what its files say, and AI steps can read it to
fill in fields.

- **Needed by:** placement (a person's documents, searched, read into their fields, and matched), operations
  (suppliers' documents read in), field service (photos of forms and plates), the suite and the CRM (attachments found
  by search).
- **In Harbinger:** `files` extracts the text after an upload, as a job, keeps it beside the version, and emits
  `file.text_extracted`. `search` indexes it under the records the file is attached to, with their permissions.
  Reading fields out of the text is an AI step on `ai`, which writes them through the owner's operations, as an agent
  would, so they're in the record's history as the step's. Character recognition goes through a provider adapter,
  metered.
- **Status:** New.
- **Hard questions:** which formats, and parsing untrusted files safely (kept apart, with limits on size and time).
  Text from a file is data, never instructions, when a model reads it. The text is personal data as the file is:
  erased with it and kept no longer. Extracting again when the extractor improves.

#### Search by meaning and matching

**Search by meaning** finds records by what they're about rather than the words they share: "someone who has run a
warehouse" finds a person whose documents say they managed a distribution center. **Matching** ranks the records of
one object against a record of another (people for an opening, openings for a person) by meaning and by the filter
language's hard conditions (where, when available, at what rate), and says why each ranks where it does.

- **Needed by:** placement (central: matching people and openings), the suite and the CRM (similar accounts, routing a
  request by what it asks), operations (an item found from a supplier's own description of it), and agents' retrieval
  in every archetype.
- **In Harbinger:** vectors are a projection, as search's index is: `search` keeps one per searchable record, and per
  passage of a file's text, made from change events, in Postgres with a vector index first, beside the full-text
  index. So one query combines words, meaning and the filter language, filtered by permission before ranking, and AI
  retrieval reads the same index. `ai` makes the vectors, through the workspace's providers, metered. The core's part
  of matching is the primitive, "rank these records against this one, under this filter"; what makes a good match
  (the weights, the rules, the explanation) is an app's, coded, calling `ai`.
- **Status:** New.
- **Hard questions:** changing the model that makes the vectors means making every one again, so each vector keeps
  its model and version. Vectors are personal data: made again when the record changes, gone when it's erased.
  Self-hosted installations bring their own provider or a local model. Fields a workspace marks as never used in
  ranking stay out of what's embedded, restricted fields always. When Postgres stops being enough.

#### One filter language

One grammar for a condition, everywhere one is written: a list's query, a view, a segment, a workflow's condition, a
permission rule, a report. JSON on the wire
(`{"and": [{"field": "stage", "op": "in", "value": ["won"]}]}`), each type's operators from `internal/fields`, relative
dates ("in the last 30 days"), related records ("has an unpaid invoice") and, once tracked events arrive, behavior
("viewed pricing three times this week").

- **Needed by:** all six, and every other capability that selects records.
- **In Harbinger:** a platform package, `internal/filter`, that parses, checks against an object's fields, and compiles
  to SQL for the owner and to the search projection's query. **Every object's list operation takes it**, a house rule
  the OpenAPI test can check, as it checks pagination now.
- **Status:** New.

#### Saved views

A filter, a sort, columns and grouping, personal or shared, laid out as a list, a board (by a status or select
field), a calendar (by a date), a map (by an address or a point) or a timeline (by a range of dates).

- **Needed by:** all six: dispatch boards, pipelines, delivery calendars, territory maps.
- **In Harbinger:** views stored in `search`; the app draws each layout from the object's schema. A view lists records
  from the owner's list operation with the filter, so it's fresh and exactly as permitted; search's projection is for
  text and for queries across objects.
- **Status:** New.

### Automation

#### Events and the bus

Three kinds of event, one envelope (an ID, the type, the workspace, the subjects, the actor, when it happened, the
payload's schema version, the data):

1. **Change events**, for every object, from the platform: `record.created`, `.updated` (with the fields' before and
   after), `.deleted`, `.merged`.
2. **Domain events** an app registers (`crm.deal.won`), with their schema and the scope a subscriber needs.
3. **Tracked events** from outside: what people do on a business's sites and apps ([below](#tracked-events)).

- **Needed by:** all six. It's the spine: history, the timeline, search, workflows, webhooks, reports and sync are all
  consumers.
- **In Harbinger:** each service writes its events to **its own outbox**, in its own schema, in the change's own
  transaction, through a platform package (`internal/outbox`), the way idempotency keys work. A relay publishes them
  to a bus with a cursor per consumer: at least once, in order per subject, in Postgres first. Webhooks is one
  consumer.
- **Status:** the outbox and event catalog Planned ([installable apps](../engineering/apps.md#installable-apps)). The
  apps design's data model puts the outbox in `webhooks`' schema, which no other service can write in its own
  transaction: it has to be each service's own.
- **Hard questions:** when a bus outside Postgres earns its place. Replaying a consumer from the start. Event schemas'
  versions, which subscribers pin as API callers do.

#### Triggers and workflows

**Triggers:** a record created, changed or coming to match a condition; a stage reached; a domain or tracked event; a
schedule, or a date field ("30 days before the agreement ends"); a form submitted; a reply received; a webhook in; a
button on a record. **Steps:** conditions and branches; waits (for a time, until a date, until an event, with a
timeout); create or change records in any object; send a message; notify; make a task; ask for approval; call an
app's action or a URL; an AI step.

- **Needed by:** all six. Journeys are workflows at the scale of every person in an audience.
- **In Harbinger:** the `workflows` service, durable: each run's state in Postgres, timers, retries with idempotency
  keys, each run on the version of the workflow it started with. A workflow acts as a principal of its own, with the
  permissions its owner gave it, and its steps call operations through the edge, as MCP tools do. Runs are metered,
  and concurrency is per plan ([Pricing](pricing.md#where-the-plans-differ)).
- **Status:** Built in part: event and date triggers, conditions, five actions taken as the workflow, runs, retries and loop guards ([what's built](../engineering/workflows.md#whats-built)).
- **On employees' events,** in wave 5 with Employees: joiner, mover and leaver journeys, whose steps run across apps
  and connectors (accounts opened and closed, devices issued, equipment returned).
- **Hard questions:** one engine for both workflows and journeys (recommended below). Loops: a workflow changing the
  record that triggered it. Code steps.

#### Scheduled jobs

Background work and schedules, in the workspace's time zone, shared fairly so one workspace's import doesn't starve
another's.

- **Needed by:** all six.
- **In Harbinger:** a platform package (`internal/jobs`), its queue in each service's own schema.
- **Status:** New.

#### Approvals

Someone signs off before a change or a record moves on: when a rule says so (a discount past 20%, an order past a
limit), by members, roles, teams or a manager, in sequence or together, from the product, email or a phone.

- **Needed by:** the suite (discounts), field service (estimates), operations (purchase orders, invoices, expenses),
  journeys (content before it's sent), placement (time, approved by the organization), the CRM. Every plan includes it ([Pricing](pricing.md)).
- **In Harbinger:** `workflows`; a stage or an action waits on it.
- **Status:** Planned ([approvals](../engineering/approvals.md)).
- **With budgets,** in wave 5: rules by amount, department, category and risk, and budget commitments checked before
  anything is spent. Core, because Purchasing, Access's requests, Help desk's service catalog and Agreements all need
  them.
- **Later, never precluded:** approvals with conditions; delegation scoped to some approvals and limited in time;
  escalation when one waits too long; approvers found by walking up [the organization](#the-organization).

#### Rules, defaults and computed fields

Validation across fields (an end after its start), defaults, formulas, rollups (the sum of a related object's
amounts), options that depend on another field, and locked records (nothing changes in a closed period).

- **Needed by:** all six.
- **In Harbinger:** definitions in `objects`, evaluated by `internal/fields` on the owner's write, in one small,
  side-effect-free expression language, shared with templates and workflows' conditions.
- **Status:** New.
- **Hard questions:** a rollup across services is a projection, so it lags. Formulas that reach into related records.

#### Webhooks, out and in

Out: events delivered to a workspace's endpoints and apps, signed. In: other systems (a payment provider, a message
provider, anything) calling a workspace's own URL, verified and turned into events.

- **Needed by:** all six.
- **Status:** outbound Planned ([installable apps](../engineering/apps.md#installable-apps)); inbound New.

### Communication

#### Notifications to members

What a member needs to know: in the product, by email, by push, as each person prefers, in digests, quiet at night.
Apps register their notification types.

- **Needed by:** all six.
- **In Harbinger:** a new `notifications` service, sending email through identity, which keeps the addresses. Notification email is metered;
  account email never is ([Pricing](pricing.md#the-free-allowance)).
- **Status:** account email Built; notifications Planned ([notifications](../engineering/notifications.md)).

#### Messaging channels

Talking with people outside: email, SMS, push and in-app messages in a business's own apps, chat apps, later voice
and post. One model: a **channel**; a **sender** (a verified domain and address, a number, an app); a **message** to an
endpoint, from a sender, rendered from a template, about a subject, for a **purpose**; its **delivery** (sent,
delivered, opened, clicked, bounced, complained, failed) from the provider; and **replies**, threaded into a
conversation on the record.

- **Needed by:** the suite (campaigns, sequences), field service (reminders, "on the way", invoices), the CRM (email
  from the record), journeys (everything), operations (documents to customers and suppliers), placement (outreach to
  its pool by email and text, interview reminders, replies threaded on the person).
- **In Harbinger:** a new `messaging` service. Providers are adapters behind it (Resend for email, which we run on;
  SMS later, at pass-through rates), each [swappable both ways](#replace-or-integrate). **Every app, workflow and agent sends through it**, never to a provider.
- **Status:** email and SMS Built ([messaging](../engineering/messaging.md)): senders, templates, the log, delivery
  receipts, inbound STOP, START and HELP. Inbound email, push and the other channels New.
- **Hard questions:** a workspace's sending reputation (its own verified domain, shared or dedicated sending), and
  stopping one workspace's spam from harming everyone's. Inbound abuse: mail sent to a workspace's addresses to flood,
  phish or carry malware into it. Throughput at journeys' volume.

**Email in Inbox comes at three levels, each optional.** A workspace takes as many as it wants, and none is needed to
send through `messaging`.

| Level                                 | What it is                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | When                       |
| ------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------- |
| 1. Members' own mailboxes             | Members connect the mailboxes and calendars they already have, by OAuth: two-way sync with push, sending as themselves, threading, and messages matched to contacts.                                                                                                                                                                                                                                                                                                                           | Wave 1                     |
| 2. Mail at the workspace's own domain | Harbinger receives mail for a [verified domain](../engineering/single-sign-on.md#verified-domains): a subdomain, addresses forwarded to it, or the whole domain by MX. Inbound arrives through the email provider's inbound webhooks, filtered for spam and malware and checked by SPF, DKIM and DMARC; outbound is DKIM-signed and aligned for DMARC. Shared addresses and each member's own, read in Harbinger's web and phone apps, so a small business needs no separate mailbox provider. | Waves 1 and 2              |
| 3. A full mailbox host                | Mailboxes any mail client reads, by IMAP or JMAP, with storage and search at a mailbox's scale, migration of old mail, and legal hold. Built only if level 2's users keep asking for it; and since Harbinger Cloud runs only what's in this repository, it would ship as open source like everything else.                                                                                                                                                                                     | After launch, decided then |

#### Templates

One template language for messages, documents, notifications and portal pages: fields from the record and its related
records, conditions, repeated lines, variants by language, a preview with a real record, versions.

- **Needed by:** all six.
- **In Harbinger:** rendering in a platform package (`internal/template`), so the syntax is one everywhere; message
  templates kept by `messaging`, document templates by `documents`.
- **Status:** New. `internal/mail` composes our own emails from one fixed template.
- **Hard questions:** rendering runs no code and shows nothing the sender couldn't see. Email markup that every mail
  client draws.

#### Consent and subscription preferences

What each endpoint has agreed to receive: per purpose (service messages, and the marketing topics a workspace defines)
and per channel, with how it was given (a form, an import, the portal, a reply), when, its proof, and double opt-in
where asked. An unsubscribe link and one-click header (RFC 8058) on marketing email, STOP and START for SMS, a
preference center on the portal, and suppression lists (bounces, complaints, by hand).

- **Needed by:** journeys and the suite above all; placement's outreach to its pool; field service's texts; the CRM;
  operations rarely.
- **In Harbinger:** `messaging`, checked at send time, every send, by the
  [contact gate](#the-capabilities-that-carry-it); kept in the [consent ledger](#the-capabilities-that-carry-it), per
  seller, with its evidence. A message without a purpose is refused. Changes are events (`consent.changed`), so a
  workflow can react. Where rules differ by place, the strictest applies everywhere
  ([compliance by default](#jurisdiction-rules-as-data)).
- **Status:** the ledger, suppression, STOP and START, one-click unsubscribe Built
  ([messaging](../engineering/messaging.md)); marketing topics and the portal's preference center New.
- **Hard questions:** consent belongs to the endpoint, since laws attach to the address or number; a person's
  preferences are their endpoints' together. Marketing sent as if it were a service message.

#### Frequency caps and quiet hours

No more than so many marketing messages to one person, per channel, per window, from every sender together; none
during the recipient's quiet hours; service messages exempt.

- **Needed by:** journeys, the suite, placement (the same person reached about many openings).
- **In Harbinger:** `messaging`, at send time, with counters per endpoint the way the rate limiter counts. A capped
  message is held, never dropped, and is an event, so a journey can branch on it. The defaults (8 a.m. to 8 p.m., 3
  marketing attempts per 24 hours) are [on until a workspace tightens them](#on-by-default).
- **Status:** quiet hours, attempts and a workspace's rate Built, held and never dropped
  ([messaging](../engineering/messaging.md)); caps per channel set by a workspace New.

### Audiences

#### Lists and segments

Static lists, and segments that keep themselves up to date from a condition in the filter language, with events when
a record enters or leaves (`segment.entered`, `segment.exited`).

- **Needed by:** the suite, journeys and the CRM; field service (customers due for service); operations (customers
  owed reminders); placement (pools: who's available, with a skill, near a place).
- **In Harbinger:** `search`: a segment is a view whose membership is tracked.
- **Status:** New.

#### Profiles, duplicates and merging

A profile is what's known about a person: their record, their identifiers (addresses, numbers, external IDs, anonymous
IDs from devices and browsers), computed traits, events, consent and segments. Records that turn out to be one are
merged.

- **Needed by:** journeys (central), the suite (an anonymous visitor becomes a known lead), placement (the same person
  arriving from a form, an import and another system), the CRM and operations (duplicates).
- **In Harbinger:** the core owns **merging** for any object: the owner merges and emits `record.merged` with the
  survivor, and every service re-points its references. Duplicate rules (match on normalized fields) are definitions
  in `objects`. The person profile, with its graph of identifiers, is the parties foundation app's.
- **Status:** New.
- **Hard questions:** undoing a merge. Never merging on weak evidence.

#### Tracked events

What people do on a business's sites and apps: a page viewed, an app opened, an item added. Many, append-only, not
state. An ingestion API with per-workspace write keys (public, write-only, rate-limited), small SDKs, a plan of the
events a workspace expects, checked on the way in.

- **Needed by:** journeys (central), the suite (site activity and scoring); others for product use.
- **In Harbinger:** a new `tracking` service, storing by time, linking events to profiles, and feeding the bus,
  segments, workflows and reports. It's the core's, not journeys', because workflows, segments, reports and metering
  must treat it like every other event.
- **Status:** New.
- **Hard questions:** storage at volume (Postgres partitioned by time first, a column store later). How real-time a
  trigger must be (seconds). Consent to tracking before anything is stored.

#### Experiments

A/B and multivariate tests and holdouts: assignment by a hash of the subject and the experiment, exposures as events,
goals as conditions, results with their uncertainty.

- **Needed by:** journeys, the suite.
- **In Harbinger:** `workflows`, as a primitive any step, message or portal page can use.
- **Status:** New.

### Time and place

#### Time zones, dates and recurrence

Instants in UTC, as every response has them; a date is a date, with no zone. A recurring thing keeps its local time,
its IANA zone and its rule (RFC 5545), so 9 o'clock stays 9 o'clock across a clock change. Zones come from the record
(a location), the member, or the workspace, in that order.

- **Needed by:** all six: recurring visits, recurring billing, recurring tasks, schedules, weekly time, interviews
  across zones, sending in the recipient's morning.
- **In Harbinger:** a `recurrence` field type and a platform package that expands rules, with exceptions.
- **Status:** Planned ([Time, place and money](../engineering/time-place-money.md#time)), changing one occurrence or
  every one from here on included.

#### Calendars, availability and scheduling

Working hours, holidays and time off; **resources** (members, equipment, rooms, vehicles); bookings that hold a
resource's time; finding open slots against constraints (skills, territory, duration, travel); public booking pages;
members' own calendars synced both ways.

- **Needed by:** field service (its heart), the suite and the CRM (booking meetings), placement (interviews, against
  members' calendars and the organization's), operations (capacity, deliveries), journeys (when to send).
- **In Harbinger:** the core keeps business hours and availability, in `places`
  ([working calendars](../engineering/time-place-money.md#working-calendars)); a scheduling foundation app owns
  resources, bookings and finding slots, specified as wide as
  [capacity and multi-resource booking](#capacity-and-multi-resource-booking) needs; dispatch boards are field
  service's.
- **Business calendars per place,** the core's: each unit of [the organization](#the-organization), location or
  service area keeps its own calendar, layered over the workspace's: its hours, regular closures (closed Sundays),
  holidays, one-off closures and make-up days. Resources and service areas inherit the calendars of the places they
  belong to, and anything can override what it inherits. Slot-finding, routing and reminders read the layered
  result. Holidays and closures can come from the [shared calendars](#shared-calendars).
- **Status:** New.
- **Hard questions:** double-booking under a race, refused by an exclusion constraint on time ranges in the owner's
  table. Slot-finding with travel time. An urgent job slotted into a day whose arrival windows are already promised:
  what moves, and who's told. Multi-day jobs held by a crew: one booking across several days and several people, some
  of them only part of the way.

**One model, used four ways.** Scheduling is one model in the core and its foundation app, and a business climbs it
as it grows, with the same records all the way through:

| Level                        | What it adds                                                                                      | Where it lives                                                                                                                                    |
| ---------------------------- | ------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1. Booking page              | Event types, a public page, calendar sync, round-robin, reminders                                 | Scheduling's default                                                                                                                              |
| 2. Appointments and capacity | Multi-resource, seats, stays, deposits, no-show rules, waitlists                                  | Scheduling configured, the bundles ([capacity and multi-resource booking](#capacity-and-multi-resource-booking))                                  |
| 3. Dispatch                  | Jobs at an address, arrival windows, travel-aware slots, skills and territory, the dispatch board | Field service                                                                                                                                     |
| 4. Route planning            | Many stops, vehicle capacity, time windows, re-planning during the day                            | [Routing](#routing), Harbinger's own routing engine, used by Field service, or on its own beside another field-service system through a connector |

What sets it apart:

- **One record from booking to bill.** The booking someone makes on a page is the same record the dispatcher moves,
  the route orders, the technician checks into and the invoice bills.
- **Grow without switching.** A business goes from level 1 to level 4 without changing tools or losing history.
- **Simple by default.** A booking type picks its shape, and a business that only takes meetings never sees resources
  or routes.
- **No per-seat pricing**, at any level ([Pricing](pricing.md)).
- **Agents book over MCP** under the same rules as people: availability, eligibility, deposits and consent.

**Levels 3 and 4 are first-class.** Field service is one of the first products made excellent
([Sequencing](#sequencing)), and the businesses it's built for run on dispatch and routes, so the model specifies
them from the start:

- **Arrival windows** are their own kind of time: a promise to arrive between two times, kept apart from the slot the
  work takes, so a booking can hold "between 8 and 12" while the route places it at 9:40.
- **Urgent, same-day work** is slotted in as it arrives, matched by skill, territory and who's nearest, against the
  windows already promised.
- **Recurring visits to the same stops**: a series on a customer's place, monthly or quarterly, made from an
  agreement's recurrence, each visit its own booking, kept on the same day and route where it can be.
- **Density by territory and day:** each territory's days planned so the stops on a route sit close together, and a
  new or moved visit offered first on the days a route already passes nearby.
- **Travel time from a provider**, through a provider adapter in the core beside geocoding, cached and metered, so
  slot-finding and the dispatch board see real driving time.
- **Multi-day jobs and crews**: a job that runs over days, held by several people and the equipment they bring
  (the hard question above).

#### Shared calendars

A business's own calendars, beside its members': three optional levels, as [email in Inbox](#messaging-channels) has,
each [swappable both ways](#replace-or-integrate).

| Level                                   | What it is                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | When                     |
| --------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------ |
| 1. Members' own calendars synced        | Both ways, their free/busy feeding availability. Built: [calendar sync](../engineering/connectors.md#calendar-sync), with a test calendar to try it.                                                                                                                                                                                                                                                                                                                                                                                                 | Wave 1                   |
| 2. Harbinger's own calendars            | A core object: personal, team, company-wide and resource calendars (rooms, vehicles, equipment), each shared with people, teams or the whole workspace, to see free/busy only, see details, or edit. They hold events that aren't bookings: holidays and closures (which feed the [calendars per place](#calendars-availability-and-scheduling)), time off from Employees on the team's calendar, company events, on-call and coverage rotations, deadlines. Events carry attendees, recurrence (RFC 5545 rules), time zones, reminders and replies. | Waves 1 and 2            |
| 3. A calendar server any client can use | Reading and writing by CalDAV, from any calendar app, open source like everything Cloud runs.                                                                                                                                                                                                                                                                                                                                                                                                                                                        | Later, and only if asked |

- **Needed by:** all six: holidays, time off and rotations shape every schedule; team and company events everywhere.
- **In Harbinger:** the core's, with a calendar view, since what they hold crosses apps; Scheduling reads every
  calendar's free/busy, so a company holiday, someone's time off or a rotation blocks availability without being
  entered twice. Events go out as subscribable iCalendar feeds and are pushed into members' synced calendars, so they
  show in whatever calendar app people already use. Agents read and create events over MCP under the same
  permissions as people.
- **Status:** members' calendars synced Planned (wave 1, with the Inbox); the rest New.
- **Hard questions:** an event edited both in Harbinger and in a member's synced calendar. Rotations that swap.

#### Time entries

Time worked by someone, against any record (a placement, a project, a visit, a ticket): the day, how long, what
kind, billable or not, at a **pay rate** and a **bill rate**. Entered by a timer, by hand, or on the portal; gathered
into sheets by week, submitted and approved; then invoiced, and paid to whoever worked it.

- **Needed by:** placement (people placed enter time on the portal, the organization approves it, it's invoiced at the
  bill rate and paid at the pay rate), field service (labor on a visit, billed), operations (labor costed onto work),
  the suite and the CRM (hours on an account or a case, for businesses that sell their time).
- **In Harbinger:** a **time** foundation app, not the core: entries, sheets and rate cards. Rates come from the
  record worked on (a placement carries its own), the person or the kind of work, and are stamped on each entry, so
  changing a rate never rewrites approved time. Approval is the core's; approved, billable entries go to invoicing
  and payments through its client as lines, hours at the bill rate. Pay goes out by export or through a connector to
  a payroll system. The pay rate and the margin are restricted fields. The core gives it the `duration` field type,
  money and rates, approvals and subjects.
- **Status:** New.
- **Hard questions:** overtime and premium rules differ by place, so they're a workspace's policy, as consent's rules
  are. Rounding. An entry is a local date and a duration, so a shift past midnight is still one day's work. Correcting
  time already invoiced: a credit and a new line, never an edit. Who may enter time: members, and external accounts on
  the portal for the records granted to them.

#### Addresses, geography and maps

An address type (structured, in each country's format), checked and geocoded; points; areas (territories, service
areas); queries within a distance, within an area, nearest; the map view.

- **Needed by:** field service (central), operations (warehouses, delivery), the suite and the CRM (territories),
  journeys (audiences by place), placement (openings within reach of the people who'd fill them).
- **In Harbinger:** the types in `internal/fields`, with a spatial index in Postgres; geocoding through a provider
  adapter in the core, cached and metered, [swappable both ways](#replace-or-integrate).
- **Status:** Planned ([places](../engineering/time-place-money.md#places)), with every point keeping what its
  provider's license allows.

**Disruptions.** An event that hits an area for a period: severe weather, a natural disaster, an outage, a road
closed. It's declared by hand, or arrives from a weather or alerts provider through an adapter,
[swappable both ways](#replace-or-integrate). Declaring one:

- finds every booking, visit and route in the area and the period;
- proposes rescheduling under each place's policy (its make-up days, priority, keeping each customer's day), for
  someone to accept;
- tells the customers affected through [messaging](#messaging-channels), under their consent and contact rules;
- records each of these in the history of every record it touched.

**Place rules and notice obligations.** Rules attached to a place, an area or a customer's property, which
scheduling, [routing](#routing) and the app on the phone check before acting:

- registries that require notice before work near someone (a registry of sensitive people, with a radius and a notice
  window);
- sensitive sites nearby, such as schools or care facilities;
- access windows and gate codes;
- quiet hours;
- do-not-visit and do-not-knock lists;
- restrictions a customer sets ("pets inside", "no interior work").

A rule either blocks an action or requires a step before it, such as sending the notice, and the step is recorded on
the record. Registries are imported as datasets and kept current by scheduled refreshes.

Both are the core's, since every business that works at places meets them: as [effective-dated](#effective-dating)
records on places and areas, checked by the one [expression language](#one-filter-and-expression-language), with
disruptions and rules alike in the history of what they changed. Status: Planned
([calendars per place, disruptions and place rules](../engineering/time-place-money.md#calendars-per-place-disruptions-and-place-rules)).

#### Routing

Ordering and assigning stops for people on the road, with time windows, skills and capacities: level 4 of
[scheduling's ladder](#calendars-availability-and-scheduling). It's a **routing engine of Harbinger's own**, one of
the first things made excellent, beside field service. **Not the core's**: one archetype needs it, and a solver
isn't neutral. It's **Routing**, a first-party app ([Core and apps](core-and-apps.md#service)), which Field service
uses and a business can use on its own.

- **A provider contract.** Route planning is a provider contract in the core, and Harbinger's engine is one provider
  on it; an outside route planner plugs into the same contract, and Field service keeps everything else (the dispatch
  board, "on the way" updates, history, reporting), [swappable both ways](#replace-or-integrate).
- **The stack.**
  - **Our own problem model, in Go:** stops, visits, technicians, vehicles, windows and the office's policy, so no
    solver's model leaks into the product.
  - **Weekday and territory planning is native:** periodic routing (which visits go on which day of the week, in which
    territory, across a whole cycle), which no open-source engine solves.
  - **An embedded open-source solver,** [VROOM](https://github.com/VROOM-Project/vroom) (BSD-2), runs as a sidecar
    for each day's solve and the re-plans during it.
  - **Travel times from a self-hosted engine** on OpenStreetMap's data, [Valhalla](https://github.com/valhalla/valhalla)
    (MIT) or [OSRM](https://github.com/Project-OSRM/osrm-backend) (BSD-2), through the core's provider adapter beside
    geocoding, cached.
  - **Commercial travel-time services and other solvers** are optional adapters on the same contracts.
- **Policy by office.** Each office (a unit of [the organization](#the-organization), or a location) sets its own
  rules for how routing works there:
  - its territories, and the days of the week each one is serviced;
  - how much density matters against each customer's time windows;
  - technicians' skills and licenses ([requirements and eligibility](#requirements-and-eligibility));
  - where each technician starts and ends the day;
  - shift limits: lunch, overtime and the most stops in a day;
  - how evenly work is balanced across technicians;
  - stickiness: whether recurring visits keep their day and their technician;
  - a freeze horizon, inside which the plan no longer moves, and how far the day is re-planned as it runs.
- **Nothing silently dropped.** Work the plan can't place goes back to the pool with the reason it couldn't be placed.
- **What-if before publishing.** A change of policy or territory is previewed as a plan, with its difference from
  the current one, before it's published.
- **On its own, beside another field-service system.** A business that keeps another field-service system can use
  Harbinger as its routing engine: a connector pulls the stops, visits and technicians from that system, Routing plans
  the routes, and the connector writes the routes, the assignments and the dates back. The connector is built on
  [the connector framework](#connections-and-sync) and ships what [replace or integrate](#replace-or-integrate) asks:
  sync of the stops, visits and routes, events both ways by webhooks, and sign-in through Harbinger where the other
  system supports it. It's "ours, used alone", from
  [swappable both ways](#replace-or-integrate), metered per stop planned a month, with re-plans free and no fee per
  vehicle ([Pricing](pricing.md#platform-rates)).
- **Status:** New.
- **Hard questions:** how fast a re-plan must answer during the day, at a large office's size. Which changes a re-plan
  may make to visits already confirmed to customers. What the other system owns when both edit a visit's date.

### Money and quantities

An amount is an integer in its currency's minor units and an ISO 4217 currency, never a float. A workspace has a base currency,
and exchange rates by date for reporting across currencies. Quantities carry units (each, hour, kilogram) and
conversions (a case of 12). A **rate** is an amount per unit (per hour, per mile), so a quantity at a rate is a
line's amount. **Tax** is a hook: given lines, addresses and items' tax codes, it answers each line's
taxes, from a rate table by default or from an app. **Payments** are a contract: payment methods held at the
provider, never card data here, charges, refunds and payouts, and the provider's webhooks in.

- **Needed by:** all six: quotes, invoices, orders, the value of a deal, revenue a journey brought in, the pay and
  bill rates of a placement and the margin between them.
- **In Harbinger:** the types in `internal/fields`; exchange rates in the core; tax and payment providers as connector
  kinds the core defines, so an app can provide one and any app can call it, each
  [swappable both ways](#replace-or-integrate). Invoices, payments and the ledger are
  the invoicing and payments foundation app's. Harbinger Cloud's own billing
  ([Billing](../engineering/go-live.md#billing)) is a different thing.
- **Status:** Planned ([money](../engineering/time-place-money.md#money)): amounts, rounding, exchange rates, tax
  and the entity on every money record.
- **Hard questions:** keeping card data out of every path, the portal's included.
- **Entities:** every record holding money names its [entity](#the-organization), from the first one stored.

#### Checkout

One cart for whatever any app sells. Apps register **sellable line types** (a catalog item, a booking's hold, a seat in
a class, a ticket, a registration, a pass or membership, a gift card, a donation, a deposit), each saying how it's
priced, held and fulfilled. Checkout takes lines of any type together; works out tax through the tax hook, discounts,
stored value redeemed ([stored value and entitlements](#stored-value-and-entitlements)), deposits and holds; takes
payment through the payment contract; and hands off to Orders and Invoicing, each line back to the app it came from.

- **Needed by:** every archetype that takes money when a customer chooses: bookings, classes, events, a shop, giving.
- **In Harbinger:** a foundation app, or part of Invoicing (its design settles which). Agents check out on it too,
  through both open agentic-commerce protocols, and the business stays the seller of record.
- **Status:** New; a first version in wave 2.
- **Hard questions:** a hold that expires mid-checkout. A cart whose lines need different deposits or policies.

### Forms and the portal

#### Public forms

A form maps what someone enters to an object's fields (or several objects': a person and their request), checked by
the field definitions, with consent boxes that record consent and its proof, uploads, conditional questions, hidden
fields (where they came from), and protection from spam. Embedded on a business's site or hosted.

- **Needed by:** the suite (leads), field service (requests and bookings), the CRM, journeys (sign-ups), operations
  (supplier onboarding), placement (applying for an opening, with documents).
- **In Harbinger:** `portal`, which serves everything public. A submission becomes records through their owners'
  operations, as the form's principal, and a `form.submitted` event.
- **Status:** Planned ([forms, the portal and documents](../engineering/forms-portal-documents.md#public-forms)).

#### The customer portal

A workspace's own site for its customers and partners: sign in, see their records, pay, sign, book, change their
preferences, ask for something. Branded, at the workspace's own domain.

- **Needed by:** field service, the suite and the CRM, journeys (preferences), operations (suppliers), placement (a
  portal for the people, another for the organizations).
- **In Harbinger:** `portal` provides the shell, grants for external accounts, the domain and extension points (`portal.*`);
  apps add the pages. Served on its own domain, never ours, as user content is.
- **Status:** Planned ([the portal](../engineering/forms-portal-documents.md#the-portal)).
- **Hard questions:** custom domains and their certificates. The portal's Content-Security-Policy with apps' pages.

### Documents

Documents made from templates (quotes, estimates, invoices, agreements, work orders, purchase orders, delivery notes)
as PDFs, kept as files on the record, versioned, sent by messaging, shown on the portal, and **signed**: who, when, how
they proved it, and the document's hash.

- **Needed by:** the suite (quotes, contracts), field service (estimates, agreements, invoices, signed on a phone), the
  CRM, operations, placement (agreements with organizations and with the people placed).
- **In Harbinger:** `documents`, a new service, with `internal/template`, its bytes in `files`. Signing is core and Harbinger's own: a business needs no
  separate signing tool. One that keeps its own has a connector to it, under
  [replace or integrate](#replace-or-integrate), and the signed document comes back to the record either way.
- **Pricing:** signing works on every plan, Free included. Each month brings 25 envelopes, an envelope being one
  document sent for signature however many sign it; past that, envelopes are metered at
  [$0.50 each](pricing.md#platform-rates) on pay as you go, and on Free sending pauses at the ceiling while documents
  already signed stay readable and exportable. No per-seat fee: every signer, the audit trail, templates and the API
  are included.
- **Status:** Planned ([documents](../engineering/forms-portal-documents.md#documents-from-templates) and [signatures](../engineering/forms-portal-documents.md#electronic-signatures)).
- **Hard questions:** how PDFs are drawn (fidelity against what it costs to run). What a signature proves, place by
  place.

### Data in and out

#### Import and export

Import a spreadsheet into any object: map columns (and keep the mapping), convert by field type, match on a unique
field or external ID (create, update or skip), try it first with a report of every error, bring related records in
together, undo it. Export any view, or a whole workspace (records, files, definitions) in open formats. Export and
switching to another provider are always free and self-serve ([our promises](pricing.md#our-promises)), as the EU
Data Act asks.

- **Needed by:** all six: nobody starts on Harbinger with nothing.
- **In Harbinger:** `records` runs imports and exports as jobs; each object's owner answers a bulk upsert and a paged
  export, a contract every object keeps.
- **Migration importers**, for a business moving off another system whole: a **crosswalk** from that system's
  records and codes to ours, kept and reused; **dry runs** that report every change before any is made; **side
  effects suppressed** while importing (no reminders, invoices or workflows fired by history coming in); and **cutover
  in cohorts** (an office, a territory, a set of customers at a time), so both systems run side by side until the last
  cohort moves. Field service's first patterns need them in wave 3.
- **Status:** workspace export and its import, with a dry run, idempotent rows and undo, Built ([import and export](../engineering/import-and-export.md)); spreadsheet imports into objects and importers from other systems New.

#### Connections and sync

Two-way sync with other systems (accounting, calendars, mailboxes, shops, ad platforms, the places openings are
published, the systems large organizations manage their suppliers in): external IDs, a mapping,
cursors, a rule for conflicts, a log of each run, and the credentials for each connection.

- **Needed by:** all six; placement posts its openings out and takes others in, the larger organizations' through
  the systems they manage suppliers in.
- **In Harbinger:** the core keeps the framework (external IDs, sync state, inbound webhooks, a one-click importer,
  and a vault for a workspace's credentials to other systems, encrypted); connectors are
  apps, each shipping what [replace or integrate](#replace-or-integrate) asks. The sync and the importer
  come in wave 1, with the mailbox sync and importers built on them, before wave 3's field operations. Where a
  workspace signs in to a connected tool through Harbinger (an optional capability, in wave 2;
  [single sign-on and SCIM](#single-sign-on-and-scim)), the connector offers it if the tool supports it, and no
  connector waits on it. **Sign-in events reach apps:** when Harbinger is the identity provider, the issuer records each person's last sign-in to each connected tool and exposes it to apps and reports,
  which drives finding the software a business uses, reclaiming unused seats, and access reviews, at no cost. Connector kinds include bulk
  files over SFTP, for systems that exchange nothing else. We don't build an integration platform: our triggers and
  actions are published into the common ones, on
  [the API's conventions for them](../engineering/architecture.md#integration-platforms).
- **Status:** New.
- **Hard questions:** how the vault encrypts (a key per workspace). Others' rate limits.

#### Replace or integrate

How [the north star](positioning.md#the-north-star) decides what Harbinger does itself and what it hands to a tool a
business already uses:

- **Native wherever work touches the business's customers, its money, its schedule or its records.** Those are what a
  business runs on, so Harbinger does them itself, whole: no business should need another tool for them.
- **Integrated for engineering and craft:** the tools people write code, design or make things in. Harbinger
  connects to them, never rebuilds them.
- **Every connector ships four things:**
  1. **Sync** of what both sides keep, through [the framework](#connections-and-sync).
  2. **Events both ways,** by [webhooks](#webhooks-out-and-in): the tool's changes become Harbinger's events, and
     Harbinger's reach the tool.
  3. **A one-click importer** of the tool's data, so leaving the tool is easy, and keeping it costs nothing.
  4. **A test,** as [every connection](../engineering/architecture.md#every-connection-can-be-tested) has: a Test
     action answered step by step with what to fix, its recent activity, and when it last worked.
- **Sign-in through Harbinger, where the tool supports it.** A connector offers signing in to the tool through the
  workspace's [own issuer](../engineering/single-sign-on.md#a-workspaces-own-issuer), with SCIM out, when the
  workspace has chosen Harbinger as its identity provider ([single sign-on and SCIM](#single-sign-on-and-scim)). It's
  offered, never required, and never gates a connector.
- **Two-way sync only where both sides edit the same object,** a contact or a calendar's event. Anywhere else, a
  record links out to the tool, with a preview in Harbinger.
- **Native when it can be immaculate.** Native is where those areas end up, not where each starts: Harbinger ships
  its own only when it can be exceptional, and a connector serves the business until then
  ([integrate first](positioning.md#integrate-first-build-when-it-can-be-immaculate)).
- **Nothing is required.** Every capability is optional, a native one as much as a connector, and a business that
  keeps its tool loses nothing by it.

Signing is one example: native, since it touches the business's records and money, with
[connectors](#documents) for businesses that keep their signing provider.

**Swappable both ways.** Wherever there's a real market of outside providers for a capability (routing, signing,
payments, tax, email, the calendar, text messages, geocoding and travel times, AI models), Harbinger keeps it open in
both directions:

1. **Ours, used alone.** A business that runs everything else elsewhere can use Harbinger's own version of the
   capability by itself, through a connector: Harbinger's [routing engine](#routing) planning the routes for a
   business that runs another field-service system, and writing them back.
2. **Theirs, inside ours.** A business can plug an outside provider into a capability and keep everything else
   Harbinger does: an outside route planner ordering the stops while Harbinger's field service does the rest.

How it's built: the capability is a **provider contract** in the core. Harbinger's own implementation is one provider
on it, and outside providers plug into the same contract. Using an outside provider never pares the rest of the
product down to the lowest common denominator:

- **Everything that doesn't truly depend on our implementation keeps working**: with outside routes, the dispatch
  board, the customer's "on the way" updates, history and reporting all work as they do with ours.
- **What does depend on it degrades gracefully**, with a clear explanation where it shows, and is never silently
  removed.
- **The contract is rich enough** for a good outside provider to supply what our own does.

The provider contracts the core already has follow it: [payments and tax](#money-and-quantities),
[email and text messages](#messaging-channels), and [geocoding](#addresses-geography-and-maps).

- **Needed by:** all six.
- **Status:** New. What it needs before wave 3: the framework's sync and importer
  ([above](#connections-and-sync)), and Knowledge as a workspace's own docs (a knowledge base, procedures, pages on
  the portal; [Core and apps](core-and-apps.md#service)), so its records never live in a separate wiki.
- **What's decided:** sign-in to a connected tool through Harbinger is optional and never a connector's
  prerequisite. Where a workspace wants it, it's the core's, not Access's: the workspace's issuer, its keys, an OpenID
  Connect and SAML provider and SCIM out, in wave 2, with no wave-1 connector waiting on it.
  [Access](../engineering/single-sign-on.md#the-identity-provider-for-connected-tools), in wave 5, governs who gets
  which tool, for workspaces that use it.

### Reporting

Numbers over any object (count, sum, average, grouped, over time), reports, dashboards (personal and shared), goals,
reports by email on a schedule, and numbers across apps (revenue by the campaign that brought it).

- **Needed by:** all six; placement measures how fast openings fill, from the time each submission spends in each
  stage.
- **In Harbinger:** in two steps. First, each object's list operation also answers aggregates with the filter
  language: fresh and exactly as permitted, one object at a time. Then a new `reporting` service with an analytics
  store fed by change and tracked events, for questions across apps. Dashboards, Reports and Analytics on the
  product page are its surfaces.
- **Status:** Planned ([Reporting](../engineering/reporting.md)).
- **Hard questions:** a sum over records the person can't each see. How fresh the store is, and its engine.
- **Decided:** metrics are governed definitions, versioned configuration like any other, so a number means one thing
  everywhere it's shown; analytics embed in the portal, for a business's customers; every number keeps the
  permissions of the records under it, row by row. Syncing to a business's own data warehouse is a connector. Planning
  and budgeting are left to partners, or a later app on Accounting.

### Integrations and extensibility

| Capability                                                            | Status                                                                                                              |
| --------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| The API: documented operations, versions, idempotency, ETags, cursors | Built ([requests](../engineering/architecture.md#requests))                                                         |
| The MCP server, its tools the operations                              | Built ([the MCP server](../engineering/apps.md#the-mcp-server))                                                     |
| OAuth apps acting as a person                                         | Mostly built: phase 1 of [Apps, authorization and MCP](../engineering/apps.md), its settings surfaces still to come |
| Installable apps, the event catalog, signed webhooks                  | Planned, phase 2                                                                                                    |
| Hosted UI extensions, app registries, tools an app adds               | Planned, phase 3                                                                                                    |
| Custom actions: an app's tool as a workflow step or a record's button | Planned as app tools; New as workflow steps                                                                         |
| Configured apps, installed as packages of definitions                 | New: the manifest gains a section, so `manifest_version` 2                                                          |
| A business's own code, run in a sandbox as a workflow step            | New, and late                                                                                                       |

- **Needed by:** all six. No platform covers every business; what it can't do, someone must be able to build.
- **Hard questions:** what runs a business's own code, and how it's kept apart.

### AI

Agents work in Harbinger as principals with permissions, never more than the person or the installation they act
for ([what a token may do](../engineering/apps.md#what-a-token-may-do)): through MCP, or as assistants in the product.
Every change an agent makes is in the record's history as the agent, for the person. A workspace's policy says which
tools an agent may use without asking, and the rest wait for an approval. Retrieval for agents goes through search, by
words and [by meaning](#search-by-meaning-and-matching), filtered by permission. Workflows get AI steps (classify, extract, summarize, draft). AI is metered as pass-through
([Pricing](pricing.md#pass-through-rates)); self-hosted installations bring their own keys
([Positioning](positioning.md#open-source-as-a-fact)).

The first assistant in the product is **Ask** ([the assistant](../engineering/assistant.md)): a side panel on every
workspace page, opened from the command palette too, that helps each person get set up by their role (owners and admins the
workspace, members their own account) and runs the interview a new workspace starts with. It acts as the person, from
a small, explicit set of tools, and every change it would make waits for the person to confirm it in the panel. Its
conversations are the person's own. A workspace's owners can turn it off, and then nothing of the workspace goes to a
model provider. Setup and help conversations are free on every plan, never metered
([Pricing](pricing.md#the-free-allowance)).

- **Needed by:** all six; placement's matching and its reading of documents run on it.
- **In Harbinger:** the MCP server (Built); the `ai` service for models, conversations, metering and the workspace's
  policy, behind a provider seam (Anthropic's models first, an installation's own key); embeddings next. An agent
  that talks with people says it's AI, and each automated decision is recorded for review
  ([AI disclosure and the decision log](#the-capabilities-that-carry-it)).
- **Status:** MCP Built; the `ai` service, its policy, the assistant's panel and the onboarding interview Built ([the assistant](../engineering/assistant.md)); the rest New.
- **Hard questions:** text in a record is data, never instructions, and tool calls stay inside scopes and approvals
  whatever a prompt says. An agent's own identity (an installation's bot, an OAuth app, or a kind of its own). A
  workspace choosing its providers. What leaves for a model provider, and where it's processed.

### Audit and compliance

| Capability                                                                         | Status                                                                                                                                                                                                                                                    |
| ---------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The security log: access, grants, membership                                       | Built ([the security log](../engineering/apps.md#the-security-log))                                                                                                                                                                                       |
| The record audit trail: every change, field by field                               | New ([history and versions](#history-and-versions))                                                                                                                                                                                                       |
| Retention per object (delete or anonymize after a time), and legal hold            | Retention's policies and legal hold Built ([retention and legal hold](../engineering/compliance.md#retention-and-legal-hold)); retention per object and anonymizing, wave 1; audit history past 90 days is metered ([Pricing](pricing.md#platform-rates)) |
| Requests about a person's data: find, export, erase or anonymize, across every app | New, wave 1 ([privacy requests](#the-capabilities-that-carry-it))                                                                                                                                                                                         |
| Purging a deleted workspace from every service                                     | Planned ([workspace settings](../engineering/workspaces.md#workspace-settings))                                                                                                                                                                           |
| Data residency: a workspace's data in a region                                     | Planned as cells ([tenancy](../engineering/architecture.md#tenancy)); sold as Retention                                                                                                                                                                   |
| Backups and point-in-time restore by plan                                          | Planned ([Billing](../engineering/go-live.md#billing))                                                                                                                                                                                                    |
| Support access: just in time, approved by the customer, every read logged          | Planned ([viewing a workspace](../engineering/operators.md#viewing-a-workspace))                                                                                                                                                                          |
| The security log streamed to a business's own security monitoring                  | New, wave 5                                                                                                                                                                                                                                               |

- **Needed by:** all six; operations and field service carry the most rules, and placement the most personal data: a
  large pool of people, each of whom may ask to be erased or be kept only so long.
- **In Harbinger:** each object marks its personal-data fields (the sensitive flag). A request about a person goes out
  as an event, and every service holding personal data handles it and confirms; the request is done when all have.
- **Hard questions:** erasure against the duty to keep invoices (anonymize the person, keep the money). Erasure and
  backups (it expires with the backup window). Global services, identity's included, beside regional data.

**Regulated records.** A record type of the core's for what a business must keep and report to a regulator: the
materials a technician applied, regulated materials added to or recovered from equipment, an inspection's findings. One type serves them all:

- **Append-only**: a correction is an amendment that points at what it corrects, never an edit.
- **Snapshots at the time:** the license, the product's label and the like are copied into the record as they stood
  when it was made, so a later change to either never rewrites it.
- **Two clocks:** the device's time, when the work was done (offline included), and the server's, when it arrived.
- **Filings reproducible:** a report to a regulator is generated from the records as of a date, can be generated
  again identically, and keeps its filed status (drafted, filed, accepted, rejected).
- **Rules by place:** which records a jurisdiction requires, its report formats and how long each is kept are
  [rules as data](#jurisdiction-rules-as-data).
- **Status:** New, for wave 3 with field service.

### Compliance by default

Every business on Harbinger is compliant by default. The controls the law asks for exist in the core, are on from a
workspace's first day, and are enforced at the chokepoints every app, workflow and agent passes through, so
none can forget them. **A workspace may tighten a default, never loosen it.** The design was checked against the law
on 2026-12-09.

#### On by default

- **Marketing texts, and calls by AI or a prerecorded voice, only with written consent**, recorded, that names the
  brand sending them.
- **Marketing between 8 a.m. and 8 p.m.** in the recipient's local time.
- **At most 3 marketing attempts per 24 hours** to one person, across all of a workspace's numbers.
- **STOP to a marketing message revokes all marketing.**
- **Marketing email carries an unsubscribe link, a postal address and a one-click unsubscribe header**, as CAN-SPAM
  and RFC 8058 ask.
- **Public pages honor Global Privacy Control**, and load no third-party tags, session replay or pixels before consent.
- **AI says it's AI, and recorded calls are announced.**
- **An advertised price includes every mandatory fee.**
- **Cancellation from any channel**, and renewal notices generated from the rules.
- **Retention minimums and legal hold.**
- **Templates that meet WCAG 2.2 AA.**

The windows for informational messages are configurable. Every change to a default logs who made it and why.

#### What Harbinger never does

- Sends marketing without consent naming the seller.
- Moves opt-in lists between workspaces.
- Lets a workspace switch off STOP, unsubscribe, the AI disclosure or the recording notice.
- Loads tags before consent, or ignores Global Privacy Control.
- Uses a workspace's data for its own purposes.
- Surcharges debit or prepaid cards, or surcharges where a state bans it.
- Hard-codes a legal window: every one is a [rule](#jurisdiction-rules-as-data).
- Charges for export or switching.
- Collects biometrics in the core.

#### The capabilities that carry it

| Capability                         | What it carries                                                                                                                                                                                                                                                                                                                                                                            | Wave                                    |
| ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------- |
| The consent ledger, with evidence  | Append-only, per contact point, seller (the brand), channel and purpose. Each entry keeps the exact version of the consent text, the page or form it was given on, the time, the IP address and user agent, how it was given, and any double opt-in reply; revocations are scoped the same way. It holds [consent and subscription preferences](#consent-and-subscription-preferences).    | 1; email's consent in 0                 |
| The outbound contact gate          | The purpose is declared on the template. Every send is checked in order: consent, then suppression and do-not-call lists, then quiet hours in the recipient's local time, then [caps](#frequency-caps-and-quiet-hours) (per number, across all numbers, per debt). A message that fails is held and checked again when released, never dropped. Every send and every skip is logged.       | 1–2                                     |
| A consent manager for public pages | For the forms, portal and sites a workspace publishes: a banner and preference center by the visitor's jurisdiction; Global Privacy Control honored; consent passed to every tag; first-party, server-side analytics by default; third-party tags only through a gated slot; a "Do Not Sell or Share" link (CCPA) whenever a tag that shares is on; a mode for pages directed at children. | 0 (its component built); 1              |
| Jurisdiction rules as data         | [Below](#jurisdiction-rules-as-data).                                                                                                                                                                                                                                                                                                                                                      | The engine in 0, then each wave's rules |
| Privacy requests                   | Intake, verification, a clock per law (GDPR, CCPA and the rest), fan-out to every store and vendor holding the person's data, then suppression and deletion. In processor mode a request about a workspace's data goes to the workspace; in controller mode Harbinger answers for its own accounts.                                                                                        | 1                                       |
| Retention and legal hold           | Per record type, a minimum and a maximum. A hold overrides deletion, and a deletion leaves a keyed hash of the contact point, so a person deleted stays suppressed.                                                                                                                                                                                                                        | 0–1                                     |
| The agreements deadline engine     | Records the facts of a sale, computes its cancellation deadlines, holds charges until they pass, and sends the notices: the three-day cooling-off rule for sales made at a customer's home and the states' variants, rescission holds for financed work, consent to electronic records, and renewal notices with cancellation from any channel, on the [renewal clocks](#renewal-clocks).  | 2; renewal notices 3–4                  |
| AI disclosure and the decision log | A mandatory greeting, versioned; "are you a bot?" always answered truthfully; labels on generated content; and a record of each automated decision, with review by a person.                                                                                                                                                                                                               | 1–2                                     |
| The accessibility release gate     | WCAG 2.2 AA, checked on every pull request ([accessibility checks](../engineering/accessibility.md)).                                                                                                                                                                                                                                                                                      | Built                                   |
| Export and switching               | A full export, self-serve and free, and moving to another provider at no charge; the EU Data Act bans switching charges from January 12, 2027 ([import and export](#import-and-export)).                                                                                                                                                                                                   | 0–1                                     |
| The rules-update process           | An owner for each family of rules, a review every quarter, and CI that fails on a row past its review.                                                                                                                                                                                                                                                                                     | 0                                       |

#### Jurisdiction rules as data

What differs by place is data, never code: which records a jurisdiction requires and how long each is kept, its report
formats, its contact windows, notice periods and cooling-off periods. Each rule is an effective-dated row with its
source, an owner and the date it was last checked, updatable without a release; taking on a new place is data. Rules
combine strictest-wins, and count days on business-day [calendars per place](#calendars-availability-and-scheduling).
Every decision records the version of each rule it used, so it can be explained later. The engine lands in wave 0,
and each wave adds the rules its apps need: contact rules in waves 1 and 2, those for
[regulated records](#audit-and-compliance) in wave 3, and pay rules ([Core and apps](core-and-apps.md#people-and-work))
with Time.

Flagon curates the rules as an open dataset in this repository, under the MIT License. It ships with each release, the
same for self-hosted installations and Harbinger Cloud, and a release is blocked while any row is past its review. The
product shows each rule's last-checked date; the data is not legal advice.

**Contact rules apply the strictest standard everywhere**, so one message is lawful wherever its recipient is. A rule
applies per jurisdiction only where one standard is unworkable: renewal notice windows, cooling-off variants, pay and
scheduling.

**Status:** the engine and the review process Built ([compliance's foundation](../engineering/compliance.md)), with
contact, notice and retention rules seeded for the first jurisdictions. Updating rules without a release, business-day
calendars and showing each rule's last-checked date in the product are
[open work](../engineering/open-work.md#jurisdiction-rules-past-the-engine). Retention's policies and legal holds are Built
([retention and legal hold](../engineering/compliance.md#retention-and-legal-hold)): the platform's kept data goes past
its retention, never before a rule's minimum and never while a hold covers it; the rest is
[open work](../engineering/open-work.md#retention-and-legal-hold-past-wave-0).

#### Shared responsibility

Harbinger guarantees that the controls exist, are on by default and are enforced; that every decision is logged with
the version of the rule it used; that the rules carry their sources and dates; and its commitments on export,
deletion and processing.

The business stays responsible for whether a law applies to it, the truth of its consent language, its registrations
(the do-not-call registry, registering to send texts), its permits and licenses, legal review of its own templates,
and the outcomes of its tax, payroll and collections.

#### Before launch

These stay out, or behind connectors, until launch:

- **First-party dunning only**: a business collecting what it's owed, never a mode for collecting others' debts.
- **No outbound AI voice** until the consent ledger and the contact gate are in production.
- **Connectors only** for scrubbing against the national do-not-call registry, tax, sanctions screening, employment
  eligibility (I-9), background checks and biometrics.

#### In the EU

- **Harbinger is the processor** for a workspace's data, **and the controller** for its own accounts.
- **A data processing agreement on every plan**, and a public list of subprocessors, with notice before it changes.
- **Transfers** under Data Privacy Framework self-certification, with standard contractual clauses and a transfer
  impact assessment as the fallback.
- **Ready for regions**: [data residency](#audit-and-compliance) is designed in, and an EU region is built on the first
  committed demand.
- **Notice-and-action intake** under the DSA wherever Harbinger hosts public content.

Flagon's side of this (the agreement, the list, the certification, the notices) is
[open work](../engineering/open-work.md#compliance-paperwork).

### Language and locale

The product in a person's language; dates, numbers, money, addresses and names in their locale's formats; content a
workspace writes (templates, forms, portal pages) in each language it serves; right-to-left scripts.

- **Needed by:** all six, wherever a business isn't in one country.
- **In Harbinger:** a locale on the workspace and on each member; apps register their labels by key, translated;
  a workspace translates its own labels and templates.
- **Status:** Planned ([locale](../engineering/locale-and-offline.md#locale)), translating what a workspace defines
  and which languages come first included.

### In the field and offline

People in the field work with weak signal or none. A phone keeps a scoped copy (today's visits and their customers,
locations and items); changes go to an outbox on the device as commands with IDs made there (TypeIDs) and idempotency
keys, which the API already honors; sync pulls what changed since a cursor, deletions included; conflicts are settled
field by field, the server deciding and the losing edit shown; photos wait and resume; push wakes it.

- **Needed by:** field service (central), operations (counting stock), the suite and the CRM (people on the road).
- **In Harbinger:** a core sync contract, "what changed since", that every object's owner answers, for the offline
  sets apps declare; the app shell for phones is the core's, and apps add screens. Removing a member wipes
  their devices' copies. The contract has three parts: **a command queue** on the device, replayed in order;
  **conflict rules for each command**, declared with it (a material applied is never lost; a reschedule loses to
  dispatch's); and **reference material synced to the device** (labels, rates, checklists, the price book) for the
  work it holds. It gates both of field service's first patterns, so it comes with them in wave 3.
- **Status:** idempotency Built ([retries](../engineering/architecture.md#requests)); the rest Planned
  ([offline sync](../engineering/locale-and-offline.md#offline-sync)), with native apps, conflict rules by field type
  and wiping a lost phone, and [what the API offers from day one](../engineering/locale-and-offline.md#what-the-api-offers-from-day-one).

### Running it

#### Observability per workspace

A workspace's admins and developers see their own: API requests by app, webhook deliveries (and redelivering one),
each workflow run step by step, each message's delivery, each import's result, errors. From the platform's logs,
filtered to the tenant, kept by plan.

- **Needed by:** all six, once anything is automated.
- **Status:** webhook deliveries Planned ([settings and admin surfaces](../engineering/apps.md#settings-and-admin-surfaces));
  the rest New.

#### Usage metering

Records, file storage, API and MCP requests, automation runs, notification email, envelopes for signature, AI, audit
history, and SMS later ([Pricing](pricing.md)). Counted where the core already stands: the edge counts requests,
`workflows` runs, `messaging` sends, `files` bytes and envelopes, `records` the directory's records. An app adds no meter of its own without a change
to pricing.

- **Needed by:** Harbinger Cloud, so every workspace.
- **In Harbinger:** a new `usage` service. The Free ceiling pauses metered writes: the edge puts the workspace's state
  in the principal, and the owner of a metered write checks it.
- **Status:** Planned ([Billing](../engineering/go-live.md#billing)).

#### Rate limits and concurrency by plan

Per workspace, as each plan prints them.

- **Status:** a limit per person Built; per workspace by plan Planned ([Billing](../engineering/go-live.md#billing)).

#### Sandboxes

A copy of a workspace's configuration, with a sample of its data if asked, to try a change in; the change then goes
back as a reviewed set of definitions. Also a workspace to build an app against.

- **Needed by:** operations and the suite at size, and anyone building apps.
- **Status:** Planned, in wave 5 ([Sandboxes](../engineering/sandboxes.md)). It's possible only if configuration is versioned data
  ([decided below](#configuration-is-versioned-data)).
- **Decided:** a sandbox can be refreshed from production. Harbinger Cloud's releases reach a preview channel first,
  so a business can try one in a sandbox; new behavior is opt-in, with stated notice, never forced on a timer.

### The vertical kit

Eight primitives that most kinds of business turn out to be made of, beyond what's above. Each passes the core's
tests: it's said without a domain's words, several archetypes need it, and it works across apps. With them, a business
of almost any kind is a bundle of configuration ([the vertical kit](core-and-apps.md#the-vertical-kit)). They're built
in wave 2, in the core or in the foundation app named.

#### A customer's things

Any object can be marked as **belonging to a customer**: a dependent, an animal, a vehicle, a unit, a piece of
equipment, a place. Each such record has its own timeline, files and [requirements](#requirements-and-eligibility),
and can be named as **what's served** on a booking, a job, an invoice's line or a portal page.

- **Needed by:** field service (equipment at a customer's place), stays and day care (who or what is in the business's
  care), classes and memberships (a parent booking for a child), repairs on what customers bring in, spaces let out.
- **In Harbinger:** a flag on an object's definition in `objects`, with a reference to a customer; Customers lists a
  customer's things, and the portal shows them to the customer's roles. It generalizes Customers' places and Assets'
  equipment: both are a customer's things.
- **Status:** New.
- **Hard questions:** a thing that moves between customers (a vehicle sold, a dependent who grows up). A thing that
  belongs to two customers at once.

#### Capacity and multi-resource booking

Scheduling, specified wide enough for every shape of booking a business takes. It's level 2 of
[scheduling's ladder](#calendars-availability-and-scheduling), one model from a booking page to route planning.

- **Resources** are typed (a person, a room, a court, a kennel, a table, a slip, a vehicle, equipment, a site), with
  attributes and rules for what fits (a party of eight at a table for eight); **pools**, any one of several; **quantity** (twelve
  identical bikes) or **serialized** (bike number 7); and **dependencies**, a booking that needs several at once (a
  person and a chair; a guide and a boat).
- **Availability:** hours and exceptions, members' calendars synced, round-robin and collective, notice before a
  booking, how far ahead, limits per day, buffers, turnaround (cleaning, downtime), and time zones.
- **Shapes:** slots; gaps while something processes; nightly and multi-day stays; rentals by the hour or the day;
  recurring series; sessions with seats; party size; prices per person or per unit; tickets.
- **Integrity:** never double-booked across channels, enforced by Postgres's exclusion constraints on time ranges;
  holds that expire while someone checks out; overbooking only where a business allows it; bookings that need
  approval.
- **Money and policy:** deposits, a card on file, holds against damage, cancellation and no-show policies, prices by
  season or demand, add-ons, passes and gift cards ([stored value](#stored-value-and-entitlements)).
- **Flow:** waitlists that promote automatically, rescheduling by the customer, reminders, check-in
  ([presence](#presence)), [eligibility](#requirements-and-eligibility), intake and routing forms.
- **Distribution:** booking pages and widgets, iCalendar feeds in and out, connectors to booking channels, and agents booking
  over MCP.

- **Needed by:** every archetype that sells time or space; field service and placement for people's time.
- **In Harbinger:** the Scheduling foundation app; money through [Checkout](#checkout).
- **Status:** New.
- **Hard questions:** finding a slot across several dependent resources fast enough. Holds across channels that
  confirm at different speeds.

#### Requirements and eligibility

Declarative rules that **block or flag** a booking, an enrollment or an assignment unless something holds: a waiver's
current version signed, a vaccination or a certificate unexpired, an age on a date, a credential valid, a deposit paid,
a check clear. They rest on **documents that expire**: uploaded, verified, their expiry kept, and reminders before it.

- **Needed by:** stays and day care, classes and memberships, placement (people's credentials), field service
  (technicians' certificates).
- **In Harbinger:** rules in the one expression language, on [a customer's things](#a-customers-things), people and
  members; verified documents as files with an expiry and a verifier. One credential object serves placement's
  credentials and technicians' certificates alike.
- **Status:** New.
- **Hard questions:** a rule that changes after bookings were made under it. Who may verify a document.

#### Presence

**Check-in and check-out** events on a booking or a customer's thing: when, and who dropped off and who picked up,
checked against Customers' roles and the people a customer authorized. A kiosk mode (a PIN or a QR code), labels
printed, and a live view of who's here.

- **Needed by:** stays and day care, classes and memberships, gatherings, field service (arriving on site).
- **In Harbinger:** events on the booking or the thing, checked by Customers' roles; the kiosk an app shell mode;
  printers through a connector kind.
- **Status:** New.
- **Hard questions:** checking out to someone not authorized, in an emergency. Presence offline.

#### Stored value and entitlements

One **ledger per holder** of value kept in an account: a customer's credits, passes, packs, punch cards, gift cards,
banked units and spending accounts, paid for ahead; and a member's, given rather than bought: points they're
recognized with and spend on rewards, and a **budget** a manager gives from, topped up each period. Each kind of value
has its unit (an amount of money, or points worth an amount), an expiry and restrictions, and **holds** set aside what's
promised before it's spent. It's redeemed against bookings, invoices and a reward's fulfillment. Memberships draw on it.

- **Needed by:** classes and memberships, stays and day care (packages of days), appointments, a shop (gift cards),
  members and giving, recognition (points and managers' budgets), and time off's balances.
- **In Harbinger:** a ledger kept with double entry's rules (never edited, only reversed): every grant, transfer,
  redemption, expiry and reversal an entry, a balance the sum of them, offline-ready since each entry only appends.
  Redeemed through [Checkout](#checkout), Invoicing and the apps that fulfill.
- **Status:** New.
- **Hard questions:** what stored value means for revenue recognition and tax, place by place; when points given to
  a member are income to them, and how that reaches payroll. Breakage. Funding: the money behind a workspace's points,
  which goes through the payment contract, Harbinger never holding it.

#### Updates to the customer

A **curated feed** per customer's thing, for the customer: photos, notes, report cards, daily reports, inspection
results, chosen by the business, shown on the portal and sent through messaging, under consent.

- **Needed by:** stays and day care, classes and memberships, field service (what was found and done), projects at
  sites.
- **In Harbinger:** entries on [a customer's thing](#a-customers-things), marked for the customer, apart from the
  internal timeline; sent through `messaging`.
- **Status:** New.

#### Capacity tied to staffing

Rules relating **who's on shift to what's booked or present**: ratios by room, staff to animals, coaches to a class's
size, with alerts when a ratio is about to break.

- **Needed by:** stays and day care, classes and memberships, placement (shifts filled).
- **In Harbinger:** rules over Scheduling's bookings, [presence](#presence) and Shifts, in the expression language;
  alerts through notifications and workflows.
- **Status:** New.

#### Annotated plans and images

A **field type**: an image, a PDF or a floor plan with pins, shapes and measurements on it, each pin optionally linked
to a record. Not CAD.

- **Needed by:** field service and inspections (where the fault is), spaces let out (which unit), projects at sites,
  stays and day care (which run).
- **In Harbinger:** a type in `internal/fields`, its annotations kept with the file in `files`.
- **Status:** New.

What still needs code after the kit is connectors or small apps: solvers (routes, assigning people), licensed data,
hardware (door and gate access, label printers, card terminals), and regulatory filings.

## Assembling the archetypes

Each archetype, built from the core, foundation apps and apps. If an app comes out large, the core is missing
something: that's the check on this page. As apps, each archetype is a bundle
([Core and apps](core-and-apps.md#bundles)).

The foundation apps named here: **parties** (the people and organizations a business deals with, their places and
their identifiers), **catalog** (what's sold and bought, and its prices), **invoicing and payments** (invoices,
payments, recurring billing), **scheduling** (resources, bookings, open slots), **inventory** (stock at locations,
and its movements) and **time** (time worked, its sheets and its rates).

### The suite

- **From the core:** objects and custom fields, pipelines and the board, the timeline, views and segments, forms,
  messaging with consent and frequency caps, templates and documents (quotes), workflows (sequences, lead routing),
  approvals (discounts), tracked events (site activity), experiments (email tests), reporting.
- **Foundation apps:** parties, catalog; invoicing and payments where quotes become invoices.
- **Its apps:** the CRM's deals, campaigns and marketing email, sequences, landing pages (on the portal's public
  surface), lead scoring (a computed field over fields and events), attribution reports.

### Field service

- **From the core:** custom objects and fields for what a business tracks on site, pipelines (a job's status), tasks
  and checklists, files (photos), recurrence and time zones, addresses and areas, approvals (estimates), messaging
  (reminders, "on the way", consent), documents signed on a phone, the portal (customers see visits, pay and sign),
  offline sync and push, reporting.
- **Foundation apps:** parties (customers and their service locations), catalog (services and materials), scheduling
  (people and vehicles as resources), inventory (each vehicle a location), invoicing and payments (on site, and
  recurring under an agreement).
- **Its apps:** agreements that make visits from their recurrence; visits and work orders; the dispatch board;
  routes, planned by the [Routing](#routing) app; the screens people use in the field;
  materials used, taken from the vehicle's stock through inventory's client. What differs between service businesses
  is configuration: their fields, checklists and forms.
- **Made excellent first for two shapes of business, in this order:** recurring, route-dense service first; then
  install, repair and maintenance of equipment, the second configuration of the same Field service bundle, sharing
  about 70% of it.
  - **Recurring, route-dense service.** The same customers visited on a schedule, monthly or quarterly, profitable
    only when routes are dense: recurring visits to the same stops, planned by territory and day
    ([scheduling's ladder](#calendars-availability-and-scheduling)); the materials each technician applied, recorded
    on the visit as [regulated records](#audit-and-compliance); agreements that renew
    on their own; and selling door to door, on a phone, from a route of prospects.
  - **Install, repair and maintenance of equipment on site.** The customer's equipment tracked as
    [a customer's things](#a-customers-things), with its service history; maintenance agreements that generate
    visits; urgent same-day calls matched by skill and slotted in by dispatch; a flat-rate price book and proposals
    in tiers (good, better, best); demand that surges with the season; and regulated materials tracked where they're
    used.

### The CRM

- **From the core:** nearly everything it is: objects, custom objects and fields, references and associations, the
  timeline, comments, tasks, views, search, workflows, import, reporting, permissions by record.
- **Foundation apps:** parties.
- **Its apps:** a thin CRM app (deals or cases in pipelines, logging calls and meetings) and members' mailboxes
  and calendars, synced. The general CRM is the test of the core: if its app is large, the core is too small.

### Journeys

- **From the core:** the bus, tracked events, segments with membership events, the workflow engine's durable waits
  and branches, messaging on every channel, consent, frequency caps and quiet hours, templates, experiments, merging,
  reporting.
- **Foundation apps:** parties, with the profile and its identifier graph.
- **Its apps:** journeys (the canvas, entry and exit rules, re-entry, goals), decisioning (which message, on which
  channel, when, from rules and models), sending at each person's best time, and the small SDKs for a business's own
  apps. Journeys are the core's stress test of scale: events and workflow runs in the millions a day.

### Operations

- **From the core:** objects, gapless numbering, approvals, documents, money across currencies, quantities and units,
  field-level permissions (costs), locked records, import, the audit trail and retention, reporting.
- **Foundation apps:** parties (customers and suppliers), catalog, inventory (locations, lots and serials,
  movements), invoicing and payments.
- **Its apps:** orders, purchasing, the ledger (double entry, periods, closing). Operations is the core's stress
  test of correctness: no gaps, no stock moved twice, nothing changed in a closed period.

### Placement

- **From the core:** objects and custom fields, link objects (the submission), pipelines (each opening's and each
  submission's stages), the timeline and comments, files and the text pulled from them, search by meaning, segments
  (pools of people), duplicates and merging, forms (applying, with documents), messaging by email and text with
  consent and frequency caps, templates and signed documents, approvals (time), the portal and external accounts for
  the people and for the organizations, field-level permissions (pay rates and margins), retention and requests about
  a person's data, connections and sync, reporting (how fast openings fill).
- **Foundation apps:** parties (the people in the pool, and the organizations with openings and their contacts),
  scheduling (interviews against members' and organizations' calendars), time (time worked on a placement, at its pay
  and bill rates), invoicing and payments (organizations invoiced for approved time).
- **Its apps:** openings, submissions and placements, mostly configured: objects, a link object, pipelines, forms,
  portal pages, templates and workflows. Coded: matching, which ranks people for an opening and openings for a
  person on the `ai` service, with the app's own rules and explanations; and the connectors that post openings
  elsewhere and take them in from the systems large organizations manage their suppliers in, as apps. Placement is
  the core's stress test of people's data: a large pool, consent per endpoint, duplicates from every direction, and
  erasure that reaches every app.
- **What's decided:**
  - **Recruiting serves both** hiring for oneself and for clients, one app, whose opening it is deciding the rest
    ([Core and apps](core-and-apps.md#people-and-work)).
  - **Clients' supplier systems** are reached through their official supplier APIs first; automating their portals is
    only ever a connector app a workspace consents to, never core.
  - **Pay:** export to payroll first; payroll embedded from a partner later, in wave 4; Harbinger never holds the
    money.
  - **Work eligibility** is checked through a partner that acts as the employer's agent. We apply to job boards' and
    background-check providers' partner programs early, since their approval takes time.
  - **Resumes** are read by AI extraction into our own schema. Search is Boolean and by meaning together, at a target
    of about 5 million people per workspace, load-tested.
  - **Credentials** are one shared object with expiry workflows ([requirements](#requirements-and-eligibility)).
  - **Worker types:** an employee, a contractor, and a contractor's company, with its supplier bills and insurance
    certificates.
  - **Rates:** rate cards, burden, pay and bill rates effective-dated ([effective dating](#effective-dating)), and
    overtime rules as versioned data.
- **What it waits on:** wave 2's portal and external accounts, the scheduling, time, and invoicing and payments
  foundation apps, and text messages; then text from files and search by meaning, which come with it. It comes in
  wave 4, after field operations, and takes wave 3 in field operations' place only if a design partner commits
  ([Core and apps](core-and-apps.md#sequencing)); its matching can come a step behind, since people can be put
  forward by hand first.

## Sequencing

The waves, and what each proves, are in [Core and apps](core-and-apps.md#sequencing). This is the order inside the
first, the foundation (wave 0): what every app needs on its first day. Built later, each would mean rewriting
apps already shipped.

1. **The edge's two Go hooks replaced by clients** ([the gap](../engineering/architecture.md#how-services-talk-to-each-other)).
2. **The event spine:** each service's outbox, the relay, the bus, the event registry and the change events.
3. **Objects and fields:** `objects`, `internal/fields`, custom fields on app objects, references, numbering, and
   [effective dating](#effective-dating).
4. **Permissions:** app permissions, custom roles, teams, and the object, record and field levels, with the hooks
   segregation of duties will need.
5. **The filter language**, taken by every object's list operation, and saved views.
6. **A record's life:** history, the timeline, comments and notes, tasks, tags, files in the private bucket.
7. **Search**, on Postgres.
8. **Apps on and off**, with the registries for first-party apps (phase 3 of the apps design, brought forward):
   installing first-party apps, with their requirements.
9. **Metering seams:** each chokepoint counts from the start, so billing reads counts rather than adds them.
10. **`If-Match` on writes.**

Then, still in wave 0 and before Cloud charges anyone: two-factor authentication with passkeys, single sign-on and
SCIM, which every plan promises; triggers, workflows, schedules and approvals; notifications to members; email, the
first channel, with consent, suppression and templates; import and export, free, with switching; and the API's
conventions for integration platforms. Compliance's foundation comes with them
([compliance by default](#the-capabilities-that-carry-it)): the jurisdiction rules engine and the process that keeps
its rules current, retention and legal hold begun, and the consent manager for public pages begun. Three decisions are made here, because what's stored can't take them on afterwards: an
[entity](#the-organization) on every money record, [each workspace's own issuer](../engineering/single-sign-on.md#a-workspaces-own-issuer),
and customers that nest ([Core and apps](core-and-apps.md#foundation-apps)).

What the later waves bring to the core, by wave. It's an order of intent, not a promise: a wave starts only when the
ones before it are excellent, and connectors serve each category until its native version clears the bar
([integrate first](positioning.md#integrate-first-build-when-it-can-be-immaculate)).

| Wave | The core and foundation apps gain                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ---- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 1    | Contacts and Customers; members' mailboxes and calendars synced, and the core's own shared calendars begun (through wave 2), and mail received at a verified domain (through wave 2); the connector framework's sync and one-click importer, and importers on it; configured apps, proven by Projects. For compliance: the consent ledger, the contact gate for email, privacy requests, retention and legal hold and the consent manager finished, and AI disclosure.                                                                                                                                                                   |
| 2    | [The vertical kit](#the-vertical-kit); [Checkout](#checkout); the catalog, invoicing and payments, scheduling and time foundation apps; optionally, Harbinger as the identity provider for a workspace's other tools (its own issuer, OpenID Connect and SAML, SCIM out); the portal and external accounts; text messages with carrier registration, and voice, behind the contact gate; the agreements deadline engine's cooling-off, rescission and electronic-records consent; the AI decision log; a tax provider; the app shell for phones.                                                                                         |
| 3    | Renewal clocks, with Agreements, and contract extraction feeding them, with renewal notices from the deadline engine (through wave 4). What field operations needs: offline sync, by its command queue, and the native app; regulated records and their jurisdiction rules; migration importers; geography and maps, with travel times from a provider; scheduling's levels 3 and 4 (arrival windows, urgent work slotted in, recurring visits planned by territory and day); the inventory foundation app. If placement takes the wave instead, text from files and search by meaning come here, and field operations' moves to wave 4. |
| 4    | What placement needs: text from files and search by meaning.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| 5    | The organization, delegation and scoped security; approvals with budgets; workflows on employees' events; Access, governing who gets which connected tool; sandboxes and the preview channel; the security log streamed out; customers' own single sign-on.                                                                                                                                                                                                                                                                                                                                                                              |
| 6    | Tracked events and segments on behavior, for Journeys; consolidation across entities; data residency (cells), with an EU region sooner on the first committed demand.                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| 7    | Segregation of duties' controls.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |

The reporting store across apps, hosted UI extensions and a business's own code come when an app first needs them,
after the apps design's phases.

## The decisions to get right early

Each of these is cheap to decide now and expensive to change once apps are built on it. Each has a recommendation,
and what would reopen it.

### The object and field model

**Recommendation:** objects are a registry the core owns. An app's objects stay in its tables, typed; custom objects
live in `records`. Custom fields, on any object, are definitions in `objects` and values in a `jsonb` column on the
owning row, validated by one type system (`internal/fields`) that every service uses. Keys never change; labels do. A
reference is an object's key and an ID, checked against the directory; many-to-many is the core's associations,
plain labelled edges. A link that needs fields, stages or permissions of its own is a link object: an object with two
required references, never an edge with fields.

**Why:** one row per record keeps reads and writes in one transaction with the record's own fields; one type system
means a money field, a phone or a date behaves the same in every app, filter, template and export; a registry lets
the core draw, search and permit any object without knowing its domain. A link object gets all of that, a pipeline
and history included, by being an object; an edge with fields would need each built again.

**Revisit when:** a workspace's custom fields need indexes we can't make per workspace, or custom records outgrow
generic tables.

### The event model

**Recommendation:** one envelope for change, domain and tracked events. Each service writes its own outbox in the
change's transaction; a relay publishes to a bus in Postgres with a cursor per consumer, at least once and ordered per
subject. Every event type is registered with its schema and the scope a subscriber needs. The core learns about
apps only from events. Correct the apps design's `webhooks.outbox` to match.

**Why:** history, the timeline, search, reports, webhooks and workflows all hang off it; an event that's lost or
written outside its change's transaction makes every one of them wrong.

**Revisit when:** Postgres can't keep up with tracked events, or consumers need replays longer than we keep.

### How fine permissions go

**Recommendation:** roles grant actions per object; a record is the owner's, the team's or everyone's, plus explicit
shares; a field can be restricted. Tenancy stays Postgres's hard boundary, and the record level is a second Postgres
policy on objects that turn it on. Fields are restricted in the owner's projection, and in search, exports, events
and AI retrieval alike.

**Why:** every archetype needs at least one of the finer levels (costs hidden, reps on their own deals, a person in
the field on their own day), and adding them after apps are built means auditing every query in every app.

**Revisit when:** the record policy measurably slows large lists.

### One filter and expression language

**Recommendation:** one JSON filter for every condition, and one small, side-effect-free expression language for
formulas, rules and templates' conditions, compiled by platform packages, taken by every list operation.

**Why:** views, segments, workflows, permissions and reports each inventing their own grammar is the fastest way to
make a platform feel like five products, and the hardest to undo.

**Revisit when:** a condition people need can't be said in it.

### One way to send, and consent by endpoint

**Recommendation:** every message to anyone outside goes through `messaging`, with a purpose, past consent,
suppression, frequency caps and quiet hours, checked at send time. Consent is kept per endpoint, seller, purpose and
channel, with its evidence. Every legal window is a dated rule, and every decision records the rule version it used
([compliance by default](#compliance-by-default)).

**Why:** a business is liable for every message, whichever app, workflow or agent sent it; one app with a
way around the check undoes the rest. A decision stored without its rule version can't be explained afterwards.

**Revisit when:** a channel's rules can't be put as a purpose and a policy.

### Configuration is versioned data

**Recommendation:** everything a workspace configures (objects, fields, pipelines, views, workflows, templates, forms,
roles) is a definition: versioned, exportable and importable as a set, immutable once published, with runs pinned to
the version they started on.

**Why:** configured apps, sandboxes, templates for a kind of business, and undoing a change all need it, and
configuration stored any other way can't be retrofitted.

**Revisit when:** never cheaply: decide it before the first definition is stored.

### The people a business deals with

**Recommendation:** they're a foundation app (parties), not the core. The core addresses endpoints and subjects;
people who sign in from outside are a workspace's external accounts, never identity's people or members.

**Why:** it keeps the core free of a domain's words while still giving every app the same customer list.

**Revisit when:** every app ends up requiring parties, at which point it's core in all but name.
