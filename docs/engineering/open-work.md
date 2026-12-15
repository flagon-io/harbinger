---
title: Open work
description: What's decided or found but not built yet, so anyone can pick it up from the repository on any machine.
kind: reference
owner: "@syntaqx"
reviewed: 2026-12-10
---

This page lists work that's been decided on or found, and isn't built yet: enough on each item to start it without
the conversation it came from. Launch blockers live in [Before real users](go-live.md) instead.

When you leave something for later, add it here: what to do, why it waits, and where to start. When it lands, take it
off in the same pull request.

## Product

### The demo workspace's rough edges

Found walking the seeded demo workspace end to end on staging. None is broken; each makes the demo read worse than
the product is.

- **The customer page shows nothing from the apps.** No agreements, jobs or invoices on a customer: it waits on
  cross-app references (the directory fed by every owner's events, in
  [The foundation's designs](#the-foundations-designs)).
- **My day is empty for the owner.** The owner's own resource has no visits seeded, so the page they land on from the
  sidebar is a dead end: seed them a light day, or point an owner without visits at Dispatch.
- **Jobs list newest first, and none names who does it.** The list sorts by when the job was made and has no
  technician column: sort by the visit's day, and show its technician.
- **The seeded day waits.** Seeded visits sit at fixed 8:30, 11:00 and 2:00 starts, so a day's route waits about
  2.5 hours between stops: seed starts from each day's route order and travel instead.
- **Dispatch's backlog lacks due dates, and truncates its labels.** Each unbooked job should say when it's due, and
  its label should wrap or show in full on hover.
- **The overview's numbers need words.** A 34.8% completion rate with no period or baseline, and an "Active 48" card
  with no label saying active what.
- **The seed's names and history read as fixtures.** Customer surnames such as Fakely and Mockford; the agreement
  backdated a year has no past visits; application records cover a single day.

**Waits on:** the customer page waits on cross-app references; the rest can start now.

### The plans' promises

The plans in [Pricing](../product/pricing.md) promise things the platform doesn't do yet. Each is part of billing, so
it's listed under [Billing](go-live.md#billing) in Before real users.

### The rest of the operators' console

The console ([the design](operators.md)) finds people and workspaces, shows their pages, revokes sessions, and locks
and unlocks accounts. What's left of it: operator rate limits (600 reads, 60 actions and 120 searches an hour, past
them 429 and an entry in the operator log); managing operators from the console (`POST`, `PATCH`, `DELETE
/operator/operators/{userId}`, admins); revealing a whole address as its own logged step; resending a sign-in code's
or a verification's email; a person's sign-ins, second factors and security log; and accesses, the owners' consent to
let support see a workspace's content ([delivery plan](operators.md#delivery-plan)). Deployed installs gate it
by a closed network until an identity-aware proxy stands in front of it ([deployment](deployment.md)).

**Waits on:** nothing.

### Deals

Build [deals](billing.md#deals): the terms type, templates and their versions, deals offered and accepted, the
catalog's versions, `Bill` rating in its order with worked examples, discount lines and credit grants reported to the
provider idempotently, reconciliation over them, and the "Your terms" card, with the founding template's terms
([the founding offer](billing.md#the-founding-offer-and-the-rules-around-deals)).

**Waits on:** the subscription and reporting usage in
[Before real users](go-live.md#billing): there's nothing to discount until usage is billed. Usage is counted already
([the ledger](billing.md#the-usage-ledger)), and a deal's month can be previewed on the Billing page once `Bill` takes
its terms.

### An optional step after making a workspace

After /new creates a workspace, an optional, skippable step offers the packages from
[Pricing](../product/pricing.md): Support, Assurance and Retention. Packages sell service and commitments, never
features. Every feature is part of every workspace on every plan, SSO, SAML, 2FA and SCIM included.

**Waits on:** billing. Until then, the step can only say "Talk to us", so it isn't worth a step of its own.

### CRM on objects and fields

Contacts, Customers and Sales (`services/contacts`, `services/customers`, `services/sales`) are shaped as
the objects and fields design ([the foundation's designs](#the-foundations-designs)) stores a coded app's objects: typed columns, `custom_fields jsonb` on the
row, `version`, `created_by` and `updated_by`, tombstones, and every write through one path (`write`). What joins them
as the foundation lands, each additive:

- **Their objects declared** in their client packages (`contacts.contact`, `customers.customer`, `customers.place`,
  `customers.role`, `sales.pipeline`, `sales.deal`), handed to `objects`; `custom_fields` then accepted on creates and changes, validated by
  `fields.Validate`, and projected into `field_values`.
- **`record.*` events** recorded in `write`'s transaction once the event spine's outbox is on main, feeding the
  directory, and the activity timeline a deal shows; `on_delete` for the references customers and deals hold (a
  person's organization, a customer's holder,
  a role's contact), which today keep the ID of a trashed contact.
- **Scopes** (`contacts:read`, `customers:write` and the rest) so tokens and installed apps reach the operations,
  which are session-only today; and the permission check in `write`.
- **`owner_id` checked** against the workspace's members, through tenants' client.
- **Offline-ready writes' remaining parts** ([the rules](architecture.md#offline-ready-writes)): `add`/`remove` on
  set fields (emails, phones), `Harbinger-Recorded-At`, batches, the 30-day purge of tombstones and 410 for a cursor
  older than it.
- **Search** through the core's search rather than each list's `q`; **tags** through the core's tags, left out until
  they exist rather than kept as a column of Contacts' own.
- **Customers' depth** from [Core and apps](../product/core-and-apps.md#foundation-apps): roles with a from, an until
  and an authority; parties (payer, served at); nesting; billing details and tax IDs. A place's unit, kind,
  building, handoff, instructions and encrypted gate code, and the address book as capture's first step, as
  [the time, place and money design](time-place-money.md#one-address-many-uses) has it. A place already names its
  `places` address and takes its point, precision, source and zone from there ([places](places.md)); what's left of
  that move is in [Places, the rest](#places-the-rest).
- **Duplicates and merging** of contacts.
- **Sales' depth**: notes and activity on a deal's timeline once the core keeps notes and the timeline (a deal's
  `description` holds its notes until then); a won or lost reason; a deal's money with the legal entity it's booked
  to; a deal's customer and contacts on `on_delete` as above.

**Waits on:** objects and fields' build, the event spine's outbox and the permissions design.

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
holds money, as many entities as a workspace runs, designed in
[Time, place and money](time-place-money.md#the-entity-on-every-money-record). Put both in the first schemas of
Customers and Invoicing.

**Waits on:** Customers and Invoicing's first designs.

### The catalog's depth

The [catalog](../../services/catalog/README.md) has items with a price per unit, and the changes feed. Left for after
its first use:

- **An entity on each price**, with the entities above: an item's price has none yet.
- **Custom fields, numbering and permissions** from [objects and fields](objects-and-fields.md): an item is a coded
  app's typed columns, and `custom_fields` adds beside them. Any member may change the catalog until object
  permissions land.
- **Restoring a deleted item** from the trash: a delete is soft, so it's a column cleared.
- **A tombstone carries the whole item** with `deleted_at` set, a superset of `{"id", "version", "deleted_at"}`.
- **Tombstones are kept for good**: the 30-day window, and 410 for a cursor older than it, come with a job that purges
  them.
- **`Harbinger-Recorded-At`** isn't taken on the catalog's writes: it's kept beside a change in its history, which
  comes with [a record's life](records-life.md). Merging a replayed write field by field waits for the batch
  operation.
- **Price lists, tiers and bundles**, and a product's stock, when Inventory comes.
- **Its part of a workspace's export and import**
  ([the seam](import-and-export.md#the-seam), `services/catalog/export.go` and `import.go`): a workspace's export
  leaves its items out until it has one.

**Waits on:** objects and fields, and tenants' entities.

### Scheduling's depth

[Scheduling](../../services/scheduling/README.md) has resources with a working calendar, bookings no race can double
book, and open slots. Left for after its first use:

- **Calendars in the places service**: a resource's calendar is its own today, whole. Layering (the workspace's, a
  location's, an area's, then the resource's), holiday sets and disruptions come with
  [places](time-place-money.md#calendars-per-place-disruptions-and-place-rules); the calendar's JSON is already that
  design's, so the move is additive.
- **The workspace's zone**: a booking takes its zone from the request, and the app uses the resource's. A workspace's
  own zone, set when it's made, comes with tenants.
- **Recomputing future bookings when a zone's rules change**: the fingerprint at startup and the job, as
  [one zone database](time-place-money.md#one-zone-database) designs. `ZONEINFO` in the image is that design's too;
  the binary carries `time/tzdata` meanwhile.
- **Capacity and several resources per booking** (a crew, a room and its projector), buffers between bookings, and
  travel time between places (Routing's plans account for travel; a booking made by hand doesn't).
- **Breaks of their own.** A resource's breaks are the gaps between its calendar's hours; a break that floats ("30
  minutes some time between 11:00 and 14:00") needs a place in the calendar's JSON.
- **A member's own resource**: `user_id` isn't checked against the workspace's members yet; tenants' client will.
- **Permissions**: any member may book anyone, until object permissions land.
- **Recurrence** (`internal/recurrence`) for series of bookings, with overrides.
- **Internal calls' errors**: a 409 to the client is "already booked" whatever the reason, an ID taken included.
- **Its part of a workspace's export and import**
  ([the seam](import-and-export.md#the-seam), `services/scheduling/export.go` and `import.go`): a workspace's export
  leaves its resources and bookings out until it has one.

**Waits on:** places, tenants' zone, objects and fields.

### Field service's depth

[Field service](../../services/fieldservice/README.md) has jobs for customers at their places, priced from the
catalog, a technician and a visit booked through Scheduling, the status from new to done, a dispatch board and a
week of demo jobs. Left for after its first use:

- **The visit in the feed**: a visit moved in Scheduling alone shows in the bookings' feed, not the jobs'; a job's
  feed entry carries the visit as it is when read.
- **Crews**: a visit has one technician.
- **Routes**: the routing engine's order of a technician's day, and travel time between visits.
- **What's used on site**: materials from inventory, photos, signatures, notes per visit, the on-site screens.
- **The demo's week**: seeded jobs are dated from the first seeding and stay there; a reset brings the week back
  around today.
- **Recorded times on every write**: only status changes keep `Harbinger-Recorded-At` today.
- **Permissions**: any member may change any job, until object permissions land.
- **Its part of a workspace's export and import**
  ([the seam](import-and-export.md#the-seam), `services/fieldservice/export.go` and `import.go`): a workspace's export
  leaves its jobs out until it has one.

**Waits on:** Invoicing, routing, inventory, objects and fields.

**Waits on:** places, tenants' zone, objects and fields.

### The enterprise hooks

What [Not now, never precluded](../product/core-and-apps.md#not-now-never-precluded) asks the foundation to keep:
effective dating in `internal/fields` before the first object ships; declared conflicting permissions, so
segregation of duties can be checked later ([what's kept for later](permissions.md#whats-kept-for-later)); and
approvals designed to take conditions,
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

### Agreements' seams

[Agreements](../../services/agreements/README.md) names Customers' customers and places and Catalog's services, makes
its occurrences' jobs in Field service and hears how their visits went from its events. Still to come:

- **Agreements made before Customers and Catalog.** An agreement with no customer or place keeps its copied name and
  address and makes no jobs (its occurrences only ask how theirs stand); it needs a customer and place chosen.
- **Jobs only where Field service is installed.** An occurrence's job is made whether or not the workspace has Field
  service installed; a workspace without it should keep occurrences alone.
- **The contract migrations.** Agreements' occurrences are still in the table `agreements.visits` (with
  `visit_events`, and its old `technician_id`, `route_position` and assignment columns unused); a migration a deploy
  later renames it `occurrences` and drops what's unused. Field service's `work_jobs` keeps `resource_id`,
  `booking_id` and `route_position`, now each visit's, to drop the same way.
- **Renewals.** An agreement's end date and its renewal terms, through the agreements deadline engine.
- **Export and import.** Agreements and occurrences as Agreements' part of a workspace's export, through
  [`internal/export`](../../internal/export/export.go), served on its internal listener and added to `exportParts` in
  `cmd/harbinger`.

**Waits on:** Invoicing for billing; the rest can start now.

### Agreements' pages, the rest

The app's Agreements pages (`/<workspace>/agreements`: an agreement for one of Customers' customers at one of its
places, providing one of the catalog's services, and its occurrences, each linking to its job) and Field service's My
day (`/<workspace>/my-day`: the member's resource's visits, in route order) are built against what the API has today.
Still to come:

- **New agreement from a customer.** `/<workspace>/agreements/new?customer_id=` starts the form for that customer,
  with their places to choose from. The customer's page in the Customers app links "New agreement" there once both
  are in.
- **Photos at a visit.** The completion dialog says photos are coming: they wait for a files service to upload to, then
  go on the visit's events as references.
- **Application records at a stop.** "Record an application" (product, amount and unit, rate, area, target, weather,
  linked by `visit_id`) goes on each stop of My day, beside Add note, posting to `/application-records` with an ID the
  device made, as the visit's events are; the place for it is marked in `my-day/stop-actions.tsx`.
- **Offline.** My day builds every event as the phone app will replay it (its own `visitevent_` ID, an
  Idempotency-Key, the device's time and place), but needs a connection: keeping the day and a queue of what's
  recorded on the device is the phone app's, with the batch endpoint below.
- **The day's zone.** My day reads the day in the member's resource's zone, and in the browser's (`?tz=`) when the
  resource has none.

**Waits on:** Customers, a files service, application records (in review) and the phone app.

### Agreements' offline-ready writes, the rest

Agreements follows [offline-ready writes](architecture.md#offline-ready-writes) 1, 2, 4 and 7: client-made IDs (a
replayed create is 200, another body with the ID 409), idempotency keys, a changes feed per object with soft deletes,
and visit events appended with the device's time and place. Of 3, it has `version`, `ETag` and `If-Match`. Still to
come, with the platform pieces they need:

- Field-level merges of a replayed write against `base_version`, and the result naming fields that didn't take.
- `Harbinger-Recorded-At` on every write, kept in the agreement's events.
- 410 for a feed cursor older than the 30-day tombstone window, and purging tombstones past it.
- The batch endpoint the phone app's queue replays through.

**Waits on:** the batch endpoint and merge rules in the platform, which every service's records will share.

### Routes, the rest

[Routing](../../services/routing/README.md) plans a territory's day of Field service's visits for Scheduling's
resources (their hours, breaks, skills and homes), with arrival windows, priorities, pins and locks, and books it,
skipping a job changed since the plan read it. Still to come:

- **Moving the recurring book onto route days.** A territory's route days don't yet move an agreement's visits: an
  action that proposes, for each agreement in a territory, the route day nearest its current weekday, and changes the
  agreements' recurrence once the office accepts.
- **Balancing the week.** Spreading a territory's agreements across its route days and technicians by hours, not only
  by day, through the engine's vehicle capacities.
- **Recurring windows.** A customer's standing window ("mornings only") on the agreement, copied to each job it makes
  as its arrival windows.
- **Naming the visit.** Field service's `PlanningVisits` answers each job's visit under way (`visit_id`) and
  `AssignVisits` takes it, skipping a visit that's no longer the job's under way; a plan's stops still name only the
  job, and should carry the visit and send it back.
- **Planning across days.** A plan is one day: a visit with windows on several days is planned on each day asked for,
  never moved between them by the engine.
- **The map.** The day view lists each route's stops in order; drawing the routes and a territory's area on a map
  needs a map tile provider behind a connector.
- **Re-planning a started day from where they are.** Planning again keeps a visit under way, or locked, at its time
  with its technician, and re-orders the rest; the route still starts from the technician's home or the depot, not
  their last stop or their position.
- **Export and import.** Territories and route plans as Routing's part of a workspace's export, through
  [`internal/export`](../../internal/export/export.go), as Agreements' part.

**Waits on:** the map needs a tile provider; the rest can start now.

### Reporting, the rest

[Reporting](../../services/reporting/README.md) answers the operators' daily reports and dashboards from the apps'
events. Still to come:

- **Backfill from state.** A subscription starts at its log's horizon (`events.FromStart`), and a log keeps a week, so
  anything written before then, or before its producer had events, isn't counted. Field service's seed tells of its
  older jobs once, which covers the Demo workspace. The general fix is `events.Backfill` for each subscription: each
  producer pages its state, across workspaces, through an internal endpoint of its client. Add a rebuild with it
  (`Follower.Reset`) to empty the read models and backfill again when a definition changes what it keeps.
- **Receivables aging and payments.** Both are defined (`receivables/1`, `payments/1`) and answer 409 until Invoicing
  and Payments publish invoices, payments and the ledger they post. Aging counts from the ledger, by days past due.
- **Actual drive time.** Route efficiency compares planned stops with completed ones, and reports planned driving only.
  Actual driving needs technicians' clock events (en route, arrived) from the field app.
- **The workspace's time zone and fiscal year.** An agreement's visit falls on its local day, but a job carries no
  zone, so a job's day is its UTC date. Weeks start on Monday, and months are calendar months. These follow the
  workspace's settings once [Time, place and money](time-place-money.md) gives them.
- **Revenue for visits priced by the period.** A visit of an agreement billed monthly or yearly adds no revenue to
  production: that agreement's revenue is in recurring revenue. Spreading the period's price across its visits is a
  new definition version (`production/2`).
- **Money per currency.** Each answer assumes one currency, the first it meets. The design sums each currency apart
  ([money](reporting.md#money)).
- **Freshness.** `as_of` is when an answer was computed. It should be the oldest cursor the answer read, with the lag
  shown on a card past five minutes ([freshness](reporting.md#freshness)).
- **The design's general reports.** Aggregates on every list, metrics as definitions, sharing, goals and scheduled
  reports, and answering as the viewer under the record policy ([Reporting](reporting.md)). These reports count
  every record in the workspace, as no app here has a record policy yet.

**Waits on:** receivables and payments wait on Invoicing and Payments, actual drive time on the field app's clock
events, and time zones on the workspace's settings. Backfill can start now.

### Places, the rest

[Places](places.md) keeps each address once, with its stored point, and Customers' places name it. Still to come:

- **Customers' contract step.** A place keeps its own copy of the address and point beside `address_id`. Once every
  place has one (a job resolving those made before, or saved while Places wasn't wired, and seeded ones), readers
  take the address and point from Places through its client or changes feed, and a later migration drops the copied
  columns. A place's point is copied when it's saved: one whose address Places places later (the seed geocode timed
  out) keeps none until it's saved again, or until it follows Places' changes feed.
- **The map.** The capture's confirm step takes the entrance pin as two coordinates; a map to drop it on, centred on
  the seed point, with the radius drawn, takes their place (`PinFields` in the web app's `_places/address-capture.tsx`)
  and needs a map tile provider behind a connector, as routing's map does.
- **Validation and deliverability.** `deliverability` is a column nothing fills: a `Validator` provider contract and
  its feedback, as [the design](time-place-money.md#geocoding-behind-a-provider) has it, with `needs_review`'s changed
  parts shown to the person.
- **Another provider.** Nominatim is the one adapter. A commercial geocoder plugs in behind `geo.Geocoder` with its
  retention (`Keep`), through a connector, and metering of its calls, once there's one.
- **A Nominatim app in each environment.** `GEOCODER_URL` is `none` in staging and production: a Fly app on Flycast,
  as routing's, with the region's import in its image or on a volume.
- **Events.** Places' changes reach other services through its changes feed and client today; an
  `address.placed` event joins the event spine with each service's own events.
- **PostGIS for areas.** The B-tree box index answers radius and polygon searches today; areas, their membership and
  previews over many polygons move to PostGIS when they're built.

**Waits on:** the map needs a tile provider; validation needs a provider; the contract step can start now.

## Platform

What [Universal capabilities](../product/universal-capabilities.md) found the core needs before its first app.
Each is a design of its own first, in the engineering docs, then its pull requests.

### The foundation's designs

Five designs, in this order, each following the page's
[decisions](../product/universal-capabilities.md#the-decisions-to-get-right-early):

1. **Objects and fields:** designed in [Objects and fields](objects-and-fields.md): the `objects` registry,
   `internal/fields` and its types, custom fields on any object, references and the directory in `records`,
   numbering, external IDs, effective dating and configuration as versioned data, built by
   [its delivery plan](objects-and-fields.md#delivery-plan).
2. **The event spine:** designed in [Events and the outbox](events.md): the outbox, the event log and its relay,
   followers and their cursors, the registry, and [its delivery plan](events.md#delivery-plan). Change events come with objects and fields.
3. **Permissions:** designed in [Permissions](permissions.md): declared permissions, custom roles, teams that grant
   and nest, and the object, record and field levels, the record level as a Postgres policy, and
   [its delivery plan](permissions.md#delivery-plan).
4. **The filter language:** designed in [The filter language and views](filters.md): its JSON form, its operators
   by field type, every list operation taking it, saved views, and [its delivery plan](filters.md#delivery-plan).

5. **A record's life:** designed in [A record's life](records-life.md): `activity`, `tasks`, `files` in the private
   bucket, and tags, owners and statuses, with [its delivery plan](records-life.md#delivery-plan), after the four above.

Beside them, designed in [Time, place and money](time-place-money.md): the values of time, place and money every
field type uses, the `places` service, and the entity on every money record, with
[its delivery plan](time-place-money.md#delivery-plan). And in [Locale and offline sync](locale-and-offline.md):
languages, formats and translations as data, the offline sync contract, and
[what the API offers from day one](locale-and-offline.md#what-the-api-offers-from-day-one), which comes with the first
object.
Objects and fields is built ([its delivery plan](objects-and-fields.md#delivery-plan)); what's left of it:

- The trash's purge, keeping tombstones the sync window (30 days), and the feed answering 410 to a cursor older
  than it.
- The directory fed by every owner's events, so a reference may target an app's objects, and `on_delete`
  (`restrict` among them).
- A job to backfill and drop index rows, so `unique` and `filterable` can change on a field that has values.
- Every list filtering and sorting by the index table, with the filter language.
- The feed's dated values: a future period starting shows in the feed on its day (`record.period_started`).
- External IDs and upserts; associations and link objects.

**Waits on:** nothing. Configuration as versioned data is decided with the first
([versioned configuration](objects-and-fields.md#configuration-is-versioned-data)), since it shapes how every
definition is stored. Its seam is in place: a manifest's `configuration` is a version alone, which an installation
records (`apps.installations.configuration_version`); the design says what a configuration holds and how a new
version applies to each installation of the one before.

### After installing apps

Installing Harbinger's apps and bundles is [built](marketplace.md#built-so-far). What's next on it, each additive:

- **Versions and `If-Match` on installations.** Installing and asking take an `Idempotency-Key`; an installation has
  no `version` yet for a write's `If-Match`. It takes them with the rest of
  [offline-ready writes](architecture.md#offline-ready-writes)' versions, once the platform's pattern lands.
- **An app's offline sync scope**, a manifest section added to version 1, declaring what an offline client of the app
  keeps. **Waits on:** the offline design.
- **A manifest's listing from the developer surface.** A registered app's manifest may hold a `listing` (who it's
  for, what it adds, its tags), but `POST` and `PATCH` of an app don't take one yet. Its catalog listing is submitted
  apart, for review.
- **Upgrade requests from a release** are made, but the workspaces' owners and admins aren't emailed of them, since
  `harbinger migrate` has no mailer: they see them on the installed apps page.

- **Uninstalled first-party data.** Kept, exported and deleted on the window
  [the marketplace sets](marketplace.md#uninstalling-a-first-party-app), once first-party apps keep data.
- **Each app's manifest in its own service**, `services/<name>/manifest.json`, as each first-party app becomes a
  service; until then the registry builds them in `services/apps/firstparty.go`.
- **The onboarding reads listings' tags** to match apps to a business, beside the catalog's bundles.

### What teams wait for

[Teams](workspaces.md#teams) are named groups of a workspace's members, with maintainers and members, and nothing
more yet. What's left, each where it starts:

- **Permissions through a team.** A permission granted to a team adds to its members' roles, and a record shared with a
  team is seen by its members ([roles and permissions](../product/universal-capabilities.md#roles-and-permissions)).
  Designed in [teams](permissions.md#teams). **Waits on:** the permissions design's first pull requests
  ([delivery plan](permissions.md#delivery-plan)). Start in `services/tenants/permissions.go`, where a membership's
  permissions are asked.
- **Teams within teams.** A team with a parent team, whose members its permissions reach too. **Waits on:**
  permissions through a team: until a team grants something, nesting changes nothing anyone can see. Designed in
  [teams within teams](permissions.md#teams): grants flow down, team-owned records reach up, a closure table keeps it
  free of cycles.
- **Mentioning a team.** Naming a team in a thread notifies its members. **Waits on:** threads and notifications.
- **Teams from the identity provider.** Directory sync's Groups add, change and remove teams and who's in them.
  [Directory sync](single-sign-on.md#directory-sync) serves Users alone, because Groups don't map onto teams cleanly
  yet: a provisioned person without an account isn't a member, so can't be in a team; a team's maintainers have no
  counterpart in a group; a team the provider keeps and one its owners edit by hand would undo each other; and a
  group's name needn't fit a team's. **Waits on:** deciding those: a team marked as the provider's (read-only in
  Harbinger, no maintainers), its pending members kept until they join. Start in `services/tenants/scim.go`, with a
  Groups resource type beside Users.

### Each service's own events

Each service keeps its side effects ([the outbox](events.md#the-outbox)) and its events
([the tables each service keeps](events.md#the-tables-each-service-keeps)) in its own schema, and webhooks follows every
service's public events. What's left is the security log, which moves into each service's schema
([the security log moves](events.md#the-security-log-moves)).

**Waits on:** the event spine's next pull requests ([delivery plan](events.md#delivery-plan)).

### The event spine's proof

Each guarantee of [the outbox](events.md#what-it-guarantees), [the events](events.md#events) and
[a follower](events.md#what-a-follower-is-guaranteed) has its test, crashes real (a child process killed mid-batch),
and every type of event conforms (`TestEveryEventConforms`); [Proof](events.md#proof) says which. What's left, each a
test or tool added beside what's built, none changing the envelope, the names, the versions, how an event is written,
or the follower's contract:

- **Tests:** a transaction killed at every statement between apply and cursor; a split service over two databases;
  replay from zero and a rebuild behind the horizon, with the tooling below; the load benchmark; and a schema
  compatibility check, each payload's JSON Schema kept and a new version refused when it breaks the last.
- **The operators' tooling** the runbooks use: `harbinger events` (status, reset with a subscription's rebuild, dead
  letters listed, replayed and discarded), the `events.stats` line each minute, and the alert on a deleted workspace's
  purge unconfirmed after a day (`UnconfirmedPurges`).

**Waits on:** nothing.

### The marketplace

The catalog, its search and its pages, submitting a listing and reviewing it by command are
[built](marketplace.md#built-so-far). What's next on it, each additive:

- **Drafts.** A revision kept as a draft between visits, edited, then submitted (`PATCH`, `DELETE` and
  `.../submissions` on a revision), and the developer terms accepted on submitting, with their version.
- **Publishers.** Publisher profiles (`apps.publishers`), their pages, and verification by command on a verified
  domain (`harbinger publishers verify`), which the catalog's verified filter and badge then read instead of the app's
  own `verified`.
- **Telling people.** The `app.listing.*` events and security-log entries, and emailing the publisher's owners and
  admins when a revision is published or sent back.
- **Delisting and removal**: a publisher taking its listing out of the catalog and back, and the operator's
  `harbinger listings remove` with the rule it broke.
- **Logos, screenshots and links** on a listing, from the user-content domain, and a listing's own page with its
  description rendered.
- **Unique names** among published listings, and the public `GET /listings` for signed-out pages.
- **A console** for review in the operators' console, beside the commands.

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
the platform's sources (`targets`), and the pooler rules on every pool. What it needs: `internal/securitylog` (the
outbox and the job queue already do) to take the schema it writes to, a migration source a service embeds for
it, as `services/example` does its idempotency keys, and one move per service, expand then contract. A consumer that
needs `LISTEN` has the app role's direct URL, `<NAME>_DATABASE_DIRECT_URL`, since the pooler drops it.

**Waits on:** the event spine's design. Start with `securitylog.ForWorkspace` and `ForUser` taking the schema, and tenants' writes.

### Single sign-on

[Single sign-on](single-sign-on.md#single-sign-on) by OpenID Connect and SAML, and directory sync, are in place.
What's left of it:

- **SAML metadata**: the provider's settings entered from its metadata document (by URL or upload), and the
  workspace's own published for it to import, rather than typed field by field.
- **Encrypted SAML assertions**, for providers that encrypt them: refused for now, which needs a key of the
  workspace's to decrypt with, sealed as the client secret is.

**Waits on:** nothing.

### A workspace's own issuer

Each workspace an OpenID Connect issuer at its subdomain or verified domain, with its own signing keys rotated on the
key ring and its own JWKS ([the decision](single-sign-on.md#a-workspaces-own-issuer)), and sign-in on custom
hostnames at the edge with bot and rate-limit controls. The portal's external accounts are its first users. Design
it before the first ID token is issued.

Its private signing keys are sealed as [secrets at rest](secrets.md#sealing-a-new-kind-of-secret) says, with their
own re-sealing job.

**Waits on:** the portal's external accounts.

### Passkeys and step-up

Every account adds passkeys and security keys in its settings (identity's `/users/me/passkeys`). What's left of
two-factor authentication's design ([the decision](single-sign-on.md#passkeys-and-step-up)): signing in to the app with
a passkey, and step-up, a workspace's policy asking for a fresh second factor before a given action, agents' sensitive
writes included.

**Waits on:** nothing.

### Managed accounts

A workspace with a verified domain claiming and governing the accounts at it
([the decision](single-sign-on.md#managed-accounts)). [Directory sync](single-sign-on.md#directory-sync) already makes
the accounts and moves the memberships; what's left is the claim: accounts at the domain that sign in only through the
workspace's provider, and its owners deciding what else they may do, such as joining other workspaces.

**Waits on:** the owner's call on what a claimed account may still do on its own, and on accounts at the domain made
before the claim.

### The API's conventions for integration platforms

REST hooks, sample data per event, lists a poller can follow, fields from objects' schemas, and batch operations
([the conventions](architecture.md#integration-platforms)), each with the first operations that need it: REST hooks
and sample data with the event catalog, fields with objects, batches with the first bulk writes. Then publish
Harbinger into the common integration platforms, in wave 4.

**Waits on:** the event spine and objects and fields.

### Webhooks' old queue and plaintext secrets dropped

Delivery runs on the job runner, and signing secrets are sealed, each by an expand step that left what the code before
it read: `webhooks.queue`, now empty, with a trigger (`webhooks.queue_to_jobs`) turning what that code put on it into
jobs; and `webhooks.secrets.secret`, a secret as it was stored before sealing, which each workspace's `webhooks.reseal`
job seals and clears on its first run ([secrets at rest](secrets.md)), the code before scheduling that job through a
trigger (`webhooks.reseal_unsealed`) as it writes one. `tenants.schedule_reseal` does the same for a single sign-on
connection the code before saves. The contract, a migration in each service: check every row's `secret` is null
(staging's and production's re-sealing has run: `harbinger reseal` makes sure), then drop the three triggers and their
functions, `webhooks.queue`, `secret` and the `secrets_kept_check` constraint, and make `sealed_secret` and
`secret_hint` `NOT NULL`. Take `secret` out of `services/webhooks`' queries and the code reading it (`openSecret`,
`hintOf`, `Reseal`'s unsealed case) in the same pull request.

**Waits on:** the deploy of the expand step to production, and its re-sealing jobs' first run there.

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

### The assistant's tools from the same registry

The MCP server lists tools by what a token reaches: the core's, Harbinger's own apps' where installed, and the tools
installed apps add ([tools apps add](apps.md#tools-apps-add)). The Ask assistant should offer the same, from the same
list, so an app installed in a workspace is something the assistant can use there too: the person's session reaching
the workspace in view, with `app-tools:write` and the tool's scopes as their role allows, and each call through
`POST /workspaces/{workspaceId}/tool-calls`, logged the same way.

**Waits on:** the assistant's actions moving onto operations, in flight; then the assistant asks `mcp.Reach` (or the
apps client's `ToolReach`) for the workspace in view.

### What an installed app hears

Installing records an app's `events` and `webhook_url`, and nothing is delivered. [Delivery item
23](apps.md#delivery-plan), the event catalog, the outbox and the webhooks service's signed delivery, then the
installation's subscriptions (item 24), with a `whsec_` secret per app shown in Developer settings › Apps.

**Waits on:** the event spine's design ([Each service's own events](#each-services-own-events)).

### The developer surface's rough edges

What registering and installing apps left for later, none blocking:

- **Publishing to many workspaces.** Publishing walks every installation in its transaction, and emails each one's
  owners and admins that asks for more. Once an app has hundreds, move the walk, and its emails, to a job fed by the
  outbox.
- **Moving an app to another workspace.** Not possible: register it again in the other. Build a transfer, owners of
  both agreeing, when someone asks.

**Waits on:** publishing, on [each service's own events](#each-services-own-events); moving an app, on someone asking
for it.

### The console's gate knows the person and the device

The console's gate ([the gate](operators.md#the-gate)) decides who may reach its sign-in, and the operator then signs
in with a passkey. Neither yet ties the two together, or says what device the operator is on. Both should, on every
install, whatever stands in front of it:

- **The person.** With `proxy`, the identity the proxy's assertion vouches for must be the signed-in operator's
  (a verified address on their account), or the console and the API refuse. Any identity-aware proxy that signs a
  standard assertion works; nothing assumes ours.
- **The device, from the proxy when it can say.** A proxy that reports device facts (its device client, the device's
  ID, posture checks) through an identity endpoint is read server-side by an adapter per proxy, and the facts are kept
  with each operator operation in the operator log. Cloud's edge is the first adapter.
- **The device, without a proxy.** An install with `networks` or `none` still gets a device check of its own: an
  operator's key must be a hardware security key or platform authenticator from an allow list (by its attested
  model), so an operator signs in only from a device the install trusts. This works with no proxy at all.
- **Policy.** An install requires the device check for every operator request or for destructive actions only, and
  it fails closed when the facts can't be had.

**Waits on:** nothing; the console ships first without it.

### Jurisdiction rules past the engine

[The engine](compliance.md#the-jurisdiction-rules-engine) answers from the dataset each release embeds. What comes
next, each additive to the rows' format:

- **Updating without a release.** An install loads a newer dataset (Flagon's, signed, or its own directory) over the
  embedded one, refusing it whole if any row is unsound, and records the dataset's digest with each decision.
- **Business-day calendars per place**, with their holidays, for revocations counted in business days and for the
  agreements deadline engine's cooling-off periods (wave 2).
- **Each rule's last-checked date in the product**, beside every decision that used it.
- **The rules to research before they're seeded**, each with a primary source: Texas's solicitation hours since SB 140
  (September 1, 2025), Connecticut's and Washington's windows, other states' do-not-contact periods, and EU member
  states' retention for invoices.
- **Decisions stored with their rules.** The contact gate (wave 1) keeps each send's and each skip's `Applied` with it.

**Waits on:** the contact gate, for the decision records; the rest, nothing.

### The consent manager on public pages

The [consent manager](../../web/docs/content/docs/design-system/components/consent-manager.mdx) is built in
`@harbinger/ui`: its store, the banner, the preference center, gated slots, the "Do Not Sell or Share" link, Global
Privacy Control and a mode for pages for children. What finishes it, in wave 1:

- **Notices by place.** The page's server finds the visitor's place (the edge's country and region) and asks the
  jurisdiction rules which notices a public page needs there, passing them as `notices`; today every page gets every
  notice.
- **The ledger.** `onChange`'s evidence goes to the consent ledger, with the page or form, the IP address and the user
  agent the server adds, under the workspace's tenant.
- **The portal and public forms** wrap their pages in it, and their Content-Security-Policy allows a gated tag's host
  only once the workspace adds it.
- **Asking again** no sooner than 12 months after a visitor opted out, and the preference center's text translated
  with the rest of a workspace's public content.

**Waits on:** the consent ledger and the portal, in wave 1.

### Imports from spreadsheets and other systems

A workspace's import takes a Harbinger archive today
([import and export](import-and-export.md#importers-from-other-systems)). Two more sources feed the same seam: a
spreadsheet mapped onto an object's fields, and an importer that reads another system's export and writes Harbinger's
archive, so both come through the same dry run, ledger and undo.

**Waits on:** objects and fields, which the spreadsheet import maps onto.

### Exports and imports past one page in settings

The import and export page lists a workspace's latest exports and imports, one page each. The API pages both, and
the page follows its next link once a workspace has more than a page of them.

**Waits on:** nothing; it's small.

### Retention and legal hold past wave 0

[Retention and legal hold](compliance.md#retention-and-legal-hold) cover the platform's kept data: the security log,
webhook deliveries, the usage ledger and sessions. What comes next, each additive to the policies and the holds:

- **Holds narrower than a kind**: one person's data, or a stretch of time. A sweep reads a hold as covering its whole
  kind until it knows how to narrow it, so a narrower hold only ever keeps less.
- **Holds in the app**: a page in a workspace's settings to place, list and release them. Today they're the API's.
- **A hold placed during another service's batch.** The security log's batch and placing a hold take one lock, so a
  hold keeps everything from the moment it's placed. Webhooks' and billing's sweeps ask for the holds before each
  batch of 500 over HTTP, so a hold placed while one of their batches runs takes effect from their next batch. Closing
  it takes a hold's placement waiting on every service's batch in flight (a lease each sweep takes and placing
  awaits).
- **Anonymizing** as a policy's action beside removing, for records whose existence must stay (wave 1, with
  retention per object and privacy requests).
- **A workspace keeping longer**: its own retention per kind, past the platform's, which is how audit history past 90
  days is sold and metered ([Pricing](../product/pricing.md#platform-rates)).
- **A workspace's place.** No workspace has one yet, so every jurisdiction's minimum applies to its usage events.
  Once it has one, its minimums are its place's.
- **The security log in each service's schema** ([the tables each service keeps](events.md#the-tables-each-service-keeps)):
  its retention moves with it, each service sweeping its own copy with the same policy.
- **Holds read by apps that write data**: an app with kept data asks for holds with `legal-holds:read`. Placing or
  releasing one stays a person's, in a session.

**Waits on:** retention per object and privacy requests (wave 1) for anonymizing and person holds; Pricing's meter
for longer retention; the rest, nothing.

### Contacts and Scheduling on the connectors

The connectors expose the seams: Scheduling asks `connectors/client` for members' busy times and puts its bookings on
their calendars by their own IDs, and a contacts import hands its people to Contacts through `ContactsImporter`. Neither
service exists yet, so a contacts import previews only. Each wires its client in `cmd/harbinger` when it lands.

**Waits on:** Contacts and Scheduling.

### A member's accounts removed as they leave

A member's linked accounts go once they've left the workspace, asked about at each sync
([connectors](connectors.md#the-registry)), so within minutes, and only for connections that sync. Once followers can
read tenants' events, the connectors service follows `workspace.member.removed` and removes them as the event arrives,
whatever they do.

**Waits on:** the events' consumer side ([events](events.md#delivery-plan)).

### Calendars beyond the main one

Sync reads and writes a member's main calendar. Members with several (a work and a team calendar) choose which block
their availability and which receives entries; a recurring series beyond the 120-day window, and a member's own time
zone for all-day events on Graph, follow.

**Waits on:** nothing.

### The providers' verification

Google verifies an app asking for sensitive scopes (calendar events, contacts) before people outside its test users
connect without a warning; Microsoft marks a publisher verified. Both need the production app's home page, privacy
policy and a demonstration video.

**Waits on:** the production OAuth apps.

### Connectors' tombstones expire

The connectors' tombstones (connections, busy times, calendar entries) are kept, not yet purged after the 30-day sync
window, and a cursor older than it isn't yet 410 ([offline-ready writes](architecture.md#offline-ready-writes)). A
daily job per workspace purges them, and the feeds refuse a cursor from before the oldest kept.

**Waits on:** nothing.

### Payments and Invoicing, what's next

[Payments](../../services/payments/README.md) takes money through a workspace's own provider account, test mode
only, and [Invoicing](../../services/invoicing/README.md) bills through it. Left for after their first use:

- **Live mode.** Accept live keys once an owner has reviewed going live: the account's mode, a live webhook, and a
  check that a test key never charges a live customer.
- **Payment links.** An invoice's link to pay it on a hosted page, sent with the invoice.
- **The connector card.** Stripe is still a planned connector in the integrations list; connect it there, opening
  Payments' account settings, with its test.
- **A tax provider.** The tax contract (`internal/tax`) has one provider, the workspace's own rates; a hosted tax
  service plugs in behind it.
- **Sending invoices.** A document and an email per invoice, through generated documents, in the customer's language.
- **Changes feeds** for tax rates and customers' autopay, and the invoicing parts of a workspace's export.

**Waits on:** nothing.

### Application records, the rest

[Application records](../../services/applicationrecords/README.md) keeps records append-only, checks each against
its jurisdiction's required fields, and reports a jurisdiction's records as CSV; technicians record them from a stop on
My day, and the office lists, corrects and reports them. Still to come:

- **Jurisdictions in the app.** A page in the workspace's settings to add, change and delete its jurisdictions (the
  code, the name, the required fields and the retention): today they're made through the API.
- **Jurisdiction templates per region.** A starting set of jurisdictions a workspace adds with a click (its code,
  name, required fields and retention), kept as data in the repository and reviewed per region, never as code that
  checks records.
- **Retention purge.** A job per workspace removing records older than their jurisdiction's `retention_years` (from
  `applied_at`), with a chain removed only once its latest is past it, and never one under a legal hold. It needs a
  way past the append-only trigger for the job alone (a role of its own, or a function owned by the migration role),
  and a security log entry for each purge.
- **Checks against the label.** A product's label version (its rate range, sites and restricted-use status) on its
  catalog item, and the form warning or refusing an off-label rate as it's entered, with the override and its reason
  kept on the record.
- **What [offline-ready writes](architecture.md#offline-ready-writes) have still to come** for every service: the
  batch endpoint the phone app's queue replays through, and 410 for a jurisdictions feed cursor older than the
  tombstone window, once they're in the platform.

**Waits on:** nothing for the jurisdictions' page; the catalog's label versions for the checks; nothing for the purge
but its design.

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

### The client's location, for evidence

Audit events keep the client's address and its approximate location beside it, as the privacy policy says, placed as
quote acceptances and consents are ([the client's location](architecture.md#requests), `internal/geoip`). Keep both
only as long as the audit history (90 days included, longer when a workspace pays for it,
[Pricing](../product/pricing.md)).

**Waits on:** the audit log itself. The security log keeps only a hash of the client's network, and stays that way.

### Signatures: ours, or a provider's

A quote is signed in our own ceremony, and its evidence is kept: consent to electronic records as its own record,
given before the acceptance relying on it, and the quote as shown and as signed, rendered by the documents service into
archival, accessible PDFs and kept in Files write-once, each with its hash
([Quotes](../../services/quotes/README.md#the-documents-kept), [documents](../../services/documents/README.md)).
What's left:

- **A provider instead of our ceremony.** A workspace connects an e-signature provider, per document type: the
  provider runs the signing, completion is confirmed from its API or a verified webhook, never the browser's
  redirect, and the sealed document and its certificate are copied into Files straight away
  ([electronic signatures](https://www.syntaqx.com/docs/compliance/electronic-signatures#buy-the-ceremony)). Either
  way the evidence is the same list. The contract a provider implements is the documents service's
  ([the provider seam](forms-portal-documents.md#the-provider-seam)), and its connection a connector's: the
  providers are listed among the planned connectors, under signatures, with a Test like every connection's.
- **The PDF, sealed.** The kept documents are PDF/A-2a and PDF/UA-1, with their hashes recorded. Sealing the signed
  copy with the install's document-sealing key and a trusted timestamp, so any PDF reader shows it hasn't changed,
  is the documents service's next piece ([the completed document](forms-portal-documents.md#the-completed-document)).
- **Envelopes, then the provider contract.** The contract a provider implements is in terms of envelopes (documents
  sent for signature to recipients, with an audit trail), which the documents service doesn't have yet: envelopes and
  our own signing on them come first, then the contract as a connector kind, with our own ceremony as its default.
- **A standing consent.** Each acceptance records the consent it relied on. A standing consent per customer, which
  later electronic notices rely on, and recording its withdrawal, are the consent ledger's.
- **Delivering the signed copy** to the customer's own address, through Messaging, once Quotes sends mail.

**Waits on:** the documents service's envelopes, for the provider contract, and its sealing; the consent ledger.
