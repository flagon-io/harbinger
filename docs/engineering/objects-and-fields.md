---
title: Objects and fields
description: "The data model every app shares: objects, field types, custom fields, references and versioned configuration."
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: the first of [the foundation's designs](open-work.md#the-foundations-designs). It follows
[the object and field model](../product/universal-capabilities.md#the-object-and-field-model) and
[configuration is versioned data](../product/universal-capabilities.md#configuration-is-versioned-data), which the
product chose, and builds [effective dating](../product/universal-capabilities.md#effective-dating) in from the
start, since stored values can't take it on afterwards. Every rule in [AGENTS.md](../../AGENTS.md) applies. Its
[delivery plan](#delivery-plan) says what's built and what follows.

## The field types

Published first, because permissions, the filter language, search, exports and templates all read it. Each type has
one JSON form on the wire, one stored form, its settings, its filter operators and how it sorts. The catalog is
`internal/fields`' (`fields.Types()`), and the API serves it at `GET /field-types`.

| Type           | On the wire                                                                       | Settings                                                                     | Operators                                                        | Sorts by                               |
| -------------- | --------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- | ---------------------------------------------------------------- | -------------------------------------- |
| `text`         | A string on one line                                                              | `max_length` (1 to 1,000; 255 unless set)                                    | `eq` `neq` `in` `not_in` `contains` `starts_with`, emptiness     | Its text, in the workspace's collation |
| `long_text`    | A string, line breaks kept                                                        | `max_length` (up to 100,000)                                                 | `contains`, emptiness                                            | Not sortable                           |
| `rich_text`    | A string of CommonMark, raw HTML refused                                          | `max_length` (up to 100,000)                                                 | `contains`, emptiness                                            | Not sortable                           |
| `number`       | A whole JSON number, at most 2^53 − 1 either way                                  | `min`, `max`                                                                 | Comparisons                                                      | Its value                              |
| `decimal`      | A string, `"1234.50"`: at most 38 digits                                          | `scale` (0 to 10, places kept), `min`, `max`                                 | Comparisons                                                      | Its value                              |
| `percentage`   | A decimal string in percentage points: `"12.5"` is 12.5%                          | `scale`, `min`, `max`                                                        | Comparisons                                                      | Its value                              |
| `boolean`      | `true` or `false`                                                                 | None                                                                         | `eq`, emptiness                                                  | False before true                      |
| `date`         | `"2027-01-04"`, a day with no zone                                                | `min`, `max`                                                                 | Comparisons, `in_last`, `in_next`                                | Its day                                |
| `datetime`     | RFC 3339, written back in UTC: `"2027-01-04T09:30:00Z"`                           | `min`, `max`                                                                 | Comparisons, `in_last`, `in_next`                                | Its instant                            |
| `duration`     | Whole seconds, a JSON number, never negative                                      | `min`, `max`                                                                 | Comparisons                                                      | Its length                             |
| `select`       | One option's key: `"residential"`                                                 | `options` (key, label, color, archived; up to 500)                           | `eq` `neq` `in` `not_in`, emptiness                              | The options' order                     |
| `multi_select` | Option keys, a list without repeats, kept in the options' order                   | `options`, `max_selected` (up to 100)                                        | `has_any` `has_all` `has_none`, emptiness                        | Not sortable                           |
| `email`        | An address; its domain lowercased                                                 | None                                                                         | `eq` `neq` `in` `not_in` `contains` `ends_with`, emptiness       | Its text                               |
| `phone`        | E.164: `"+14155550123"`                                                           | None                                                                         | `eq` `neq` `in` `not_in` `starts_with`, emptiness                | Its digits                             |
| `url`          | An absolute `http` or `https` URL, at most 2,048 characters; its host lowercased  | None                                                                         | `eq` `contains`, emptiness                                       | Not sortable                           |
| `money`        | `{"amount": 1250, "currency": "USD"}`, minor units                                | `currency` (one), or `currencies` (a list); `min`, `max`                     | Comparisons in one currency, `currency_in`                       | Currency, then amount                  |
| `quantity`     | `{"value": "3.5", "unit": "hour"}`                                                | `unit` (one) or `units` (a list)                                             | Comparisons in one unit's dimension                              | Value, converted within its dimension  |
| `rate`         | `{"amount": "4500", "currency": "USD", "per": "hour"}`                            | `currency` or `currencies`; `per` (units)                                    | Comparisons in one currency and unit                             | Currency, unit, then amount            |
| `address`      | `{"lines": [...], "locality": …, "region": …, "postal_code": …, "country": "US"}` | `countries`                                                                  | Its parts': `country_in`, `region_in`, `eq` on each, emptiness   | Country, region, then locality         |
| `geo_point`    | Named WGS 84 fields: `{"latitude": 39.752732, "longitude": -105.000652}`          | None                                                                         | `within_distance`, `within_area`, emptiness                      | Distance from a point the query names  |
| `area`         | A GeoJSON Polygon or MultiPolygon                                                 | None (at most 10,000 positions)                                              | `contains_point`, `intersects`, emptiness                        | Not sortable                           |
| `reference`    | `{"object": "custom.project", "id": "rec_01kc…"}`                                 | `targets` (the objects it may point at), `on_delete` (`clear` or `restrict`) | `eq` `neq` `in` `not_in`, emptiness; related records' conditions | The target's display name              |
| `member`       | A member's user ID: `"user_01kc…"`                                                | None                                                                         | `eq` `neq` `in` `not_in` `is_me`, emptiness                      | The member's name                      |
| `team`         | A team's ID: `"team_01kc…"`                                                       | None                                                                         | `eq` `neq` `in` `not_in` `is_mine`, emptiness                    | The team's name                        |
| `status`       | A stage's key: `"in_progress"`                                                    | `stages` (key, label, category), `transitions`, `initial`                    | `eq` `neq` `in` `not_in` `category_in`                           | The stages' order                      |
| `recurrence`   | `{"rule": "FREQ=WEEKLY;BYDAY=MO", "starts": "2027-01-04T09:00:00", "zone": …}`    | None                                                                         | `occurs_between`, emptiness                                      | Its next occurrence                    |
| `file`         | A file's ID: `"file_01kc…"`                                                       | `accept` (media types), `max_size`                                           | Emptiness                                                        | Not sortable                           |
| `formula`      | Its result's form                                                                 | `expression`, `result` (a type)                                              | Its result's                                                     | Its result's                           |
| `rollup`       | Its result's form                                                                 | `source` (a reference or association), `aggregate`, `field`                  | Its result's                                                     | Its result's                           |

Money's amount is an integer in its currency's minor units, and a rate's an exact decimal string of minor units
([amounts](time-place-money.md#amounts)); the values of the time and place types are
[Time, place and money](time-place-money.md)'s.

"Comparisons" are `eq`, `neq`, `in`, `not_in`, `lt`, `lte`, `gt`, `gte` and `between`; "emptiness" is `is_empty` and
`is_not_empty`. Every type takes `null` for no value, and sorts empty values last, ascending or descending.

`formula` and `rollup` need [the expression language](../product/universal-capabilities.md#one-filter-and-expression-language),
and `file` the files service: their forms are fixed now, and a definition of one is refused until what it needs
exists. A renewal clock arrives as a type of its own with Agreements, in wave 3
([renewal clocks](../product/universal-capabilities.md#renewal-clocks)).

## The decisions

1. **One type system, `internal/fields`**, used by every service: each type's wire form, stored form, settings,
   validation and normalization, plain-text rendering, filter operators and sorting. A money field means the same in
   every app, filter, template, export and event.
2. **A hybrid store** ([where values live](#where-values-live)). An app's own fields are typed columns in its own
   tables; custom fields on any object are a `custom_fields` `jsonb` column on the owning row; custom objects' records
   are rows in `records`, their fields in `jsonb` too. Filterable custom values are copied, in the same transaction,
   into a typed index table the owner keeps, so a filter or a sort on one is an index scan under row-level security
   with no index made at runtime. Effective-dated values live in a table of periods beside the row, never on it.
3. **Objects are a registry** ([objects](#objects)) in a new `objects` service. A coded app declares its objects in
   its client package; a workspace's custom objects and fields, and a configured app's, are definitions stored in
   `objects`. Keys never change; labels do.
4. **Configuration is versioned data** ([versioned configuration](#configuration-is-versioned-data)). Every
   definition is a sequence of immutable versions, and every change to a workspace's configuration, one or a thousand,
   is one **revision**: numbered, attributed, exportable as a set, importable, and undone by applying an older one.
   Work that runs over time pins the revision it started on.
5. **References are an object's key and a record's ID**, checked on write against the **directory** in `records`;
   many-to-many is associations, plain labelled edges; a link with fields is a link object
   ([references](#references-associations-and-the-directory)).
6. **Effective dating is bitemporal** ([effective dating](#effective-dating)): a dated field keeps its value by
   period, and every period by when it was believed, so an update from a date and a correction of the past are told
   apart, and any record reads as of any day, as known at any time.
7. **Numbers are taken in the record's transaction** ([numbering](#numbering)), gapless by a counter row's lock where
   the format asks for it, and from the same counter outside the transaction otherwise.
8. **External IDs are a crosswalk the owner keeps** ([external IDs](#external-ids)), so imports and syncs update
   rather than duplicate.
9. **Every object's changes are the core's `record.*` events** ([change events](#change-events)), carrying each
   changed field's before and after, in [the envelope](events.md#the-envelope) the event spine defines.

## Where values live

### The four places

| Values                                         | Stored                                                                | Why                                                                                                                         |
| ---------------------------------------------- | --------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| A coded app's own fields                       | Typed columns in its own table (`numeric`, `date`, `uuid`, `text`…)   | Constraints, foreign keys within the service, plain indexes and sqlc's types: an app's fields are its schema.               |
| Custom fields on any object, an app's included | `custom_fields jsonb NOT NULL DEFAULT '{}'` on the owning row, by key | One row and one transaction with the record's own fields; no side table another service owns; no DDL per workspace.         |
| Custom objects' and configured apps' records   | `records.records`, every field in its `fields jsonb`                  | A workspace's objects can't have tables of their own: the app role makes no tables, and 100,000 workspaces can't have them. |
| Effective-dated values, of any of the above    | `<schema>.field_periods`, a platform component, beside the row        | A value with periods and two kinds of time isn't one value; keeping it off the row keeps every other read simple.           |

A `jsonb` value is the type's **stored form**, which `internal/fields` alone writes: the wire form normalized, with
IDs as bare UUIDs, never TypeIDs, as every column stores them ([IDs](architecture.md#ids)). A row's `jsonb` is checked
by the table (`jsonb_typeof(...) = 'object'`, at most 256 KiB) and never trusted for anything else: every write path
validates against the definitions first.

### Filtering and sorting custom values

`jsonb` answers equality well with a GIN index, but not a range, a sort or a keyset page, and every index here must
lead with `tenant_id` under row-level security, which a GIN index can't without an extension. An index per custom
field per workspace would be DDL at runtime, which the app role can't run and which doesn't scale to 100,000
workspaces. So **filterable custom fields are projected into a typed index table**, kept by the owner, in the write's
own transaction, by `internal/fields`:

```sql
CREATE TABLE <schema>.field_values (
  tenant_id    uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object       text NOT NULL,             -- 'example.note'
  field        text NOT NULL,             -- the field's key
  record_id    uuid NOT NULL,
  text_value   text,                      -- text, email, phone, select and multi-select keys, status, IDs
  number_value numeric,                   -- number, decimal, percentage, duration, money and quantity amounts
  time_value   timestamptz,               -- date (as midnight UTC) and datetime
  unique_value boolean NOT NULL DEFAULT false
);
CREATE INDEX field_values_text_idx   ON <schema>.field_values (tenant_id, object, field, text_value, record_id);
CREATE INDEX field_values_number_idx ON <schema>.field_values (tenant_id, object, field, number_value, record_id);
CREATE INDEX field_values_time_idx   ON <schema>.field_values (tenant_id, object, field, time_value, record_id);
CREATE INDEX field_values_record_idx ON <schema>.field_values (tenant_id, record_id);
CREATE UNIQUE INDEX field_values_unique_idx ON <schema>.field_values (tenant_id, object, field, text_value)
  WHERE unique_value;
-- row-level security enabled and forced, with the one tenant policy
```

- A write deletes the record's rows for the fields it changed and inserts their new ones: one row per value, a
  multi-select's one per key. Fields that aren't filterable have none.
- A filter on one is `EXISTS` against it; a sort joins it and pages by keyset on `(value, record_id)`, as every list
  does. The filter language compiles to both ([the filter language](../product/universal-capabilities.md#one-filter-language)).
- **Unique** custom fields (text, email, phone, number, decimal, url) are enforced by the partial unique index. A
  record in the trash keeps its value, so restoring it can't collide.
- Built-in fields of an app are filtered and sorted by the app's own indexes, which it declares with its columns.
- Text search over every field is search's projection, not this table. So are the types this table can't hold (`long_text`, `rich_text`, `address`, `geo_point`, `area`, `recurrence` and `file`): none can be marked filterable.

The cost is a write per filterable value, which is why filterable custom fields are capped per object
([limits](#limits)). We revisit when a workspace's lists measurably outgrow it, by moving a hot field to a column the
app owns, or that workspace's records to a cell of their own.

### Under row-level security and the pooler

Everything is ordinary rows in the owner's schema, written in the owner's transaction through `database.InTenant`:
no runtime DDL, no session state, no extension needed, nothing named and prepared. The periods and the index table
are platform components (`service.Components`), made by `internal/fields`' own migrations in each service's schema, as
`internal/jobs`' queue is, so a service that moves to its own database takes them with it.

## Objects

An **object** is a kind of record. Its **key** is `<namespace>.<name>`, both `^[a-z][a-z0-9_]{0,39}$`, and never
changes: `example.note`, `custom.project`, `projects.task`. The key is its ID in paths (`{objectId}`).

| Namespace                     | Whose                                                       | Records live         |
| ----------------------------- | ----------------------------------------------------------- | -------------------- |
| A coded app's key (`example`) | Declared in the app's client package, shipped in the binary | The app's own tables |
| `custom`                      | The workspace's own custom objects                          | `records.records`    |
| A configured app's key        | Defined by the app's manifest, installed as definitions     | `records.records`    |

`custom`, and the core's own nouns (`record`, `object`, `field`, `configuration`, `workspace`, `user`, `app`), are
reserved: no app may take one as its key.

An object has a label and plural label, a description, its **display field** (what names a record in a reference, a
search result or the timeline), its fields, and whether it takes custom fields, has an owner, has a number
([numbering](#numbering)), and is a **link object** (two required references, and whether a pair may repeat). Each
record's ID is a TypeID with the object's prefix: a coded app's from `prefixes.go` (`note`); every record in `records`
shares `rec`, since prefixes are given out in code and a workspace's objects are its own, so a reference to one always
carries its object's key.

### Fields

A field's **key** is `^[a-z][a-z0-9_]{0,39}$`, unique on its object, and never changes; its label, description and
position do. A field an app adds to an object it doesn't own is keyed with the app's key and two underscores
(`projects__priority`); a workspace's own keys may not contain two underscores. So neither can take the other's key.

| Flag              | Means                                                                                                                          |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `required`        | A create must give it, and a change can't clear it. A record made before it was required isn't refused an unrelated change.    |
| `unique`          | No two records of the object share its value, trashed ones included (text, email, phone, number, decimal and url).             |
| `filterable`      | Projected into the index table, so lists filter and sort by it.                                                                |
| `restricted`      | Seen only by roles granted it: [the field level](permissions.md#the-field-level) decides who. Never an object's display field. |
| `owners_only`     | A restricted field kept from admins too: only owners and roles granted it see it.                                              |
| `sensitive`       | Never in events, logs, analytics or history: redacted wherever a value would be copied.                                        |
| `effective_dated` | Its value is kept by period ([effective dating](#effective-dating)).                                                           |

Every object has system fields from `internal/fields`, never in `custom_fields`: `id`, `created_at`, `updated_at`,
`created_by`, `updated_by`, and, where it has them, `owner` (a member), `team`, `number` and `deleted_at`.

### Changing a field

| Change                        | How                                                                                                                                     |
| ----------------------------- | --------------------------------------------------------------------------------------------------------------------------------------- |
| Its label, description, order | A new version. Nothing stored changes.                                                                                                  |
| Adding an option or a stage   | A new version.                                                                                                                          |
| Removing an option or a stage | Archive it: old values still show; new input can't choose it.                                                                           |
| Loosening validation          | A new version, at once.                                                                                                                 |
| Tightening it, or `required`  | A new version; existing values that fail are reported, never changed, and an edit is refused only on the field it touches.              |
| Its type                      | Never. Make a new field, convert in a job that reports what didn't convert, then archive the old one.                                   |
| Its key                       | Never.                                                                                                                                  |
| Deleting it                   | Archive it: hidden and read-only, its values kept. Purging an archived field's values is a job, after the workspace's retention window. |

## Configuration is versioned data

Everything a workspace configures is a **definition**: objects and fields now; pipelines, views, association types,
workflows, templates, forms and roles as each arrives, in the same tables, by `kind`.

```sql
CREATE TABLE objects.revisions (            -- one per change to a workspace's configuration
  tenant_id   uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id          uuid NOT NULL DEFAULT uuidv7(),  -- cfgrev_…
  number      bigint NOT NULL,                 -- 1, 2, 3…: the workspace's own, gap-free
  source      text NOT NULL,                   -- change, import, revert, install, upgrade, uninstall
  message     text NOT NULL DEFAULT '',
  created_by  uuid,                            -- a person, or null for a workspace's token or an installation
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id), UNIQUE (tenant_id, number)
);
CREATE TABLE objects.definitions (          -- what exists, and its current version
  tenant_id        uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  kind             text NOT NULL,              -- object, field
  key              text NOT NULL,              -- custom.project; custom.project.budget
  owner            text NOT NULL,              -- workspace, or the configured app's key
  version          integer NOT NULL,
  archived         boolean NOT NULL DEFAULT false,
  PRIMARY KEY (tenant_id, kind, key)
);
CREATE TABLE objects.definition_versions (  -- every version, never changed
  tenant_id   uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  kind        text NOT NULL,
  key         text NOT NULL,
  version     integer NOT NULL,
  revision    bigint NOT NULL,                 -- the revision that made it
  archived    boolean NOT NULL,
  spec        jsonb NOT NULL,                  -- the definition, as the API shows it
  PRIMARY KEY (tenant_id, kind, key, version)
);
```

- **A revision is a change set, applied whole or not at all.** `POST /workspaces/{workspaceId}/configuration-revisions`
  takes a list of changes (create, update or archive a definition), checks every one against the others and what's
  there, and either refuses the lot (422, naming each change at fault) or writes one revision. Each single-object
  operation (`POST .../objects`, `PATCH .../fields/{fieldId}`) is a revision of one change. A `dry_run` answers what
  would change and writes nothing.
- **Versions are never edited.** A trigger refuses an `UPDATE` of `definition_versions`; rows go only with their
  workspace. `objects.heads` keeps each workspace's latest revision number, its row lock serializing the workspace's
  changes, which are rare and quick.
- **The set at any revision** is every definition's latest version at or before it:
  `GET .../configuration-revisions/{configurationRevisionId}/definitions`. That's the export: a page at a time, in the
  same form the import takes.
- **Importing a set** is a revision too: `{"definitions": [...], "prune": true}` makes the workspace's configuration
  match the set, creating, updating and archiving what differs, and changing nothing that already matches. That's how
  a sandbox's configuration comes back to production, and a template for a kind of business is installed.
- **Undoing** is `{"revert_to": "cfgrev_…"}`: the set as it was then, applied as a new revision. History only grows.
- **Runs pin their revision.** A workflow run, an import, an export or a job records the revision number it started
  on and reads definitions as of it. A record is validated against the current revision when it's written.
- **Owners cache by revision.** A service validating a write asks `objects` (through its client) for the object's
  definitions with the revision it holds, and gets them again only when the workspace's revision has moved.

### A configured app's definitions

A configured app's manifest (`manifest_version` 2, [the manifest](apps.md#the-manifest)) carries a set of definitions,
in the import's form, its objects under its own key.

- **Installing** applies the set as a revision (`source` `install`), each definition owned by the app. The workspace
  can't change what the app owns, and may add its own fields to the app's objects.
- **Upgrading** diffs the new version's set against the version installed, never against the workspace's own
  additions, and applies the difference as one revision (`upgrade`), by [the field rules](#changing-a-field): a
  changed type is refused at publishing, a removed field is archived with its values kept. A third-party app's
  upgrade that asks for more scopes waits for an owner or admin; Harbinger's own apply at once, as all their versions
  do ([the marketplace](marketplace.md#updates-that-ask-for-more)).
- **Uninstalling** archives what the app owns (`uninstall`); its records stay for the retention window, exportable
  from their schemas, and come back if it's installed again in that window
  ([how apps depend on each other](../product/core-and-apps.md#how-apps-depend-on-each-other)).

A coded app's objects ship with the binary and migrate forward with it: they're not rows in `definitions`, and need
no revision. Workspaces' custom fields on them are.

## References, associations and the directory

- **A reference** is a field: on the wire `{"object": …, "id": …}`, stored as the object's key and the bare UUID; in
  an app's own table, a `uuid` column (and the object's key, if it may point at more than one). Its definition names
  its `targets` and its `on_delete`.
- **Checked on write against the directory**, in `records`, through its client: the target exists in the workspace,
  isn't in the trash, and is of an object the field allows. Another workspace's record is "no such record", the same
  answer as one that never existed.
- **The directory** is one tenant-owned row per record in the workspace, of every object: its object, its ID, its
  display name, owner, whether it's in the trash, and its `subject_version`. `records` writes its own records' rows
  in their transactions, and every other object's from their `record.*` events, so it's eventually consistent for
  apps' objects: a reference to a record made a moment ago is checked against its owner, through the owner's client,
  when the directory doesn't have it yet.
- **On delete.** `clear` empties the references to a record once its `record.deleted` arrives, in each owner's
  follower. `restrict` refuses the delete while anything refers to it: the owner asks `records` before deleting, a
  synchronous question the directory's reverse index answers.
- **Associations** are `records`' too: one table of labelled edges between any two records, of association types the
  workspace or an app defines (definitions, `kind` `association_type`), so a record's page lists what's related across
  apps. An association has a label and nothing else.
- **A link object** is an object with two required references, in an app's tables or in `records`, so it gets
  everything an object gets ([link objects](../product/universal-capabilities.md#link-objects)).

## Numbering

A **number** is a second identifier people quote (`PRJ-2027-00042`), beside the ID, never instead of it. An object
that has numbers declares a format in its definition:

```json
{ "numbering": { "format": "PRJ-{yyyy}-{n:5}", "gapless": false } }
```

The format is literal text and tokens: `{n}` (the counter), `{n:5}` (zero-padded to 5), `{yyyy}`, `{yy}` and `{mm}`
(the record's creation, in the workspace's time zone, UTC until workspaces have one). A format with a date token
restarts its counter each period: the counter's key is the object and the period (`custom.project/2027`).

`internal/sequence` keeps the counters in each service's own schema, a platform component:

```sql
CREATE TABLE <schema>.sequences (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  key       text NOT NULL,
  next      bigint NOT NULL DEFAULT 1,
  PRIMARY KEY (tenant_id, key)
);
```

- **Gapless** (`"gapless": true`, invoices in many places): the counter's row is updated in the record's own
  transaction, so a rollback returns the number with everything else. Its lock serializes every insert of that
  object in the workspace, which is right only where it's required.
- **Otherwise** the same row is updated in a short transaction of its own, before the record's: inserts never wait on
  each other, and a rolled-back record leaves a gap. No Postgres sequence per workspace, which would be DDL at runtime.
- Numbers are unique per object in a workspace, trashed records keeping theirs. Changing the format is a new version:
  records keep the numbers they have. An app that numbers only at a step (an invoice when it's issued) takes its number
  then, through the same package.

## External IDs

A record's IDs in other systems, so an import or a sync run again updates rather than duplicates. A crosswalk the
owner keeps, a platform component:

```sql
CREATE TABLE <schema>.external_ids (
  tenant_id   uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object      text NOT NULL,
  source      text NOT NULL,          -- the other system, as the workspace or a connector names it
  external_id text NOT NULL,          -- text, leading zeros intact
  record_id   uuid NOT NULL,
  linked_at   timestamptz NOT NULL DEFAULT now(),
  unlinked_at timestamptz
);
CREATE UNIQUE INDEX external_ids_open_idx ON <schema>.external_ids (tenant_id, object, source, external_id)
  WHERE unlinked_at IS NULL;
CREATE INDEX external_ids_record_idx ON <schema>.external_ids (tenant_id, record_id);
```

One open link per source key; a link that was wrong is closed, never deleted; a key the other system changed is a new
row. A record shows its links as `"external_ids": [{"source": "…", "id": "…"}]`, and every object's records take an
upsert by one (`POST .../objects/{objectId}/record-upserts`), creating (201) or updating (200) the record it names.

## History and versions

- **Every record has a `version`**, from 1, bumped by each change in its transaction: the `subject_version` of its
  events, and what `If-Match` will compare.
- **A record's history** is its change events, each carrying every changed field's before and after, who did it and
  through what. The `activity` service keeps it from them; it isn't the security log.
- **Definitions' versions** are rows never changed ([above](#configuration-is-versioned-data)), so a record's history
  reads each change against the definition it was made under.
- **Sensitive fields** are named in history and events as changed, without either value.

## Effective dating

A field marked `effective_dated` keeps its value by **period**: from a day, until the next change or for good. Days
are dates, in the workspace's time zone ("effective on", the playbook's daterange), never instants. Any of the value
types may be dated but `formula`, `rollup`, `file` and `status` (whose history is its own). A dated field isn't filterable or unique until `record.period_started` keeps the index table's copy current on the day.

```sql
CREATE TABLE <schema>.field_periods (
  tenant_id       uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object          text NOT NULL,
  record_id       uuid NOT NULL,
  field           text NOT NULL,
  valid_during    daterange NOT NULL,       -- closed-open; an open end is "until further notice"
  recorded_during tstzrange NOT NULL,       -- when this was believed; open while it still is
  value           jsonb,                    -- the stored form; null is "no value" for the period
  kind            text NOT NULL,            -- 'update' or 'correction'
  recorded_by     uuid
);
CREATE INDEX field_periods_current_idx ON <schema>.field_periods (tenant_id, object, record_id, field)
  WHERE upper_inf(recorded_during);
```

- **An update** says the value changes from a day: the period holding that day is split, its value kept before the
  day and the new value from it until the period's end (where the next scheduled change, if any, begins). The day may
  be in the past, today or the future: a future one is the schedule, and nothing runs on the day to make it so.
- **A correction** says the value over a period was always wrong: the periods it overlaps are replaced over exactly
  that range. The past is never rewritten in place: both supersede the rows they change, closing their
  `recorded_during` and inserting replacements, so what was believed on any day stays readable. The kind is kept on
  each row, so history shows a correction apart from an update.
- **Reads take a day**: `as_of` on every read of a record and every list (today unless given), and `known_at` for
  what was believed at an instant (now unless given). A record's dated fields are its periods at `as_of`; a response
  says the `as_of` it used.
- **Writing a dated field through a record** (a create or a change) is an update from `as_of`, today unless given;
  a create's first value is from the beginning. Periods have their own operations for scheduling and correcting
  ([the API](#the-api)).
- **No overlaps.** Every change to a record's periods takes the record's row lock first, and checks the periods it
  leaves meet without overlapping. An exclusion constraint would say it in the table, but needs `btree_gist` for the
  UUID's equality, which the hosted database must offer first.
- **At the boundary**, a job scheduled for each future period's start records `record.period_started`, so followers
  that keep a copy of today's values (search, the directory's display names) update on the day.
- **Rollups, search and reports as of a past day** read periods; their projections keep today's values, and a report
  as of another day asks the owner.

The same table serves an app's own typed fields that need dating: a coded app declares the field dated and keeps it
in its `field_periods`, not in its column.

## Deleting and restoring

A delete moves a record to the trash (`deleted_at`): out of lists and references' checks, restorable for 30 days
(`POST .../records/{recordId}/restorations`), then purged by a job, with `record.deleted`, `.restored` and `.purged`.
A trashed record keeps its number and its unique values. Restoring one whose references were cleared leaves them
cleared.

## Limits

The same on every plan and self-hosted: they keep one workspace from slowing others, and no plan is sold by them.

| What                                                          | Limit                      |
| ------------------------------------------------------------- | -------------------------- |
| Custom objects in a workspace (archived ones count)           | 200                        |
| Custom fields on an object (archived ones count until purged) | 300                        |
| Filterable custom fields on an object                         | 50                         |
| Options of a select or multi-select; a status's stages        | 500; 50                    |
| Values chosen in one multi-select                             | 100                        |
| `text` / `long_text` and `rich_text`                          | 1,000 / 100,000 characters |
| A record's custom values together                             | 256 KiB, as stored         |
| Changes in one revision                                       | 1,000                      |
| Periods of one dated field on one record                      | 1,000                      |
| Labels; descriptions                                          | 100; 1,000 characters      |

A limit reached is 422 naming the limit. We watch how close workspaces come, and raise a limit rather than sell it.

## How a service defines its objects

A coded app declares its objects in its client package, beside its event types, so the composition can hand them to
`objects` without importing the service:

```go
// services/example/client/objects.go
var Note = fields.Object{
    Key: "example.note", Label: "Note", PluralLabel: "Notes", Prefix: "note",
    DisplayField: "body", CustomFields: true,
    Fields: []fields.Field{{Key: "body", Label: "Body", Type: fields.LongText, Required: true,
        Settings: fields.Settings{MaxLength: 10000}}},
}
```

`cmd/harbinger` collects every hosted service's objects (`service.Objects`) and gives the catalog to `objects` at
start; the process won't start with an object declared twice, outside its service's namespace, or with a field of a
type that isn't definable. The owner then, on every write:

1. asks `objects`' client for the object's definitions in the workspace (`objectsclient.Client.Schema`), cached by
   the revision it holds;
2. hands the custom values to `fields.Store.Write`, in its own transaction, with `recordsclient.Checker` to check what
   they point at: it validates and normalizes them (`fields.Validate`, every error by its path,
   `custom_fields.gate_code`), keeps the changed keys' index rows and a dated field's periods, and returns what the
   row's `custom_fields` `jsonb` holds;
3. writes the row with its `custom_fields` in that transaction, and reads values back for the API with
   `fields.Store.Read`, as of a day;
4. records its `record.*` event in the same transaction, once the event spine is there.

Its own migrations add the `custom_fields jsonb NOT NULL DEFAULT '{}'` column, and its `Components` include
`fields.Migrations(name)`, the index and periods tables in its own schema. `services/example`'s notes are the
reference.

An app's own built-in fields are its columns, and validated by Huma's schema and its own checks; `internal/fields`
gives it each type's Go form (`fields.Money`, `fields.Address`…) so a built-in money field and a custom one have one
wire form.

Third-party apps extend objects through the same definitions: fields on any object, under their app's key, and
objects of their own in `records` (a configured app), or in their own systems, reached through the public API.

## The API

Objects and their fields (the `objects` service). The members of a workspace read them; its owners and admins change
them. Scopes: `objects:read`, `objects:write`.

| Operation                                                                         | Does                                                                  |
| --------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| `GET /field-types`                                                                | The type catalog: forms, settings, operators, sorting. Public.        |
| `GET /workspaces/{workspaceId}/objects`                                           | Every object the workspace has: apps', custom and configured.         |
| `POST /workspaces/{workspaceId}/objects`                                          | Makes a custom object: a revision of one change.                      |
| `GET /workspaces/{workspaceId}/objects/{objectId}`                                | One object, its fields, its JSON Schema, and the revision it's as of. |
| `PATCH`, `DELETE /workspaces/{workspaceId}/objects/{objectId}`                    | Changes or archives a custom object.                                  |
| `POST /workspaces/{workspaceId}/objects/{objectId}/fields`                        | Adds a field to any object that takes custom fields.                  |
| `PATCH`, `DELETE /workspaces/{workspaceId}/objects/{objectId}/fields/{fieldId}`   | Changes or archives one of the workspace's fields.                    |
| `GET`, `POST /workspaces/{workspaceId}/configuration-revisions`                   | Lists revisions; applies a change set, a set, or a revert.            |
| `GET /workspaces/{workspaceId}/configuration-revisions/{configurationRevisionId}` | One revision and its changes.                                         |
| `GET .../configuration-revisions/{configurationRevisionId}/definitions`           | The whole set as of it: the export.                                   |

Records of custom objects (the `records` service). Scopes: `records:read`, `records:write`.

| Operation                                                          | Does                                                                                            |
| ------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------- |
| `GET`, `POST /workspaces/{workspaceId}/objects/{objectId}/records` | Lists records out of the trash, by the filter language; makes one, with the client's ID or not. |
| `GET`, `PATCH`, `DELETE .../records/{recordId}`                    | One record as of a day; a merge patch of its values; to the trash.                              |
| `POST .../records/{recordId}/restorations`                         | Brings one back from the trash.                                                                 |
| `GET`, `POST .../records/{recordId}/fields/{fieldId}/periods`      | A dated field's periods; an update or a correction.                                             |
| `GET /workspaces/{workspaceId}/objects/{objectId}/record-changes`  | What changed since a client's cursor, trashed records as tombstones.                            |
| `POST /workspaces/{workspaceId}/record-batches`                    | Up to 100 writes in order, each one's result, for a client's queue.                             |

An object as the API shows it:

```json
{
  "key": "custom.project",
  "label": "Project",
  "plural_label": "Projects",
  "owner": "workspace",
  "display_field": "name",
  "custom_fields": true,
  "archived": false,
  "revision": 12,
  "fields": [
    { "key": "name", "label": "Name", "type": "text", "required": true, "settings": { "max_length": 120 } },
    {
      "key": "budget",
      "label": "Budget",
      "type": "money",
      "filterable": true,
      "effective_dated": true,
      "settings": { "currency": "USD" }
    }
  ],
  "schema": { "$schema": "https://json-schema.org/draft/2020-12/schema", "type": "object", "properties": {} }
}
```

Records of objects in `records` (custom and configured apps'). Scopes: `records:read`, `records:write`.

| Operation                                                                                | Does                                                             |
| ---------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| `GET`, `QUERY`, `POST /workspaces/{workspaceId}/objects/{objectId}/records`              | Lists (the filter language, `sort`, `count`, `as_of`), creates.  |
| `GET`, `PATCH`, `DELETE /workspaces/{workspaceId}/objects/{objectId}/records/{recordId}` | Reads (`as_of`, `known_at`), changes, trashes.                   |
| `POST .../records/{recordId}/restorations`                                               | Restores from the trash.                                         |
| `GET`, `POST .../records/{recordId}/fields/{fieldId}/periods`                            | A dated field's periods (`known_at`); an update or a correction. |

```json
{
  "id": "rec_01kc5d0ksweqhgkcb9mqsmyq4v",
  "object": "custom.project",
  "number": "PRJ-2027-00042",
  "fields": { "name": "Riverside", "budget": { "amount": 1200000, "currency": "USD" } },
  "version": 3,
  "as_of": "2026-12-10",
  "created_at": "2026-12-08T09:30:00Z",
  "updated_at": "2026-12-10T14:02:11Z"
}
```

An app's own objects keep their own operations; custom values ride on them as `custom_fields`, a JSON object by key,
never mixed into the app's fields where a workspace's key could collide with one the app adds later. A change is a
merge patch: a key with `null` clears it, a key left out is left alone. Every list takes the filter language once it
lands, `as_of` where the object has dated fields, and pages by cursor.

## Working offline

An app may keep a copy of a workspace's records and write while it has no connection. The API gives it what it needs,
on every record:

- **Its own IDs.** A create takes an `id`, a `rec_` TypeID over a UUIDv7 the client made. The same create sent again
  answers 200 with the record it made, making nothing; the ID on another object is 409; one that isn't a UUIDv7 is 422.
  Workspaces' IDs are their own: the same ID in another workspace is its record.
- **Keys on every write.** Every `POST` takes an `Idempotency-Key`; `PATCH` and `DELETE` are idempotent by their
  nature and their `If-Match`.
- **Versions.** Every record has a `version`, from 1, up one with each change. `If-Match: "3"` on a change, a delete
  or a dated field's period refuses it with 412 when the record has changed since. The tag is the version, not a
  GET's `ETag` (a hash of the body it answered, for revalidating), which never matches.
- **A feed of changes.** Each write takes the object's next `change`, from a counter held until it commits, so the
  feed's order is the order changes became visible and none is skipped. `GET .../record-changes?since=N` answers every
  record changed after `N`, as it is now, a trashed one as a tombstone with `deleted_at`. A client keeps the highest
  `change` it saw and sends it next time.
- **The server's time.** `created_at` and `updated_at` are the server's, and the truth; a write may say when the
  client made it, `recorded_at`, which the record keeps beside them.
- **Batches.** `POST /record-batches` runs up to 100 writes (`create`, `update`, `delete`, `restore`) in order, each
  in a savepoint of one transaction: one failing rolls back alone, with its status and error in its result, and the
  batch's key commits with the rest.

Deletes are soft: a record stays in the trash, and in the feed, until the trash's purge, which keeps it at least the
sync window (30 days). A client whose cursor is older than the window starts afresh.

## Change events

In the event spine's envelope ([the envelope](events.md#the-envelope)), declared in the producer's client package
([the registry](events.md#the-registry)), each recorded in the transaction of its change. The core's own nouns name
them; `subject` is `record/<id>` for a record, and the object's key is in `data`.

| Type                                            | Recorded by              | When                                                 |
| ----------------------------------------------- | ------------------------ | ---------------------------------------------------- |
| `record.created`                                | The record's owner       | A record made: its fields, as `changes` from null.   |
| `record.updated`                                | The record's owner       | Any field changed, custom or built-in, dated or not. |
| `record.stage_changed`                          | The record's owner       | A status field moved, beside `record.updated`.       |
| `record.deleted`, `.restored`, `.purged`        | The record's owner       | Into the trash, out of it, and gone.                 |
| `record.period_started`                         | The record's owner's job | A scheduled period's first day arrived.              |
| `association.created`, `.deleted`               | `records`                | An edge between two records.                         |
| `object.created`, `.updated`, `.archived`       | `objects`                | A custom or configured object's definition.          |
| `object.field.created`, `.updated`, `.archived` | `objects`                | A field's definition, on any object.                 |
| `configuration.revision.published`              | `objects`                | A revision applied, with its number and source.      |

A record's change carries every changed field, by path:

```json
{
  "object": "custom.project",
  "via": "api",
  "changes": [
    {
      "field": "fields.budget",
      "before": { "amount": 1000000, "currency": "USD" },
      "after": { "amount": 1200000, "currency": "USD" },
      "valid_from": "2027-01-01",
      "kind": "update"
    },
    { "field": "fields.tax_number", "redacted": true }
  ]
}
```

`via` is what it came through (`api`, `import`, `sync`, `workflow`, `agent`), beside the envelope's actor. Sensitive
fields are named without values. Restricted fields' values travel to the core's followers; public deliveries
(webhooks, installed apps) leave out the changes their subscriber may not see, as [the field level](permissions.md#the-field-level) decides. A
public record event needs the object's read scope.

## Invariants

What must always hold, and the test that holds it. Every test runs against real Postgres, through the pooler in
transaction mode, with two workspaces wherever there's one.

| Invariant                                                                                                               | Test                                                                  |
| ----------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| A workspace's objects, fields, revisions, records, feed and periods are invisible to another (404).                     | `TestCustomObjects`, `TestRecords`, `TestOfflineSync`                 |
| A reference never points into another workspace, at a record that isn't there, or at one in the trash.                  | `TestRecords`, `TestAppObjectCustomFields`                            |
| Every value is valid for its type, normalized, and round-trips between its stored and wire forms.                       | `TestEveryType`, `TestValidate` (`internal/fields`)                   |
| A unique value is one record's, under concurrent writes too (the index's unique constraint).                            | `TestRecords`, `TestAppObjectCustomFields`                            |
| A change set applies whole or not at all; a version, once written, never changes (a trigger refuses it).                | `TestVersionedConfiguration`                                          |
| The set as of any revision is readable; a revert or an import is a new revision.                                        | `TestVersionedConfiguration`                                          |
| Every app's objects conform: namespace, prefix, display field, types, references.                                       | `TestCatalogConforms` (`services/objects`), `fields.Conform` at start |
| A dated value's periods never overlap; the past is never rewritten, and what was believed stays readable.               | `TestApplyPeriods`, `TestRecords`, `TestAppObjectCustomFields`        |
| Gapless numbers: every one taken once, none skipped, per workspace, under concurrent creates.                           | `TestGaplessNumbers`                                                  |
| A write against a stale version changes nothing; of racing writes against one version, exactly one lands.               | `TestOfflineSync`                                                     |
| A create sent twice with its ID, or a batch with its key, makes nothing twice.                                          | `TestOfflineSync`                                                     |
| The feed returns every change after a cursor, in the order they became visible, tombstones included.                    | `TestOfflineSync`                                                     |
| A restricted field never comes back to a caller without its read, from any operation; nor is it filtered or set by one. | `TestRestrictedFieldsNeverComeBack`, `TestRestrictedFields`           |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering)`: this page. Done.
2. `feat(fields)`: `internal/fields` (the types, validation, wire and stored forms, operators, sorting, the periods
   and the index table as components), `internal/sequence`, the `objects` service with versioned configuration, the
   `records` service with custom objects, the directory of its own records and references checked against it, custom
   fields on the reference service's notes, [working offline](#working-offline), and the app's pages for objects,
   fields and records. Done, with these left for the steps below: a workspace's reference's targets are custom
   objects until the directory is fed by every owner's events (an app's own reference may point at another app's
   object, a job's customer, checked as its catalog is taken); `on_delete: restrict` waits on the same; `unique` and `filterable` are
   set when a field is made, until a job can backfill and drop index rows; a configured app's install waits on the
   marketplace.
3. `feat(records)`: external IDs and upserts; associations and their types; link objects.
4. With the event spine's producer side ([its plan](events.md#delivery-plan)): the `record.*` and definition events
   recorded, the directory fed by every owner's events, `on_delete`, the trash's purge and `record.period_started`.
5. With [the filter language](open-work.md#the-foundations-designs): every list filtering and sorting by the index
   table. Notes', custom objects' and jobs' lists do, jobs taking a workspace's fields too; the customers' list comes
   next.
6. With the expression language and files: `formula`, `rollup` and `file` definable.

## Decided, and when to revisit

| Question                                | Decision                                                                                    | Revisit when                                                                                        |
| --------------------------------------- | ------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| Typed columns, `jsonb` or both?         | Both: an app's fields typed, custom values `jsonb`, filterable ones in a typed index table. | A workspace's lists outgrow the index table: a field moves to a column, or the workspace to a cell. |
| Indexes per workspace?                  | None: no DDL at runtime.                                                                    | Never cheaply.                                                                                      |
| Per definition or per set versions?     | Per definition, grouped by revision: one number per change set.                             | A kind of definition needs drafts reviewed before publishing: drafts become unapplied revisions.    |
| Dates or instants for effective dating? | Dates, in the workspace's zone.                                                             | Something takes effect at a moment worldwide: then a dated field's periods may be instants.         |
| Bitemporal, or valid time alone?        | Bitemporal, since corrections are told apart from updates and pay is computed from them.    | Never: it's what lets a past run be explained.                                                      |
| Overlaps prevented by?                  | The record's row lock and a check.                                                          | `btree_gist` is available on the hosted database: then an exclusion constraint too.                 |
| Custom records' TypeID prefix?          | One, `rec`, with the object's key beside it.                                                | Never: prefixes are code, a workspace's objects aren't.                                             |
| Limits by plan?                         | No: the same everywhere.                                                                    | A limit is reached often by workspaces that need more.                                              |

Three are the owner's call, and the build takes the recommendation until they're settled: the limits' numbers;
`rich_text` as CommonMark rather than a document tree; and `number` as whole numbers only, with `decimal` for anything
with places.

## What we follow

From the playbook, read on 2026-12-10: custom fields as a definitions table and `jsonb` on the record, validated on
every write path, unknown keys refused, keys immutable and labels free, a type never changed, archive before delete
([custom fields](https://www.syntaqx.com/docs/building-blocks/custom-fields)); valid and recorded time, closed-open
`valid_during` ranges, as-of reads that take their moment as a parameter, future changes as future rows rather than a
job flipping values, and versioned entities immutable once published
([effective dating and history](https://www.syntaqx.com/docs/database/temporal-data)); gapless numbers from a
counter row in the issuing transaction, never a sequence
([numbering](https://www.syntaqx.com/docs/building-blocks/generated-documents#numbering)); and external IDs as a
crosswalk of text keys, links dated rather than deleted
([crosswalks](https://www.syntaqx.com/docs/building-blocks/record-linkage#crosswalks-of-external-ids)).
