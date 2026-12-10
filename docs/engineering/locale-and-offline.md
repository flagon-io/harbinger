---
title: Locale and offline sync
description: >-
  How Harbinger speaks each person's language and formats, keeps translations as data and draws right to left; and
  the offline sync contract the core owns: devices, sync sets, changes since a cursor, commands with IDs made on the
  device, conflict rules by field type, attachments, and what the API offers from day one.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: nothing here is built yet. It settles two capabilities
[Universal capabilities](../product/universal-capabilities.md) names as the core's, under
[running it](../product/core-and-apps.md#the-core): [language and locale](../product/universal-capabilities.md#language-and-locale),
and the [offline sync contract](../product/universal-capabilities.md#in-the-field-and-offline) that wave 3's field app
needs. Both are hard to add later, for the same reason: they touch every string and every write, and an API built
without them has to be gone through again, operation by operation. Every rule in [AGENTS.md](../../AGENTS.md) applies;
the values this page formats and merges (dates, local times, amounts, addresses) are defined in
[Time, place and money](time-place-money.md), and the field types are [objects and fields](objects-and-fields.md#the-field-types)'
list, which this page doesn't repeat.

## The decisions

1. **Data stays canonical; text and formats are chosen at the edge.** The API sends values (instants, minor units,
   codes), never text formatted for one reader. A person's language and locale decide how they're drawn, in the web
   apps, the phone app, emails and documents ([locale](#locale)).
2. **Three people's languages, kept apart**: the member's, for the product; the recipient's, for what a workspace
   sends; and the workspace's, the default for both ([whose language](#whose-language)).
3. **Translations are data.** Every label an app registers and every text a workspace writes is a localized text: one
   value per language, with a fallback, versioned with the definition it belongs to
   ([translations as data](#translations-as-data)).
4. **Right to left from the start**: logical properties only, enforced by lint, and `dir` from the locale
   ([right to left](#right-to-left)).
5. **Offline is a contract every object keeps**, in a new core service, `sync`: a device holds the records of the
   **sync sets** apps declare, pulls what changed since a cursor, and pushes **commands** in order, as batches
   ([offline sync](#offline-sync)). It's built on the [offline-ready writes](architecture.md#offline-ready-writes) every
   service already follows.
6. **Changes come from the objects' changes feeds.** A device's cursor holds a cursor of each object's feed; its
   set's filter, as the device's person, decides what the device may hold ([pulling changes](#pulling-changes)).
7. **IDs are made on the device**, as TypeIDs, and are final from birth: a record made offline is referred to by its
   real ID everywhere at once ([IDs made on the device](#ids-made-on-the-device)).
8. **Conflicts are settled field by field, by the field's type**, the server deciding, the losing edit kept and shown;
   state transitions are checked, and those that fail go to a review queue with an owner
   ([conflicts](#conflicts)).
9. **Attachments travel on a lane of their own**, resumable, referred to by ID before their bytes arrive
   ([attachments](#attachments)).
10. **The API offers ten things from day one**, so offline is never retrofitted ([what the API offers from day
    one](#what-the-api-offers-from-day-one)).

## Locale

### Whose language

| Whose               | What it decides                                                                                  | Where it's kept                                       | Chosen by                                                                                        |
| ------------------- | ------------------------------------------------------------------------------------------------ | ----------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| **The member's**    | The product's language and formats for that person: the app, the phone app, their notifications. | identity, on the person, with their time zone.        | Them. At sign-up from the browser's `Accept-Language`, then their own choice, which always wins. |
| **The recipient's** | What a workspace sends someone outside: messages, documents, the portal, forms.                  | On the endpoint, the contact or the external account. | The recipient, or the workspace for them; else the workspace's.                                  |
| **The workspace's** | The default for both, and the languages it serves its customers in.                              | tenants, in the workspace's settings.                 | Its owners and admins.                                                                           |

A **language** is a BCP 47 tag (`es`, `pt-BR`, `ar`). A **locale** adds what formats follow from where a person is
(`en-US`, `en-GB`, `de-CH`): the language and a region, defaulting the region from the person's time zone where
they don't say. A member may override a locale's defaults (the first day of the week, a 24-hour clock) without
changing their language. A region's format never implies a currency: a German reader billed in dollars sees
dollars.

**Fallback** is the same everywhere: the language asked for, then its parent (`pt-BR`, then `pt`), then the
workspace's language, then English, which every string Harbinger ships has.

### Formats

Dates, times, numbers, amounts, quantities, lists, relative times and addresses are formatted **at the edge, for one
reader**, from the Unicode CLDR's data: in the web apps and the phone app by the platform's `Intl`, and in Go (emails,
documents, notifications) by the Go project's own text packages, from the same CLDR version, pinned and updated
together. A test renders a set of values in a set of locales on both sides and fails if they differ.

- **The API is locale-free.** Every value is canonical, as [Time, place and money](time-place-money.md) writes it:
  an instant in UTC, an amount in minor units with its currency, an address in parts. Nothing the API answers was
  formatted for someone; a client never parses a formatted value back.
- **Times are shown in the reader's zone**, with the place's zone beside a local time that isn't theirs.
- **Amounts by their own currency and the reader's locale**: `1.234,56 $` for a German reader of a dollar invoice.
- **Addresses in the country's order**, from the address-format data, whatever the reader's locale.
- **Names are one field**, as people write them, never split into given and family names the core would have to
  guess, and never refused for an apostrophe, a space or a script.
- **Sorting text** in lists uses Postgres's ICU root collation, the same for everyone, so a cursor's order never
  depends on who asked; locale-aware order is for what's sorted on screen.
- **Text is normalized to NFC** wherever it's compared or used as a key (a match key, a tag, a search's terms).

### What's translated, and what never is

Translated: what people read. Labels, messages, templates, notifications, help, errors' `message`.

Never translated, so code, support and search keep working across languages: API field names, enum values, event
types, scopes, keys, error shapes, log lines, URLs' paths, TypeIDs' prefixes, and the names Harbinger and its apps
carry.

**The API's errors** answer in the request's `Accept-Language` among the languages the product ships, with
`Content-Language` saying which, English by default. The shape (`{"message", "errors"}`) and its field paths never
change with it, so a client that reads the fields never cares.

### The product's own text

Every string the product shows lives in a **message catalog**, keyed by meaning (`invitations.accept.button`), never
inline. Messages use **ICU MessageFormat**, so plurals, gender and other variants are the translator's to write in
each language, and a sentence is always one message with placeholders, never fragments joined in code.

- **The web apps** keep their catalogs beside their code, one file per language, loaded per route; a test fails on a
  key used but not in English, and on English text in a component outside a catalog.
- **Go** keeps its catalogs per service, for emails, notifications, the API's errors and documents, in the same
  syntax.
- **A pseudo-locale in CI.** The accessibility harness ([accessibility checks](accessibility.md)) runs each page again
  in a pseudo-locale that accents every letter and pads each string by 40%, and in a right-to-left one: text that
  never went through a catalog shows unaccented, text clipped by a fixed width shows cut, and a layout that assumed
  left to right shows broken. They fail the build before a translator ever sees the string.
- **Translations are reviewed changes** to the catalogs, by people or by a machine whose output a person checks, and a
  language ships in the product only when all of it is translated.

### Translations as data

What apps and workspaces define is text too, and it's translated as data, not in catalogs:

```json
{ "default": "en", "values": { "en": "Visit", "es": "Visita", "ar": "زيارة" } }
```

That's a **localized text**: a value per language and the language it was written in. Objects and fields gives it
as a value its definitions use (an object's name, a field's label and help, a select's options, a pipeline's stages,
a form's questions), not a field type of its own on records, and a record's own text stays the language its author
wrote it in.

- **Apps register their labels with their translations**, in the registries ([how an app gets the
  core](../product/universal-capabilities.md#how-an-app-gets-the-core)): objects, fields, events' descriptions,
  notification types, scopes. A first-party app ships every language the product ships.
- **A workspace translates its own definitions** into the languages it serves, beside each definition, in the
  settings that edit it. Translations are part of the definition, so they're versioned, exported and installed with
  it as [configuration as versioned data](../product/universal-capabilities.md#configuration-is-versioned-data) asks:
  a configured app or a bundle carries its translations.
- **Machine translation is an AI step**, offered beside each untranslated value, metered as all AI is, and marked as
  machine-made until a person accepts it.
- **Missing translations fall back** by [the order above](#whose-language), and a workspace's settings list what's
  missing, per language.

### What a workspace sends

A workspace's customer-facing text (message and document templates, forms, portal pages, its knowledge base's public
pages) has a **variant per language it serves**:

- A message is rendered in the **recipient's language**, falling back by the order above; the variant used is
  recorded on the message, with the template's version.
- **A document keeps the language it was made in.** An invoice sent in Spanish is a Spanish invoice; sending it again
  sends that one, and a copy in another language is a new rendering of the same record, marked as such.
- **Forms and the portal** follow the visitor's choice, then `Accept-Language`, among the workspace's languages, with
  a switch on every page, the choice kept for the visitor; public pages carry the language in their path
  (`/es/...`) so each version can be shared and found.
- **Consent text is versioned per language**, and the [consent ledger](../product/universal-capabilities.md#the-capabilities-that-carry-it)
  records which language and version someone agreed to.

### Right to left

Arabic, Hebrew, Persian and Urdu read right to left, and the layout mirrors with them.

- **Logical properties only**, in our files: `ms-`, `me-`, `ps-`, `pe-`, `start-`, `end-`, `text-start` and
  `text-end` in Tailwind, never `ml-`, `mr-`, `left-` or `text-left`. ESLint refuses a physical one beside the rules
  that keep classes canonical (`web/config/eslint.tailwind.mjs`). shadcn's files stay as its CLI writes them; where
  one mirrors wrongly, the fix is ours, marked as a shadcn override with its canary, as
  [the rule](../design/shadcn.md) has it.
- **`dir` comes from the locale**, on `<html>`, set by the server, so the first paint is already mirrored.
- **Icons with a direction mirror** (back, forward, a progress bar); logos, media controls, numbers, code and
  identifiers don't.
- **What people typed is isolated**: a name or a note in the other direction is wrapped (`dir="auto"`, `<bdi>`), so it
  can't reorder the text around it. Emails and documents do the same.

### Which languages first

English at launch, in the product. A workspace's customer-facing text is in any language from the start, since it's
the workspace's own data, and the product's formats follow any locale CLDR has. The product's next language is
chosen by demand; with field operations first among the archetypes and its businesses' crews and customers in mind,
Spanish is the expected second. Until a language is complete it isn't offered.

## Offline sync

People in the field work with weak signal or none. The phone works **offline first**: every screen reads a local
store and every action writes to it, and a background process makes the store and the server agree again. The network
makes it faster, never possible.

![A phone keeps a local store, an outbox and an upload lane. Its commands go over HTTPS as batches, which the edge hands to the owner of each record in process, as the phone's person; the owners' changes feeds, through sync, give the changes the phone pulls back into its store; photos and files go straight to the files bucket on their own lane](diagrams/offline-sync.svg)

### Devices

A **device** is one install of the phone app for one person (TypeID `device`), registered when they sign in on it,
with its platform, its app's version and its push token. Signing in needs a signal; after that, the session lives in
the platform's keystore for as long as the session does.

- **The local store is encrypted**, with a key the platform's keystore holds, and the app locks behind the phone's own
  passcode or biometrics, which never leave the phone.
- **Wiping.** Removing a member from a workspace, revoking a device or a session, or a workspace's admin wiping a lost
  phone, marks the device; its next contact, of any kind, answers 401 with the instruction to wipe, and the app
  deletes that workspace's store and outbox. A device that never makes contact again holds data no older than its
  sets' limit, below.
- **Data ages out.** Each sync set says how long its data may be used without contact (72 hours by default); past
  that, the app locks the set's screens until it syncs, keeping its outbox. Records leave the store when they leave
  the set's scope.
- **Versions are a window.** The API keeps a window of app versions it takes commands from; an app older than it is
  answered 426 with how to update, and keeps its outbox until it has.
- **Push wakes it.** A change for a device's sets sends a silent push, through the push provider contract, carrying
  nothing but "sync": the app then pulls, the way any wake does.
- Workspace admins see each device: its person, its app's version, its last sync, how many commands wait, and any
  that failed.

### Sync sets

What a device holds is a **sync set**, a definition an app registers (its offline data set, in the registries) or a
workspace configures:

```json
{
  "key": "fieldservice.my-route",
  "objects": [
    {
      "object": "fieldservice.visit",
      "filter": {
        "and": [
          { "field": "assignee", "op": "eq", "value": "$me" },
          { "field": "starts_on", "op": "between", "value": ["$today-1", "$today+3"] }
        ]
      }
    }
  ],
  "related": [{ "from": "fieldservice.visit", "via": ["place", "customer", "assets"], "depth": 2 }],
  "reference": ["catalog.price-book", "inspections.form-definitions", "places.rules", "places.calendars"],
  "offline_limit": "PT72H"
}
```

- **Its scope is a filter in the one filter language**, with the device's person (`$me`) and relative dates, over one
  or more objects, and the records related to them to a depth. A configured app declares one with no code.
- **Scope is a security boundary.** The server works out what a device may hold by asking each owner's list operation
  as the device's person, so the device holds nothing they couldn't read through the API, restricted fields stay out
  as they do everywhere, and a permission taken away takes the records with it at the next sync. A phone is lost far
  more often than a server is breached: a set holds what a day's work needs, never a whole customer list.
- **Reference material** is what the work is done with: a price book, rates, units, form definitions, labels in the
  person's language, the calendars and rules of the places in scope. It's synced as versioned snapshots, and
  everything recorded offline names the versions it used ([reference material](#reference-material)).

### Pulling changes

`GET /workspaces/{workspaceId}/devices/{deviceId}/changes` answers, for every set the device holds, what changed since
its cursor:

```json
[
  { "op": "upsert", "object": "fieldservice.visit", "record": { "id": "visit_01kc...", "version": 14, "...": "..." } },
  { "op": "remove", "object": "fieldservice.visit", "id": "visit_01kb...", "reason": "out_of_scope" }
]
```

- **The cursor holds a cursor of each object's changes feed**, opaque to the device. Every object has its feed
  ([offline-ready writes](architecture.md#offline-ready-writes), rule 4), ordered by the transactions that wrote its
  rows and stable under concurrent writes, so nothing committed later appears behind a cursor; `sync` only composes
  them.
- **What changed is the feeds'; what the device may hold is the owner's answer.** `sync` reads each set object's feed
  after its cursor through the owner's client, as the device's person, and asks the owner's list operation for those
  records under the set's filter. Those it returns are upserts, at their current version; tombstones, and those it
  doesn't return, are removes: deleted, or out of scope, or no longer theirs to see.
- **A reconcile** answers what a feed can't: scope that moves with time ("today's visits", at midnight), a
  permission changed, a set's definition changed. The first pull of each day, and the first after any of those, sends
  the IDs and versions of everything in scope, paged, and the device drops what it holds that isn't listed and
  fetches what it lacks.
- **A cursor older than the sync window** (30 days, as long as tombstones are kept) is 410: the device takes the set
  again from the start, a snapshot paged by the owners' list operations, and keeps its outbox, which nothing about a
  snapshot touches.
- **It's a list in the house style**: the bare array, paged by cursor, the next page in `Link`. A feed has no last
  page: an empty page means the device is caught up, and its `Link` is where to ask next time.

### Pushing commands

What a person does offline is recorded as a **command**, not a changed row: "completed this visit at 14:02 with these
readings", not "set `status` to `completed`". A command carries intent, so the server can check it against what's
true now, accept it, accept it with a note, or hand it to a person; a changed row can only overwrite.

Every action writes the local store and appends a command to the outbox in **one local transaction**: the device's own
outbox, as each service has [its own](events.md#the-outbox). A command is a request to its owner's own operation, and
the outbox drains in order as batches, `POST /workspaces/{workspaceId}/batches`
([offline-ready writes](architecture.md#offline-ready-writes), rule 6), the same endpoint any client replays a queue
with:

```json
{
  "requests": [
    {
      "id": "cmd_01kc6m...",
      "method": "PATCH",
      "path": "/workspaces/wks_01kc.../fieldservice/visits/visit_01kc54...",
      "base_version": 12,
      "base": { "notes": "Gate on the left." },
      "recorded_at": "2026-12-10T21:02:11Z",
      "depends_on": ["cmd_01kc6k..."],
      "body": { "notes": "Gate on the left. Dog is friendly." }
    }
  ]
}
```

- **Generic commands work for every object**, an app's or a custom object, with no code: its create (with the ID the
  device made), its merge patch (each field carrying the value the device last saw, in `base`) and its delete. So a
  configured app works offline the day it's installed.
- **Commands of intent** are for what's more than a field's change: completing a visit, consuming stock. Each is its
  owner's own action operation (`POST .../visits/{visitId}/complete`), with its schema, the scope it needs and its
  conflict rule, and says it can be queued (`x-harbinger-offline: queue`).
- **The command's ID is its idempotency key**, a TypeID (`cmd`) made on the device. Keys sent from a device are kept 30
  days, the sync window, longer than other callers', so a device that sends again a week later, never having heard
  the answer, gets the answer rather than a second change.
- **Order is kept per subject.** Requests run in the batch's order; one naming another in `depends_on` (the device
  adds them for the same record, and for a record made by an earlier command) is skipped with 424 while that one
  fails, and commands about other records carry on. A failed command is never retried on its own: it stays, visible,
  until it's fixed or discarded.
- **Each command gets its own answer**: applied, with the new version; applied with the fields where the server's value
  stood listed; 409, a transition no longer allowed, which the device files with `sync` as a conflict for a person
  ([the review queue](#the-review-queue)); rejected, in the one error shape (forbidden, invalid, not found); or 424,
  behind a command that failed. The device deletes a command only once it's answered, then pulls the versions it
  produced.
- **Each pull reports the outbox**: how many commands wait and which failed, so a workspace's admins see it per
  device.
- **The person sees the queue**: "3 changes waiting", and which failed and why. An outbox nobody can see turns every
  sync problem into "I did it and the system lost it".

### IDs made on the device

A record made offline gets its ID on the device: a TypeID of its object's prefix over a UUIDv7, as
[IDs](architecture.md#ids) are everywhere. It's the record's ID from birth, used at once by the records that refer to
it, offline and on the server, so nothing maps temporary IDs to real ones, and a command that refers to a record made
by an earlier one needs nothing rewritten.

- **Every create in the API takes an optional `id`**, of its own type
  ([offline-ready writes](architecture.md#offline-ready-writes), rule 1): the same create sent again answers the
  record as it is, and another create naming an ID that's taken is 409.
- **A device's clock is in its IDs**, and isn't trusted for anything but making them unique: no order, no deadline and
  no value rests on the time inside an ID.
- **Numbers aren't made on the device.** A gapless number (`INV-2027-00042`) is taken on the server when the record
  arrives, in the same transaction ([numbering](../product/universal-capabilities.md#identifiers-and-numbering)); until
  then the phone shows the record as "number pending".

### Conflicts

A conflict is two changes to the same field since the version the device saw. Fields changed on only one side never
conflict: the device's changes are applied field by field over the server's. Where both changed a field, its type
decides, unless the field or the command says otherwise:

| Field type                                                                                                                                                       | When both sides changed it                                                                                                                                                                      |
| ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Text, number, decimal, percentage, boolean, select, date, date and time, duration, email, phone, URL, money, rate, quantity, reference, member, team, recurrence | **The server's value stands.** The device's is kept on the conflict, shown to the person who made it, and in the record's history.                                                              |
| Address, geo point, area                                                                                                                                         | The same, the whole value at once: half of one address and half of another is neither.                                                                                                          |
| Long text, rich text                                                                                                                                             | **Merged by paragraph** against the value the device saw, when the edits don't touch the same paragraph; otherwise the server's stands and the device's is kept, as above.                      |
| Multi-select, tags, files, associations                                                                                                                          | **Set operations**: the device sends what it added and removed, and both sides' apply. Never a conflict.                                                                                        |
| Number or quantity declared additive                                                                                                                             | **Deltas**: the device sends what it added (two more used), and both apply. Never a conflict.                                                                                                   |
| Status                                                                                                                                                           | **The transition is checked**, from the server's current stage: allowed, it's applied; not allowed (completing a visit the office cancelled), it goes to the [review queue](#the-review-queue). |
| Effective-dated                                                                                                                                                  | Each change is a value from its date; they conflict only on the same date, and then as their type does.                                                                                         |
| Annotated plan                                                                                                                                                   | Annotations merge as a set by their IDs; one annotation changed on both sides is settled as text is.                                                                                            |
| Computed                                                                                                                                                         | Never written by anyone; a device's value is ignored.                                                                                                                                           |

Three rules sit over the table:

- **Facts from the field win.** A field or an object may be marked a **fact** (an arrival, a reading, a photo, a
  signature, a material applied, a payment taken, a time punch): the device's value is recorded whatever happened
  meanwhile, and what moved on the server (the visit reassigned) is what gets fixed. A
  [regulated record](../product/universal-capabilities.md#audit-and-compliance) is append-only, so it's always a fact:
  a material applied is never lost.
- **Plans from the office win.** Schedules, assignments, route order, prices and permissions are the server's, and the
  device takes them on its next pull. A reschedule made on the phone loses to dispatch's, as the capability asks, and
  says so on the phone.
- **Fields that only make sense together conflict together.** A field group (a start and an end, an arrival window's
  bounds) changed on both sides is one conflict, settled as one value.

A command on a record deleted meanwhile is a conflict for review, unless it's a fact, which is recorded and the
deletion flagged. A command its person may no longer run (a permission taken away offline) is rejected, and kept on
the phone, readable and exportable, so nothing done is lost without a trace.

### The review queue

Conflicts that need a person (a failed transition, a change to a deleted record) are records of the `sync` service
(TypeID `conflict`): the subject, the command, both sides and the value they started from, the rule that sent it
there, who made each change, and who's to settle it, by default the record's owner, or a queue an object's settings
name. It's settled by keeping the server's side, taking the device's, or editing, and the resolution, who made it and
when go into the record's history. `sync.conflict.opened` and `sync.conflict.resolved` are events like any other, so a
workflow can route or escalate them.

Every conflict, settled automatically or not, is logged with both sides and the rule, so when a customer says the work
was done and the system says otherwise, there's a first place to look.

### Two clocks

Every command carries two times: `recorded_at`, when the person did it, by the device's clock, and the server's
`received_at`. Both are kept in the record's history, and neither ever replaces the other: a
material applied at 2:02 and synced at 6:40 was applied at 2:02, and 6:40 explains why the office saw it late.

Devices' clocks drift and people change them. Each sync measures the device's offset from the server, from four
timestamps (sent, received, answered, back) as network time does, and keeps it with that session's commands, so a
device hours out is flagged and a corrected time can be derived. Nothing that grants value, ends a window or meets a
deadline is decided by the device's clock: those are the server's.

The same two clocks reach the API for every caller: a write may carry `Harbinger-Recorded-At`, an instant, and history
keeps it beside the time the change arrived.

### Attachments

Photos, signatures, scans and voice notes travel on **a lane of their own**, so a two-hundred-byte status change never
waits behind a 12 MB photo:

- **The file's ID is made on the device**, and the command that uses it ("visit completed, photos A, B and C") syncs
  at once. The record shows each file as pending until its bytes arrive.
- **Uploads go the way every upload does** ([uploading](records-life.md#uploading)): the device makes the file, with
  the ID it already gave it and its SHA-256, puts the bytes straight into the bucket, and completes it. A large file
  goes in presigned parts, and an interrupted one asks which parts arrived and puts the rest. The bytes never pass
  through the API, and a corrupted file is refused by its hash.
- **On the platform's background transfer**, where the phone has one, so uploads continue while the app is closed:
  the file is written to the device's disk first, since only uploads from a file survive the app exiting.
- **When and where a photo was taken** are its fact, sent with it by the device's clock, kept as the version's
  fields and never in its preview, as [files](records-life.md#checking-previews-and-links) keep them.
- Files pending for longer than their set's limit are flagged to the person and to the workspace's admins.

### Reference material

Prices change and phones are offline, so reference material is synced as **versioned snapshots**, and everything
made from it says which version:

- **A line quoted offline records the price book's version and price** it came from. When it arrives, a price the
  customer signed is honored (the signed document is the agreement) and a difference from today's price is flagged,
  never silently repriced.
- **A form filled offline is bound to its definition's version**, so a change to the form next month never
  reinterprets last month's answers. Its required and conditional fields are checked on the phone, and again on the
  server.
- **Tax shown offline is an estimate**, labelled as one, from the cached rates; the tax charged comes from the server
  when the document is finalized ([tax](time-place-money.md#tax)).
- **Place rules and calendars** for the places in scope are checked on the phone before acting, and again on the
  server ([place rules](time-place-money.md#calendars-per-place-disruptions-and-place-rules)).

### What stays online

Some things depend on what only the server knows now, and can't be done offline. Each operation says whether it can be
queued, in its OpenAPI document (`x-harbinger-offline: queue` or `online`), and the phone shows which actions need a
signal:

- **Authorizing a payment.** A card taken offline, where the payment provider allows it, is its own state, captured
  and not authorized, under a limit per workspace, never shown as paid ([money](time-place-money.md#money)).
- **Claims on what's scarce**: a booking's slot, stock reserved, a unique name. Offline, it's an intent, confirmed when
  the device is back, and the person is told it's pending.
- **Signing in, and changing anyone's access.** A device keeps its session; it can't grant itself more.
- **Anything that grants value on the client's word**: a refund, a credit, stored value.
- **Sending to people outside.** A message written offline is queued, and passes the
  [contact gate](../product/universal-capabilities.md#the-capabilities-that-carry-it) when it's sent, quiet hours
  included, at the time it goes, not the time it was written.

### The phone app

The phone app is **native**: React Native, with native modules for what offline rests on (the local database, the
outbox, background sync and transfers, the camera, payments and peripherals). A progressive web app is the wrong
default for work offline for days: background sync isn't available in every browser, and a browser may evict a site's
storage. The signed-in web app (`app.`) stays online, with a small queue only while a page is open.

- **The local store is SQLite**, a table per object made from the object's registered schema, with the fields its
  sets filter on as columns, the rest as JSON; the outbox and the files waiting are tables beside them.
- **Its schema changes are forward-only** and run on every device, so each ships behind a switch the server can turn
  off.
- **The app shell is the core's**, as [Core and apps](../product/core-and-apps.md#the-core) has it: apps add screens to
  it through the same objects, views and extension points as on the web, drawn from their schemas.

## What the API offers from day one

Offline can't be retrofitted, because what it needs is in every operation. So from the first object, before the phone
app exists, every service follows the [offline-ready writes](architecture.md#offline-ready-writes): IDs made by the
caller, an `Idempotency-Key` on every write, a `version` with `If-Match` and conflict rules by type, a changes feed per
object with soft deletes, the server's clock with `Harbinger-Recorded-At` beside it, batches, and each object
append-only or mergeable. Beside those, this design adds three:

1. **Every object's list operation takes the filter language**, and a list of IDs, so an owner can answer "these
   records, under this filter, as this person".
2. **Each write declares whether it can be queued** (`x-harbinger-offline: queue` or `online`).
3. **Uploads that resume**, with file IDs made by the caller ([uploading](records-life.md#uploading)).

## What this asks of other designs

- **Objects and fields:** a `version` on every record, bumped by each change; localized text for definitions' labels; fields and objects
  marked as facts, fields declared additive, and field groups; each field's conflict rule, defaulting to its type's;
  offline sets in the registries.
- **The event spine:** change events with each field's before and after, for the record's history.
- **Files** ([A record's life](records-life.md#files-and-attachments)): a file's ID made by the caller when it's
  created, and a multipart upload for any file a phone sends, whatever its size, so every one can resume.
- **Permissions:** the device's person in every owner's list operation, so a set's scope is exactly what they may
  read.

## What changes where

| Where                                                          | What changes                                                                                                                      |
| -------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------- |
| `services/identity`                                            | A person's language, locale and its overrides.                                                                                    |
| `services/tenants`                                             | The workspace's language and the languages it serves.                                                                             |
| `internal/i18n` (new)                                          | Message catalogs, ICU MessageFormat, `Accept-Language`, fallback, localized text, CLDR formatting in Go.                          |
| `internal/httpapi`                                             | Errors in the request's language with `Content-Language`; `x-harbinger-offline` on every write, checked by the house rules' test. |
| `web/config`, `web/app`, `web/www`                             | Catalogs; `dir` and `lang` from the locale; the lint refusing physical classes; the pseudo-locales in the accessibility harness.  |
| `services/sync` (new)                                          | Devices, sync sets, the device's feed and reconciles, the review queue; its events and client.                                    |
| `internal/typeid/prefixes.go`                                  | `device`, `cmd`, `conflict`.                                                                                                      |
| The phone app (new)                                            | The native shell, its local store, outbox, upload lane and wipe.                                                                  |
| [Universal capabilities](../product/universal-capabilities.md) | Language and locale, and in the field and offline, move from New to Planned, linking here.                                        |

## Delivery plan

Each is one pull request, with its tests. What the API offers from day one comes first, with the first object; the
`sync` service and the phone app come in waves 2 and 3.

1. `docs(engineering): design locale and offline sync`: this page.
2. `feat(httpapi)`: `x-harbinger-offline` on every write, a house rule the OpenAPI test checks. The
   [offline-ready writes](architecture.md#offline-ready-writes) land with the first operation that needs each.
3. `feat(web)`: logical properties in every file of ours, and the lint that refuses physical ones; `dir` and `lang`
   from the locale.
4. `feat(web)`: message catalogs in the web apps, every string moved into them, and the pseudo-locales in the
   accessibility harness.
5. `feat(i18n)`: `internal/i18n`, a person's language and locale, the workspace's languages, errors in the request's
   language, and emails rendered in their reader's.
6. `feat(objects)`: localized text on definitions, and apps' labels with their translations. With objects and fields.
7. `feat(sync)`: the service, devices and wiping, sync sets in the registries, the device's feed composed from the
   objects' changes feeds, reconciles and snapshots. Waits on objects and fields.
8. `feat(sync)`: commands of intent in the registries, device keys kept for the sync window, and the review queue.
9. `feat(mobile)`: the phone app's shell, in wave 2; its local store, outbox, upload lane and wipe, in wave 3 with
   field operations.

## Decided, and when to revisit

| Question                                   | Decision                                                                                                                                   | Revisit when                                                                                                   |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------- |
| Does the API format anything?              | No: canonical values only; formatting at the edge, from CLDR, the same version in Go and in the browsers.                                  | Never cheaply: a formatted value in a response is parsed by someone forever.                                   |
| Whose language?                            | The member's for the product, the recipient's for what's sent, the workspace's as the default; explicit choices win.                       | A setting people need that these three can't hold.                                                             |
| The API's errors?                          | Translated by `Accept-Language`; the shape never.                                                                                          | Clients matching on messages: then error codes in the shape.                                                   |
| What a workspace defines?                  | Localized text, versioned with its definition; machine translation an AI step a person accepts.                                            | Translations people need to manage apart from the definitions.                                                 |
| Right to left?                             | From the start, logical properties enforced by lint.                                                                                       | Never cheaply: retrofitting is a search through every class.                                                   |
| Which languages first?                     | English in the product at launch; customer-facing text in any language; Spanish expected next, by demand.                                  | A design partner whose people work in another language.                                                        |
| Where do changes come from?                | The objects' changes feeds, filtered by the sets' filters as the device's person.                                                          | Devices regularly offline longer than the 30-day sync window: then a longer window, or snapshots kept per set. |
| Diffs or commands?                         | Commands, replayed as batches: every object's own writes, field by field, and apps' actions of intent.                                     | Never cheaply: decide before the first phone app ships.                                                        |
| Who makes IDs?                             | The device, as TypeIDs, final from birth; numbers on the server.                                                                           | Never cheaply: every create takes an `id` from day one.                                                        |
| Conflicts?                                 | Field by field, by type; the server's value stands, the losing edit kept and shown; facts from the field win; failed transitions reviewed. | Conflicts people keep settling by hand the same way: then that becomes the field's rule.                       |
| Native or a web app?                       | Native, React Native with native modules; the web app stays online.                                                                        | Browsers giving installed web apps reliable background sync and storage everywhere.                            |
| How long may a phone work without contact? | 72 hours by default, per set; then its data locks, its outbox kept.                                                                        | Crews working longer than that out of reach, for a set that's safe to hold longer.                             |

## What we follow

From the playbook, read on 2026-12-10: strings in catalogs with ICU MessageFormat, keys by meaning, formatting at the
edge by CLDR, data kept canonical, an explicit language choice over the browser's, logical properties for right to
left, pseudo-localization in CI, identifiers never translated; and offline first with a scoped local store whose scope
is a server-side, versioned definition and a security boundary, commands rather than diffs in a device outbox written
in the change's transaction, IDs made on the device, base versions, order per entity with a failed command blocking
only what depends on it, attachments on a separate resumable lane, two clocks and the measured offset, conflicts
decided per command type and logged, facts from the field winning and plans from the office winning, state
transitions to a review queue with an owner, reference data carrying versions, and a list of what stays online.
