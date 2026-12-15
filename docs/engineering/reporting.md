---
title: Reporting
description: How Harbinger answers numbers over any object through the filter language, metrics as governed definitions,
  dashboards, goals and scheduled reports, every number under the viewer's permissions, and when an analytics store
  earns its place over Postgres.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design, and its first step is built: the operators' daily reports and dashboards
([what's built](#whats-built)). It's [reporting](../product/universal-capabilities.md#reporting) from
Universal capabilities, which decided three things this page keeps: metrics are governed definitions, analytics embed
in the portal, and every number keeps the permissions of the records under it, row by row. Every rule in
[AGENTS.md](../../AGENTS.md) applies; this page says how a number is asked for, worked out and shown, and why.

## The decisions

1. **Two steps, one language.** First, every object's owner answers **aggregates** beside its list, through the same
   filter language: fresh, exact, one object at a time ([aggregates on every list](#aggregates-on-every-list)). Then a
   `reporting` service keeps a **store** built from change events, for questions that cross objects and apps, stage
   durations and the past ([the reporting store](#the-reporting-store)). A report doesn't know which step answers it.
2. **Every number is worked out as the person looking at it.** A shared dashboard shows each viewer the numbers over
   the records they may see; sharing a report never shares what's under it
   ([permissions](#how-numbers-respect-permissions)).
3. **Restricted fields can't be measured, grouped or filtered on by anyone who can't read them,** so a total can't be
   used to learn a value a person isn't allowed to see.
4. **A metric is a governed definition:** versioned configuration, with an owner, so "revenue" means one thing on every
   dashboard that shows it ([metrics](#metrics)).
5. **Money is summed per currency,** and converted to the workspace's base currency only by a rate on a stated date,
   never silently ([money](#money)).
6. **Time is bucketed in the workspace's time zone and fiscal year,** dates as dates, with every empty bucket shown
   ([time series](#time-series)).
7. **Scheduled reports go to members, each worked out as its recipient,** as notification email; sending a report
   outside the workspace is an export, under the export permission ([scheduled reports](#scheduled-reports)).
8. **Postgres first, for both steps,** with the owner's aggregates bounded and run on a replica when there is one; a
   column-oriented engine earns its place only on the measured triggers below
   ([when an analytics store earns its place](#when-an-analytics-store-earns-its-place)).

## What's built

The `reporting` service ([its README](../../services/reporting/README.md)) is a store, built before the step-one
aggregates. It's the part of [the reporting store](#the-reporting-store) the operators' daily numbers need:

- **Read models from events.** Agreements, Field service, Routing and Application records publish snapshots of what
  they write. Reporting follows each log into tables of its own, kept by `subject_version`, so replaying a log changes
  nothing.
- **Reports as versioned definitions.** Production, completion, route efficiency, agreements, customers and churn, and
  products applied. Each measure says what it counts and on which clock, and each answer and CSV row carries its
  definition's version. Receivables and payments are defined, and answer 409 until Invoicing and Payments exist.
- **Dashboards.** Every workspace has a default dashboard, which those holding `reports.dashboard:manage-default`
  change (owners and admins, and any role granted it). A member's own
  dashboards are theirs alone. Each card is a report's measure over a range, and dashboards take offline-ready writes.
- **Every day, week or month of a window** is in a series, an empty one with zeros.

These numbers aren't yet the design's in several ways, each listed in
[Open work](open-work.md#reporting-the-rest). Reports are fixed in code, not metrics a workspace defines. They count
every record, with no viewer's record policy. A job's day is its UTC date, not the workspace's. Money is in one
currency. `as_of` is when an answer was computed, not its oldest cursor.

## What it waits on

Other designs are being written beside this one. What this page needs from each:

| From                            | What this design needs                                                                                                                                                                                                                                                                                                                                |
| ------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Objects and fields              | Designed in [Objects and fields](objects-and-fields.md). Each field type's aggregations (which may be summed, averaged, counted distinct) and its time buckets, in `internal/fields`; the `restricted` and `sensitive` flags; references declared on fields, for joins; configuration as versioned data, so a metric and a dashboard are definitions. |
| Permissions, filters and search | The filter language's JSON and how a list operation takes it, which aggregates take too; the record policy, and its inputs (owner, team, shares) carried on change events so the store can apply the same rule; field restrictions; a fingerprint of a principal's access, for caching.                                                               |
| Workflows and notifications     | Schedules in the workspace's time zone; "a metric crosses a threshold" as a trigger; notification email, metered, for scheduled reports; digests.                                                                                                                                                                                                     |
| Time, place and money           | Designed in [Time, place and money](time-place-money.md). The workspace's base currency, exchange rates by date, the fiscal year, time zones and business calendars; the geography for grouping by area.                                                                                                                                              |
| The event spine                 | Change events with each field's before and after, `record.stage_changed`, `record.deleted` and `.merged`; backfill from state, so the store can be rebuilt.                                                                                                                                                                                           |
| Compliance                      | Privacy requests fanned out to the store, and retention per object applied to it.                                                                                                                                                                                                                                                                     |

Where one of those designs settles something differently, this page changes to match it.

## Aggregates on every list

### The operation

Every object's list operation gets a sibling, `GET /workspaces/{workspaceId}/{collection}/aggregates`, a house rule
the OpenAPI test checks, as it checks that every list takes the filter. It takes the list's filter exactly as the list
does (where a query is too long for a URL, the same body the filter design gives lists), and:

| Parameter  | What it is                                                                                                                                       |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `measures` | Each a function over a field: `count`, `count_distinct`, `sum`, `avg`, `min`, `max`, `median`, `percentile` (with its point). Up to 8.           |
| `group_by` | Up to 3 fields, each a select, status, boolean, reference, member, team, tag, or a date bucketed by `day`, `week`, `month`, `quarter` or `year`. |
| `time`     | The date or date-time field a series runs along, its bucket, and its range (relative, as the filter language says "the last 90 days").           |
| `compare`  | The previous period, or the same period a year before.                                                                                           |
| `currency` | `each` (the default) or `base`, with the rate date ([money](#money)).                                                                            |

Which functions a field takes is its type's, from `internal/fields`: a `sum` of a text field is 422, as an unknown
field is. The answer:

```json
{
  "groups": [
    {
      "key": { "stage": "won", "closed_on": "2026-11" },
      "measures": { "count": 12, "amount_sum": [{ "amount": "48200.00", "currency": "USD" }] }
    }
  ],
  "totals": { "count": 12, "amount_sum": [{ "amount": "48200.00", "currency": "USD" }] },
  "other": null,
  "computed_at": "2026-12-10T16:04:11Z"
}
```

Groups come in a stable order (by key, or by a measure when asked), and a series' empty buckets are there with zeros
([time series](#time-series)). Past 1,000 groups, the rest are summed into `other`, never cut off unsaid.

### How the owner answers it

`internal/aggregate`, a platform package beside `internal/filter`, compiles the request to one SQL statement for the
owner's table: the filter's `WHERE`, the groups and the buckets, the measures by type. The owner runs it in
`database.InTenant` as the caller, so tenancy and the record policy apply exactly as to the list. Custom fields read
from the `custom_fields` column by key, cast by their definitions. An app adds nothing but the operation's
registration: the package does the rest, so an aggregate means the same in every app.

### Bounded, so the owner's work comes first

Aggregates run on the same database as the owner's writes, which is no place for analytics at large. Step one is worth
it because it's fresh and exactly as permitted; it's kept safe by limits:

- a statement timeout of 5 seconds, and 422 with a message saying to narrow the filter when it's hit;
- a cost check before running: a plan whose estimated rows exceed 5 million is refused the same way;
- the read replica, where the install has one, for every aggregate, since a second or two of lag is fine for a number;
- the rate limit's per-workspace budget, as for any request.

What these refuse is what the store is for.

## How numbers respect permissions

- **Worked out as the viewer.** A report, a dashboard tile, a scheduled email and an agent's question all run as the
  person or principal asking, never as the report's author. Two people looking at one shared dashboard may see two
  different totals, and that's right: each is the total of what they may see. A tile says so ("over the records you
  can see") whenever the viewer's access is narrower than the workspace's.
- **In Postgres, not in code.** In step one the owner's record policy applies; in step two the store keeps each
  record's access inputs, from the same change events, and applies the same policy template from `internal/`, so a
  forgotten filter fails closed in both ([what the store keeps](#what-it-keeps)).
- **Restricted fields refused, not hidden.** A measure, a group or a filter on a field the caller can't read is 422,
  naming the field as unknown to them. Grouping by a restricted field and counting would otherwise reveal its values
  one group at a time.
- **Sensitive fields aren't reported on at all.** A field marked sensitive is never in events or analytics
  ([its flag](objects-and-fields.md#fields)), so the store never has it, and step one refuses it as a measure or a
  group for everyone, so a number means the same in both steps. It can still be a filter in step one, as the list
  takes it.
- **Tokens and agents** are bounded by their scopes and by the person they act for, as every request is
  ([what a token may do](apps.md#what-a-token-may-do)): an agent's question is an aggregate operation, called through
  MCP like any tool.
- **The portal.** Analytics embedded in the portal run as the external account, over the records its grants reach
  ([what an external account may reach](forms-portal-documents.md#what-an-external-account-may-reach)), and only from
  dashboards a member published to the portal.
- **No anonymous numbers.** No report is public without a sign-in: a number with no viewer has no permissions to keep.

## Metrics

A **metric** is a definition: a name and a description, an object, a measure over a field, a filter that's always part
of it ("revenue" counts only won deals), the time field it runs along, how it's formatted, its currency treatment, and
an owner. It's versioned configuration like any definition
([configuration is versioned data](../product/universal-capabilities.md#configuration-is-versioned-data)): published
versions are immutable, a change is a new version, and every tile shows which version it uses and when it changed.

- **Governed:** a workspace may mark a metric **certified**; changing a certified metric needs the permission to
  manage metrics, and its owners and the dashboards that use it are told.
- **Composed:** a metric may be a ratio or difference of two others (a win rate: won over closed), worked out after
  each is, under the same filter and period.
- **Apps' metrics:** an app registers the metrics its objects make obvious (Sales' pipeline value) under its
  namespace, as it registers objects, and a workspace can copy and change them as its own.

A report that asks an ad hoc question (a measure and a filter typed in) is fine, and isn't a metric until someone
saves it as one.

## Reports and dashboards

A **report** is one question and how it's drawn: a metric or an ad hoc measure, its groups, period and comparison,
drawn as a number (with its change against the comparison), a series (line or bars), a breakdown (bars, or a table),
a funnel of a pipeline's stages, or a table of the records behind it (the list operation, with the same filter, so a
number always leads to its rows).

A **dashboard** is reports laid out, with filters at the top that apply to every report that can take them (a period,
an owner, a team, a field the workspace picks). Each tile shows when it was worked out and from which step, and
refreshes when it's opened, or every five minutes while open.

### Sharing

A report or dashboard is **personal** until shared, then shared with members, teams, roles or the whole workspace, to
view or to edit. Sharing grants the definition, never the data: what each viewer sees is theirs to see
([permissions](#how-numbers-respect-permissions)). A dashboard may be **published to the portal**, to external
accounts holding given grant roles.

Exporting a report's numbers or the records behind it (CSV or a spreadsheet) needs the export permission on its
object, and is in the security log.

### Goals

A **goal** is a target for a metric over a period, for the workspace, a team or a member, with progress shown against
the time gone. Goals are reports too, under the same permissions: a member sees a team's goal's progress only over the
records they can see, unless the goal's owner publishes the total, which is then a figure the goal stores, read as
stored, and labelled as such.

## Time series

- **Instants are bucketed in the workspace's time zone,** so "November" starts at midnight where the business is, not
  in UTC. A member may view in their own zone; the tile says which.
- **Dates are dates:** a date field buckets as it is, with no zone.
- **Weeks start on the workspace's first day of the week; quarters and years follow its fiscal year.**
- **Every bucket in the range is in the answer,** empty ones with zero, so a chart never joins two points across a gap
  that's really a zero.
- **Comparisons** align bucket to bucket: the previous period, or the same period last year.
- **Cumulative** and **rolling** (7, 28 or 90 days) are worked out over the buckets after the query.

## Money

A sum of money in several currencies is several sums, one per currency: `amount_sum` is a list. A report may ask for
the **base currency** instead, and then each amount is converted at the exchange rate of a date it names (each record's
own date, such as when an invoice was issued, or one date for all), from the core's rates by date, and the tile says
which. An amount with no rate for its date is left out and counted in a note, never converted at a guess. Every record
holding money names its entity, so any money report can group or filter by entity, and consolidation across entities
is a report, not a migration ([Core and apps](../product/core-and-apps.md#foundation-apps)).

## Scheduled reports

A report or dashboard can be sent on a schedule (daily, weekly on a day, monthly on a date, at a time in the
workspace's time zone), or when a metric crosses a threshold, as a trigger in workflows.

- **To members and teams only.** Each recipient's copy is worked out as them, as if they'd opened it, and a recipient
  who can see nothing of it gets nothing rather than an empty report.
- **What it holds:** the numbers and tables, as email every mail client draws, through `internal/template`, with a
  link to the live report; a CSV of a table when the sender asks and the recipient may export. Charts are links, not
  images, until a chart renderer earns its place.
- **Through notifications,** as notification email, metered as such, under each member's preferences and quiet hours.
- **Outside the workspace:** sending to an address that isn't a member's is an export, not a schedule: allowed only to
  someone with the export permission on every object it reads, as them, recorded in the security log, and never on a
  schedule that keeps running after they leave the workspace.

A schedule is a periodic job in `reporting`'s own queue ([background jobs](architecture.md#background-jobs)), keyed by
the schedule, spread across its hour.

## The reporting store

Step two is a new core service, `reporting`, which keeps definitions (metrics, reports, dashboards, goals, schedules)
from step one on, and adds the store when the first question needs it: a question across objects, the time a record
spends in each stage, or the past.

### What it keeps

The store is a projection, built by following change events ([consuming events](events.md#consuming-events)), in
`reporting`'s own schema:

- **A fact per record version:** the record's object and ID, its fields as of the change (typed columns for the fields
  reports use, the rest in `jsonb`), and the range of time the version held (`valid_from`, `valid_to`). So "the
  pipeline on March 1" is a read, not a reconstruction.
- **Its access inputs:** owner, team, shares and the subjects an external account reaches, from the same events, so
  the record policy's template applies here as on the owner's table. Restricted fields' values are kept, as change
  events carry them to the core's followers, and refused to callers who can't read them, as in step one. Sensitive
  fields' values never arrive.
- **Stage changes:** each `record.stage_changed`, with the time spent in the stage it left, so time in stage and
  conversion between stages are sums.
- **Rollups:** per metric, per day, per group, kept up to date as events arrive, for dashboards that ask the same
  question all day.

It's rebuilt from the owners' state by backfill, as any follower can be, so it's never the only copy of anything.

### Questions across apps

A report over the store may follow references from one object to another, the way the filter language reaches related
records: revenue (Invoicing's invoices) by the campaign that brought the customer (Campaigns' attribution, on the
contact). The store joins facts by the references their fields declare, never by guessing. The core still knows no
app: it learns their records from their events, and a join it can't make (a reference not declared) isn't offered.

### Freshness

The store lags its owners by the event spine's delay, seconds in the normal case. Each tile from the store says "as
of" the oldest cursor it read, and a lag past five minutes shows on the tile, not only on our own dashboards.

## When an analytics store earns its place

Postgres serves both steps first: indexes on facts by workspace, object and time, partitions by time, and rollups. A
column-oriented engine (a separate column database, or an embedded engine reading what Postgres keeps) takes over the
store's queries, behind the same compiler and the same permission template, when any of these is measured:

- a dashboard's queries over the store take more than 2 seconds at p95, for workspaces at the sizes we serve, with
  rollups in place;
- one workspace's facts pass 100 million rows, or all workspaces' pass what one Postgres cluster keeps without slowing
  the owners' work;
- tracked events arrive (wave 6, for Journeys) at millions a day per workspace, which the store would keep beside
  records' facts;
- following events into the store can't keep its lag under a minute.

What moving changes: only where the store's queries run. The definitions, the API, the permissions and which step
answers a report stay the same; the facts are rebuilt in the new engine by backfill, and both run side by side until
the new one's answers match. Syncing to a business's own data warehouse is a connector, at any size, and never a
reason to change ours.

## Metering

Reporting adds no meter. Numbers asked for by a token or an app are API requests, counted by the edge as any are; a
person's own views in the product aren't API usage. Scheduled reports are notification email. The store's cost is
covered by the records meter, as the records it reflects are already counted. A new cost would be a change to pricing,
never a meter of reporting's own.

## The tables

Every table is in `reporting`'s schema, tenant-owned, `tenant_id` leading its indexes, under forced row-level security.

| Table                                      | Kept                                                                  |
| ------------------------------------------ | --------------------------------------------------------------------- |
| `metrics`, `metric_versions`               | Metrics and their published versions.                                 |
| `reports`, `dashboards`, `dashboard_tiles` | Definitions, with their sharing.                                      |
| `goals`                                    | Targets, periods, and who they're for.                                |
| `schedules`                                | What's sent, to whom, when.                                           |
| `facts`                                    | Record versions with their valid ranges and access inputs (step two). |
| `stage_spans`                              | Time in each stage, per record (step two).                            |
| `rollups`                                  | Per metric, per day, per group (step two).                            |

## Proof

Every test against real Postgres, through the pooler in transaction mode, with two workspaces.

| Test                         | Shows                                                                                                                                |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| One language                 | For random filters, the aggregate's count equals the number of records the list returns.                                             |
| As the viewer                | Two members with different access see different totals on one dashboard, each equal to the sum over the records they can list.       |
| Restricted fields            | Measuring, grouping or filtering on a field the caller can't read is 422, and no combination of allowed requests reveals its values. |
| Tenancy                      | One workspace's aggregates, facts and rollups never include another's, with the filter forgotten.                                    |
| Money                        | Sums never cross currencies; conversion uses the named date's rate and leaves out what has none, saying so.                          |
| Time                         | Buckets across a daylight-saving change, a fiscal year not starting in January, and weeks starting on Monday or Sunday.              |
| Bounds                       | A query past the timeout or the cost check is refused with its message, and the owner's writes keep their latency meanwhile.         |
| The store matches its owners | Replaying every event and backfilling from state give the same facts; the store's totals equal step one's for the same question.     |
| Scheduled reports            | Each recipient's copy equals what they'd see opening it; a member who leaves stops receiving.                                        |

## Delivery plan

Each is one pull request, with its tests. Step one comes with wave 0's filter language; step two when the first
question across apps is asked, in wave 1 with Sales.

1. `docs(engineering): design reporting`: this page.
2. `feat(aggregate)`: `internal/aggregate`, the aggregates operation on the reference service, the OpenAPI check that
   every list has one, and the bounds.
3. `feat(reporting)`: the service; metrics, reports and dashboards as definitions; sharing; time series and money.
4. `feat(web)`: reports and dashboards in the app.
5. `feat(reporting)`: goals, scheduled reports through notifications, and thresholds as a trigger.
6. `feat(reporting)`: the store: facts from change events with their access inputs, stage spans, rollups, backfill,
   and questions across objects.
7. `feat(portal)`: dashboards published to the portal.

## Decided, and when to revisit

| Question                                | Decision                                                                                    | Revisit when                                                                                                 |
| --------------------------------------- | ------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Whose permissions a shared number keeps | The viewer's, always; the author's never.                                                   | Workspaces needing a total that people below it can't each see: then a stored, labelled figure, as goals do. |
| Restricted fields in reports            | Refused as measures, groups and filters to anyone who can't read them.                      | Never cheaply: it's what makes a total safe.                                                                 |
| Aggregates on the owner's database      | Yes, bounded, on a replica where there is one.                                              | Aggregates measurably slow owners' writes despite the bounds.                                                |
| The store's engine                      | Postgres, rebuilt from events and state.                                                    | Any trigger in [when an analytics store earns its place](#when-an-analytics-store-earns-its-place).          |
| Money across currencies                 | Per currency, or converted at a named date's rate; never silently.                          | Never cheaply.                                                                                               |
| Scheduled reports outside the workspace | Only as an export, by someone with the export permission, logged, stopping when they leave. | Workspaces asking to schedule reports to their customers: then through the portal, as external accounts.     |
| Charts in email                         | Links, not images.                                                                          | People asking for charts in the email itself.                                                                |
| A meter for reporting                   | None.                                                                                       | The store's cost per workspace outgrows what the records meter covers.                                       |

## What we follow

From the playbook, read on 2026-12-10: keep analytics off the production primary, and treat a read replica as buying
time, not a platform; carry data across by published events, with backfill from state; keep tenant isolation through
the copy, and restrict personal fields at the column; and leave the warehouse a business keeps to a connector.
