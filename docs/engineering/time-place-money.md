---
title: Time, place and money
description: >-
  How the core writes down a moment, a place and an amount, so every app means the same thing by them: instants and
  local times, recurrence and working calendars; addresses, areas, calendars and rules per place; amounts, currencies,
  rates, tax and the entity on every money record.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: nothing here is built yet. It settles three capabilities
[Universal capabilities](../product/universal-capabilities.md) names as the core's
([time zones and recurrence](../product/universal-capabilities.md#time-zones-dates-and-recurrence),
[calendars and scheduling](../product/universal-capabilities.md#calendars-availability-and-scheduling),
[addresses and maps](../product/universal-capabilities.md#addresses-geography-and-maps),
[money and quantities](../product/universal-capabilities.md#money-and-quantities)), and one decision
[Core and apps](../product/core-and-apps.md#foundation-apps) says must be made before the first money record is stored:
the entity on it. Every rule in [AGENTS.md](../../AGENTS.md) applies.

Time, place and money are values more than they are services: most of this page is how a value is written on the wire,
stored in Postgres and computed in Go, so that a date, an address or an amount behaves the same in every app, filter,
template, export and sync. The field types themselves (their keys, how an object declares one, their filter operators)
are [objects and fields](objects-and-fields.md#the-field-types)' list, and this page adds no second one: for each type
it names, it defines the value, and [what this asks of objects and fields](#what-this-asks-of-objects-and-fields)
collects what it needs from that design.

## The decisions

1. **Four kinds of time, never mixed.** An **instant** is a moment, in UTC. A **date** is a day, with no zone. A **local
   time** is a wall-clock time with its IANA zone, the source of truth for anything planned. A **duration** is an exact
   length or a calendar period, said which. Each has one wire form and one column type ([time](#time)).
2. **The zone belongs to the place**, then the member, then the workspace. One zone database, the Go toolchain's, does
   every conversion; Postgres never converts between zones ([one zone database](#one-zone-database)).
3. **Recurrence is RFC 5545**, its rule, exceptions and additions, anchored at a local time. Occurrences that become
   records are made ahead over a horizon, each keyed by its series and original start, so making them again changes
   nothing ([recurrence](#recurrence)).
4. **Working calendars layer**: the workspace's, a location's, an area's, a resource's, each overriding what it
   inherits. Every question about open hours, closures or business days reads the layered result
   ([working calendars](#working-calendars)).
5. **A new core service, `places`**, keeps the business's own locations, areas (service areas, territories), the
   calendars of places, disruptions and place rules, and the geocoder's results ([places](#places)).
6. **Geocoding and travel times are provider contracts**, Harbinger's own provider on open map data, others
   pluggable, and every point records its source and what its license lets us keep
   ([geocoding](#geocoding-behind-a-provider)).
7. **An amount is an integer in its currency's minor units, with its currency**, always together. Rates and unit prices,
   which need finer precision, are exact decimal strings in minor units ([amounts](#amounts)).
8. **Rounding happens once**, at points this page names, half to even unless a rule says otherwise, and every split
   sums exactly to its whole ([rounding](#rounding)).
9. **Exchange rates and tax are provider contracts**: rates by date for reporting and quoted rates for transactions;
   tax a quote until a document is finalized, then a snapshot ([exchange rates](#currencies-and-exchange-rates),
   [tax](#tax)).
10. **Every record that holds money names its entity**, from the first one stored: the legal company it belongs to
    ([the entity on every money record](#the-entity-on-every-money-record)).

## Time

### The four kinds

| Kind           | What it is                                                           | On the wire                                                  | In Postgres                                                               | Names end in                    |
| -------------- | -------------------------------------------------------------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------- | ------------------------------- |
| **Instant**    | A moment that happened, or a fixed one: when a payment was captured. | RFC 3339 in UTC, `Z`: `"2026-12-10T14:23:45Z"`               | `timestamptz`                                                             | `_at`                           |
| **Date**       | A day on a calendar: a due date, a birthday, a business date.        | `"2026-12-10"`                                               | `date`                                                                    | `_on`                           |
| **Local time** | A wall-clock time somewhere: a visit at 9:00 in Denver next July.    | `{"local": "2027-07-14T09:00:00", "zone": "America/Denver"}` | `timestamp` and `text` (the zone), and the instant derived, `timestamptz` | `_at` with the object           |
| **Duration**   | A length: an exact one (time worked) or a calendar one (a month).    | Exact: whole seconds, `5400`. Calendar: ISO 8601, `"P1M"`    | `bigint` seconds for exact, `interval` for calendar                       | `_duration`, or the field's key |

**Instants** are what every response already has ([requests](architecture.md#requests)). Nothing stores an offset
other than `Z`, and nothing stores seconds since an epoch.

**A date is never midnight UTC.** `2026-12-10` encoded as `2026-12-10T00:00:00Z` is December 9 to anyone west of
Greenwich. A record's **business date** (the day a sale counts toward, the day of a time entry) is computed once,
when the record is written, from the instant and the place's zone, and stored beside the instant; reports and payouts
read the stored date rather than deriving it with their own idea of the zone. A shift past midnight is still one
day's work, as [time entries](../product/universal-capabilities.md#time-entries) ask.

**A local time is what a person meant.** Anything planned (a booking, a visit, a reminder, a schedule's next run) is
kept as the wall-clock time and the IANA zone, never an offset: `-06:00` is the zone's offset at one moment, and
governments change their rules, sometimes with weeks of notice. The owner also keeps the instant derived from it, for
sorting, ranges and exclusion constraints, and that derived instant is recomputed whenever the zone's rules change
([one zone database](#one-zone-database)). A local time in the past is an instant that happened: once it has, the
derived instant is fixed and the rule change no longer moves it.

**Durations say which kind they are.** An **exact** duration is a fixed number of seconds (time worked, a job's
length, a buffer between bookings): whole seconds, a JSON number, stored as `bigint`, as objects and fields' `duration`
type has it, and shown to people as hours and minutes. A **calendar period** has no fixed length (a 14-day trial, a
monthly term, a 3-month notice period): written in ISO 8601 with years, months, weeks and days (`P1M`, `P14D`), stored
as Postgres's `interval`, which keeps months, days and seconds apart. `P1D` across a clock change is 23 or 25 hours,
and `P1M` from January 31 ends at the end of February: that's what a customer means by them. Machine durations in
operations (a timeout, a lifetime) stay integers with their unit in the name (`expires_in_seconds`), as the API has
them.

**Ranges are half-open.** A range of instants is `[start, end)`: `{"start_at": ..., "end_at": ...}` on the wire,
`tstzrange` in Postgres, so a booking from 9 to 10 and one from 10 to 11 don't overlap, and Postgres's exclusion
constraints refuse a double booking ([capacity and multi-resource booking](../product/universal-capabilities.md#capacity-and-multi-resource-booking)).
A range of dates is inclusive of both days on the wire (`{"start_on", "end_on"}`, as people say "Monday to Friday")
and a `daterange` in Postgres.

**An arrival window is a local range, apart from the slot.** "Between 8 and 12" is a promise kept as two local times
and a zone, separate from the range the work occupies ("9:40 to 10:25"), so a route can move the slot inside the
window without breaking the promise, and anything that would move it outside is a change the customer is told about.

### Which zone

A local time's zone comes from, in order:

1. **The place it happens at**: the location, the customer's place, the service area. A visit in Phoenix is in
   `America/Phoenix` whatever zone the dispatcher sits in. The zone is derived from the place's point when it's
   geocoded ([geocoding](#geocoding-behind-a-provider)) and may be set by hand.
2. **The member it's for**, for what has no place: a reminder, a personal task, a meeting with no room.
3. **The workspace**, whose zone is set when it's made (from the browser that makes it, confirmed on the form) and
   always present.

What a person sees is in their own zone by default, with the place's zone shown beside any local time that isn't
theirs ("9:00 MST, 11:00 your time"). Sending in a recipient's morning, and quiet hours, use the recipient's zone: the
endpoint's, from its place or its number's region, else the workspace's
([frequency caps and quiet hours](../product/universal-capabilities.md#frequency-caps-and-quiet-hours)).

### One zone database

Every conversion between a local time and an instant runs in Go, against one copy of the IANA zone database: the Go
toolchain's `zoneinfo.zip`, which the API's image carries and names in `ZONEINFO`, so a zone's rules change only when
the toolchain does, in a reviewed change, and every process converts alike. Postgres stores instants and never
converts between zones: no `AT TIME ZONE`, no `timezone()` in a query, which a test over every service's queries
refuses. Its own zone database is another version, on another schedule.

When the database changes, the instants derived from future local times may move. At startup, each service that
keeps local times compares a fingerprint of each zone it uses (its transitions over the next ten years) with the one
it last recorded; for each zone that changed, a job recomputes the derived instants of local times still in the
future, in that zone, as an ordinary write with its change event, so bookings, reminders and routes see the new
instant. A changed instant on something already promised to a customer is a change like any other: the owner decides
whether the customer is told.

**Clock changes follow RFC 5545.** A local time that doesn't exist (2:30 on the morning clocks go forward) is read
with the offset before the gap, so it lands at 3:30; a local time that happens twice (1:30 on the morning clocks go
back) is the first of the two. JavaScript's `Temporal` calls this "compatible", so the web apps and the API agree
without a rule of their own.

### Recurrence

A recurring thing (a visit every quarter, an invoice every month, a task every Monday, a rotation, a calendar event)
is an RFC 5545 rule anchored at a local time:

```json
{
  "rule": "FREQ=MONTHLY;INTERVAL=3;BYDAY=1MO",
  "starts": "2027-01-04T09:00:00",
  "zone": "America/Denver",
  "exclusions": ["2027-04-05T09:00:00"],
  "additions": []
}
```

- **The anchor is local**: `starts` in `zone`, as objects and fields' `recurrence` type writes it, with `exclusions`
  and `additions` as local times in the same zone, so 9:00 stays 9:00 across every clock change. A rule anchored in
  UTC drifts an hour twice a year.
- **The rule is RRULE's grammar**, kept as its string, checked when it's written. Every part is taken except
  `FREQ=SECONDLY` and `FREQ=MINUTELY`, which no business schedule needs and which make expansion unbounded. A rule
  with neither `COUNT` nor `UNTIL` runs forever, and is expanded only over a window.
- **The set is the rule's occurrences, plus `additions` (RDATE), minus `exclusions` (EXDATE).**
- **Expansion is a platform package**, `internal/recurrence`, over a maintained Go library for RRULE (chosen when the
  package is built, by our rule for dependencies), never hand-written: month ends, fifth weekdays and clock changes are
  where hand-written expansion fails. It answers the occurrences in a window, as local times and their instants, and
  is the only code that expands a rule. The phone app expands the same rules with a library of the same grammar, and
  a shared set of cases (the RFC's own examples, and ours) runs against both.
- **Working calendars apply after expansion, never inside the rule.** "Every Monday, but not on holidays" is a rule
  and a calendar, not a longer rule: an occurrence on a closed day moves by the owner's policy (the next working day,
  the previous one, or skip it), so a new holiday reaches every series without editing any.

**Changing one occurrence, or this and every one after.** The hard question the capability left open:

- **One occurrence** is an **override**: a row keyed by the series and the occurrence's original start (RFC 5545's
  `RECURRENCE-ID`), holding what differs (a new time, a cancellation). Expanding again never loses it, because the key
  is the original start, not the new one.
- **This and every one after** splits the series: the old one gets an `UNTIL` just before the occurrence, and a new
  series starts at it with the new rule, linked to the old as its continuation. History stays as it happened.

**Occurrences that are records are made ahead.** A visit or an invoice from an agreement's recurrence is a record of
its own, assigned, routed and billed. The owner makes them ahead, over a horizon its object sets (a quarter's visits,
the next invoice), in a scheduled job, each keyed by the series and its original start under a unique constraint, so
the job can run again or twice with nothing made twice. Occurrences that aren't records (a calendar's events, a
reminder's times) are expanded when they're read.

### Working calendars

A **working calendar** says when something is open: weekly hours, and exceptions by date.

```json
{
  "zone": "America/Denver",
  "weekly": {
    "mon": [
      { "from": "08:00", "to": "12:00" },
      { "from": "13:00", "to": "17:00" }
    ],
    "tue": [{ "from": "08:00", "to": "17:00" }],
    "sun": []
  },
  "exceptions": [
    { "on": "2026-12-24", "hours": [{ "from": "08:00", "to": "12:00" }], "reason": "Christmas Eve" },
    { "on": "2026-12-26", "hours": [{ "from": "08:00", "to": "17:00" }], "reason": "Make-up day" }
  ],
  "holiday_sets": ["us-federal"]
}
```

- **Hours are local, several a day.** An interval may run past midnight (`"from": "22:00", "to": "06:00"`), and belongs
  to the day it starts on. A weekday with no hours is closed (closed Sundays).
- **Exceptions are by date**: closed, or open with other hours; a make-up day is an exception that opens a day that's
  normally closed.
- **Holidays come from holiday sets**: named, effective-dated lists of dates with their observance (a holiday on a
  Saturday observed the Friday before, or not; on a Sunday, the Monday after). Public holidays by country and region
  ship as an open dataset in this repository, curated the way the
  [jurisdiction rules](../product/universal-capabilities.md#jurisdiction-rules-as-data) are, with a source, an owner
  and a checked-on date, loaded years ahead; a workspace adds its own sets, and a company calendar's holidays
  ([shared calendars](../product/universal-capabilities.md#shared-calendars)) are one.
- **Calendars are versioned data**: each change is a new version, and anything computed from one records which.

**Calendars layer.** Each place keeps its own, over the workspace's: the workspace, then a location, then an area it
serves, then a resource that belongs to it. A layer may replace the hours it inherits, add closures, cancel an
inherited closure (this branch opens on a public holiday), or add holiday sets. The **layered calendar** is the answer
everything reads: slot-finding, routing, reminders, deadlines and the jurisdiction rules' business days.

![Four layers, the workspace's calendar at the bottom, then a location's, an area's and a resource's, each overriding what it inherits; holiday sets and shared calendars feed closures in, disruptions close an area for a period, and slot-finding, routing, deadlines and reminders read the layered result](diagrams/working-calendars.svg)

**Business days are a calendar's arithmetic.** `internal/calendar` answers the open intervals in a range, whether a
moment is open, and business-day arithmetic ("3 business days after signing") over a layered calendar. Rules that
count days by law name their own calendar from the rules dataset (a cooling-off rule counts every day but Sundays and
federal holidays; another counts bank days), never "the business's": what a law counts is data, as every legal window
is. **A deadline is stored with its inputs**: the start, the zone, the rule and the calendar's version, so a deadline a
customer was shown never changes silently when a holiday table is corrected, and a correction finds exactly the
deadlines it affects.

## Places

### The `places` service

What the core keeps about where things happen is one new core service, `places`, tenant-owned like every service, with
its own schema, client and events:

| What            | What it is                                                                                                                                                       | TypeID       |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------ |
| **Locations**   | The business's own places: an office, a branch, a depot, a warehouse, a yard. An address, a point, a zone, a working calendar, an entity, and a parent location. | `location`   |
| **Areas**       | Named shapes on the map, by kind: a service area, a territory, a workspace's own kind. Effective-dated, so a redrawn boundary applies from a day.                | `area`       |
| **Calendars**   | The working calendar of the workspace, each location, each area and any other place, versioned.                                                                  | `calendar`   |
| **Disruptions** | Something that hits an area for a period: severe weather, a disaster, an outage, a closed road.                                                                  | `disruption` |
| **Place rules** | Rules on a place, an area or a customer's property, checked before work is done there.                                                                           | `placerule`  |
| **Geocodes**    | What the geocoder answered for an address, with its source, precision and license.                                                                               | none         |

**Locations are the core's because they're needed before the organization is modelled.** Calendars per place, the
offices [Routing](../product/universal-capabilities.md#routing)'s policies are set by, the warehouse Inventory keeps
stock in and the entity a branch bills as all need them in waves 2 and 3; [the organization](../product/universal-capabilities.md#the-organization)'s
units, in wave 5, point at locations rather than replacing them.

**Any object can be a place.** A customer's service place in Customers, a site in Projects, a room in Scheduling: an
object marks itself a place in its definition, naming its address field, and then its records may carry a calendar
layer, place rules and a parent location, which `places` keeps by the record's reference. `places` learns each
place's point and zone from the owner's change events, and keeps them in a projection with a spatial index, so "every
place in this area" is one query, whichever app owns the places. It never reads another service's tables.

`places` uses PostGIS (`geography` points and polygons, a GiST index, `ST_DWithin` and `ST_Covers`). The managed
Postgres in each environment must offer it, checked before the first area is stored; it's the one extension this page
asks for.

### Addresses

An address is structured, in its country's shape, and keeps what was typed:

```json
{
  "country": "US",
  "lines": ["1550 Wewatta St", "Suite 200"],
  "dependent_locality": null,
  "locality": "Denver",
  "region": "CO",
  "postal_code": "80202",
  "sorting_code": null,
  "location": {
    "point": { "latitude": 39.752732, "longitude": -105.000652 },
    "precision": "rooftop",
    "source": "person_pin"
  },
  "zone": "America/Denver",
  "validation": "validated"
}
```

- **The country leads**, ISO 3166-1 alpha-2, required, and decides which other parts exist and in what order, from an
  open dataset of each country's address format. A required `region` is a bug for most of the world, so nothing but
  the country and one line is required everywhere.
- **Lines plus administrative levels**, never `street`, `city`, `state`, `zip`: the levels are named for what they are
  (region, locality, dependent locality), as the common postal address model names them, and formatted for display in
  the country's order.
- **`location`, `zone` and `validation` are read-only**: filled by geocoding and validation, or by a person's pin
  through the operation that confirms one. The rest is what a person entered or confirmed, always ours to keep.
- **Normalized on write** in one way, everywhere: Unicode NFC, whitespace collapsed, the country upper-cased; and a
  **match key** (the parts lower-cased, abbreviations expanded, punctuation removed) kept beside it, so duplicates are
  found without the geocoder.
- **`validation`** is `unvalidated`, `validated`, `customer_asserted` (no provider knows it yet: new construction, a
  private road; used as entered and checked again on a schedule) or `overridden` (a person kept their version over the
  provider's).
- **A document copies the address.** An invoice, a quote or a visit stores the address as it stood, so editing a
  customer's address changes what comes next, never what was sent.
- **A gate or door code is not part of the address.** It's a restricted, encrypted field on the place
  ([secrets at rest](secrets.md)), shown only to those assigned to work there and only while they are.

Three questions an address answers, kept apart, never derived from each other: where mail goes (the postal address),
where someone drives to and which area serves it (the point, tested against our areas), and which jurisdictions tax or
regulate it (the point, tested against legal boundaries by the tax provider). A postal code is a mail route, not an
area: nothing in the core computes a territory or a tax from one.

### Coordinates and areas

**A point** is WGS 84 in decimal degrees, written as named fields, as objects and fields' `geo_point` type has it:
`{"latitude": 39.752732, "longitude": -105.000652}`. Names make the order impossible to get wrong; GeoJSON's bare
`[longitude, latitude]` pair is for shapes, and one function converts at the boundary with a map library. Six decimal
places on the way out (about 10 centimetres): more digits say nothing about how accurate the point is, which its
precision says. Stored as `geography(Point, 4326)`. Every stored point carries its **precision** (`rooftop`, `parcel`, `street`, `locality`,
`postal_code`) and its **source**, and uses are gated on precision: a postal-code point is fine for a regional report
and wrong for a route, so routing and area membership ask for `street` or better, and ask a person for a pin when it
isn't.

**An area** is a GeoJSON geometry (RFC 7946), a `Polygon` or `MultiPolygon`, with a kind, a name, its effective dates
and, optionally, the location that serves it. Within a kind, areas don't overlap unless the kind allows it
(territories don't, by default; marketing regions may). Drawn on the map, imported from a file, or made from postal
codes' published shapes as a starting point.

**Membership is stored, not recomputed silently.** A place's areas are worked out when its point arrives or changes,
and stored with the area's version, so "this customer is in the north territory" doesn't change because someone
redrew a line yesterday. Redrawing an area makes a new version from a date, and a job moves the places it affects from
that date, after a preview of what moves, the way Routing previews a plan before it's published. Every move is a
change event, so assignment rules, Routing and reports follow it.

### Geocoding behind a provider

Geocoding (an address to a point), reverse geocoding, address suggestions while typing, validation, the zone at a
point, and travel times between points are **provider contracts** in the core, each
[swappable both ways](../product/universal-capabilities.md#replace-or-integrate):

```go
// Geocoder turns addresses into points. Harbinger's own is one implementation; each outside provider is another.
type Geocoder interface {
	Geocode(ctx context.Context, a Address) (Geocode, error)
	Reverse(ctx context.Context, p Point) ([]Address, error)
	Suggest(ctx context.Context, q SuggestQuery) ([]Suggestion, error)
}

// Geocode is a point and everything needed to decide what may be done with it.
type Geocode struct {
	Point     Point
	Precision Precision
	Source    string    // the provider's key
	Keep      Retention // how long its license lets us keep the point: forever, for the contract's term, or N days
	Standard  *Address  // the provider's standardized form, kept under the same Retention
}
```

- **Harbinger's own provider runs on open map data**: a self-hosted geocoder on OpenStreetMap and open address data,
  beside the self-hosted travel-time engine [Routing](../product/universal-capabilities.md#routing) already names,
  with the attribution the data's license asks. Its points may be kept for good. A self-hosted installation runs it,
  or brings another provider.
- **Every point records what its license allows.** Some commercial providers let a point be kept for good, some only
  for the contract's term, some for 30 days, and some forbid building areas or reports on their points at all. `Keep`
  says which; a job deletes points past their time, and area membership is worked out only from points the license
  lets us keep and build on. A provider's answer that may not be kept is still fine for what it's shown for (a map in
  the moment, a suggestion while typing).
- **A person's pin wins.** A pin a customer confirms, or a technician drops on site, is the business's own point, kept
  for good, and replaces a provider's for everything that reads the place.
- **Only one call is on a request's path**: suggestions while someone types, from the web app through the API. Saving
  an address writes it with a geocoding job in the same transaction ([background jobs](architecture.md#background-jobs));
  the job geocodes, validates, derives the zone, keeps the answer, and the owner's record is updated through its
  client. A slow provider delays a job, never a save. Readers (dispatch, routing, areas, reports) read stored points
  and never call a provider.
- **Answers are kept per address, not per record**: one geocode for a building of two hundred customers, keyed by the
  match key, refreshed on a rolling schedule so no refresh comes all at once.
- **Counted at the chokepoint.** Each provider call is counted per workspace from the start, as every chokepoint is;
  it's billed only through a change to [pricing](../product/pricing.md), as any new meter is.

**Travel times** follow the same contract shape (`TravelTimes(ctx, from, to []Point, departing time.Time,
profile)`), cached by origin, destination, hour of the week and profile, and their design is Routing's.

### Calendars per place, disruptions and place rules

**A place's calendar** is a layer over its parent's ([working calendars](#working-calendars)): a location over the
workspace, an area over the location that serves it, a customer's place over its area, a resource over the place it
belongs to. A shared calendar's holidays and closures ([shared calendars](../product/universal-capabilities.md#shared-calendars))
feed a layer by subscription, so a company holiday entered once closes every place that follows it.

**A disruption** is an area, a period and a reason, declared by hand or arriving from a weather or alerts provider
through an adapter. Declaring one closes the area for the period in every layered calendar under it, and publishes
`places.disruption.declared`. `places` doesn't know whose bookings, visits or routes are there, and mustn't: each app
that holds work at places follows the event, finds its own records whose place lies in the area and whose time falls
in the period, and proposes a change for each under the place's policy (its make-up days, its priority, keeping each
customer's day), recorded on the disruption through `places`' client. A person reviews the proposals on one screen and
accepts them, all or some; `places.disruption.accepted` carries what was accepted, each owner applies its own, the
customers affected are told through [messaging](../product/universal-capabilities.md#messaging-channels) under their
consent, and every record touched has the disruption in its history.

**A place rule** is an effective-dated rule on a place, an area or a customer's property, with a condition in the one
[expression language](../product/universal-capabilities.md#one-filter-and-expression-language) and an effect:

| Effect      | What it does                                                                                         | Example                                                             |
| ----------- | ---------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| **Block**   | The action is refused, with the rule's reason.                                                       | A do-not-knock list; "no interior work".                            |
| **Require** | The action waits for a step: a notice sent so many days before, a confirmation, a person's approval. | A registry asking for 48 hours' notice to anyone within 100 metres. |
| **Inform**  | Shown to whoever acts, and recorded that they saw it.                                                | Gate code, pets inside, a school next door.                         |

Before acting at a place, Scheduling, Routing and the phone app ask `places` to check the action
(`Check(ctx, action, place, period, actor)`), and get back allowed, blocked with reasons, or the steps required. A step
done is recorded on the record it was for. Registries a rule draws on (people who must be notified, sensitive sites
nearby) are **datasets**: imported, kept current by scheduled refreshes, their points and radii in `places`, and
restricted, since some hold personal data. Offline, the phone holds the rules and calendars for the places on its
route and checks them there, and the server checks again when the work arrives, as
[the offline contract](../product/universal-capabilities.md#in-the-field-and-offline) has reference material do.

## Money

### Amounts

An amount is an integer count of its currency's minor unit, and its currency, always together:

```json
{ "amount": 1999, "currency": "USD" }
```

That's $19.99; `{"amount": 1999, "currency": "JPY"}` is ¥1,999, and `{"amount": 1999, "currency": "KWD"}` is 1.999
dinars.

- **Never a float, and never a decimal string for an amount.** A string is exact, but the first client that parses it
  as a number is back to floats, and `"1000"` hides whether it's ¥1,000 or $1,000.00. An integer in minor units
  makes every reader look up the currency's exponent, once, from one table, and compares exactly.
- **The currency is never implied.** ISO 4217's alphabetic code, upper case, on every amount, with no default
  currency anywhere. Two amounts in different currencies are never added: `internal/money` refuses it rather than
  returning a number that means nothing.
- **Exponents come from one table**, ISO 4217's, in `internal/money`. Where a provider disagrees with the standard (a
  payment provider writing a zero-exponent currency with two decimals), its adapter converts at its boundary, with a
  test for every currency enabled.
- **Stored as `bigint` and `char(3)`**, named in pairs for what they hold (`total_amount`, `total_currency`, or one
  `currency` for a document whose amounts all share it). `bigint`, because `integer` runs out at about 21 million
  dollars in cents.
- **Positive in requests**; the operation says the direction (a refund, a payout, a credit note). Signed amounts
  appear only in ledgers, where debits and credits sum to zero.
- **Displayed only at the edge**, by the reader's [locale](../product/universal-capabilities.md#language-and-locale)
  and the amount's own currency: a German reader billed in dollars sees `1.234,56 $`.

**Rates and unit prices are exact decimals.** A price per unit or a rate per hour often needs more precision than the
minor unit (a meter priced at a fraction of a cent, a fuel surcharge per kilometre), so a **rate** is an exact decimal
string, in minor units, with its currency and its unit:

```json
{ "amount": "1250", "currency": "USD", "per": "hour" }
{ "amount": "0.35", "currency": "USD", "per": "each" }
```

$12.50 an hour, and 0.35 of a cent each. Minor units in both, so a reader never switches scale between an amount and a
rate; up to 12 decimal places; stored as `numeric`. A quantity at a rate becomes an amount only through
`internal/money`, rounded once ([rounding](#rounding)).

**Quantities** are an exact decimal string and a unit (`{"value": "2.5", "unit": "hour"}`), stored as `numeric` and
`text`. Units come from a registry in `internal/money`: the core's (each, hour, kilogram, litre, metre and the like,
with conversions within a dimension), and an item's own packagings (a case of 12), which are Catalog's. A quantity
is never converted across dimensions.

### Rounding

Rounding happens once, at a point that's named, by a rule that's named:

- **Compute exactly, round at the end.** `internal/money` computes with an exact decimal type (never `float64`) and
  rounds to minor units only where the page's rules below say.
- **Half to even** by default: half-up sends every `.5` the same way, and over millions of lines the error runs one
  way. Where a law, a tax authority or a payment network asks for another rule, the rule is data
  ([jurisdiction rules](../product/universal-capabilities.md#jurisdiction-rules-as-data)), applied per entity and
  recorded with what it produced.
- **Where a document rounds**: each line's amount (quantity at a rate, rounded); each line's discount; and tax, per line
  or per document by the entity's setting, which comes from the rules for where it's registered. The document's total
  is the sum of rounded parts, never a rounding of its own.
- **Splits sum to the whole.** Splitting $10.00 three ways is `334 + 333 + 333`, the remainder going to parts in a
  fixed order (largest fraction first, then position), so the same split always comes out the same. A document-level
  discount allocated across lines, a deposit across instalments and a payment across invoices all use it.
- **Cash rounding is a line.** Where a currency's smallest coin is bigger than its minor unit, rounding a cash total
  to it is a line of its own, never folded into the total.

The test for every calculation in `internal/money`: the parts sum exactly to the whole.

Harbinger Cloud's own bill ([Billing and entitlements](billing.md)) rounds half up, per meter, by its own rules; it's
a different thing from what this page gives a workspace's apps, and keeps them.

### Currencies and exchange rates

- **A workspace has a base currency**, for reports across currencies, set when it's made. **Each entity has its
  functional currency**, the one its books are kept in. **Each money record has its own currency**, which needn't be
  either.
- **Converting keeps both amounts and the rate.** A payment taken in euros for an entity that keeps its books in
  dollars stores the amount in each, each in its own minor units, the rate between them as a decimal string, and the
  rate's ID. Both amounts are facts: recomputing one from the other drifts from what actually settled.
- **Reports convert, records don't.** A total across currencies is computed for the report, at a stated rate by the
  stated policy (the rate on each record's date, or the period's last), and never stored as the record's truth.
- **Refunds are in the currency that was paid.**

**Exchange rates are a provider contract**, swappable both ways, with two kinds of rate:

| Kind          | What it's for                                                                    | Where it's kept                                                                                                         |
| ------------- | -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| **Reference** | Reporting and estimates: a rate per currency pair per day.                       | A platform table every workspace reads, filled daily by the reference provider; and a workspace's own rates, which win. |
| **Quote**     | A transaction: a rate with an ID and an expiry, at which money will really move. | With the record that used it, by the payment provider or another that quotes.                                           |

Harbinger's own reference provider reads rates central banks publish, which are for information and reporting, never
for moving money: a price shown in another currency at checkout is backed by a quote with an expiry, and when it
expires the price is quoted again. A workspace may enter its own rates (its bank's, its auditor's) by date, and those
win for its reports.

### Tax

**Prices say whether tax is in them.** Every price carries its tax behavior, `exclusive` (tax added on top, as in the
United States and Canada) or `inclusive` (tax already in it, as in most of the world). It's set when the price is made
and fixed once a document has used it: changing it would change what every past document meant.

```json
{
  "unit_price": { "amount": "11900", "currency": "EUR", "per": "each" },
  "tax_behavior": "inclusive",
  "tax_code": "general"
}
```

- **Exclusive:** the line's taxable amount is its amount; its tax is that at the rate, rounded; the customer pays the
  sum.
- **Inclusive:** the line's amount is what the customer pays; its tax is `amount × rate ÷ (1 + rate)`, rounded; the
  taxable amount is what's left, so the two always sum to what was shown.
- **One document, one behavior.** A document's lines are all inclusive or all exclusive, as its entity's market sets;
  a price of the other behavior is converted for the document, and the document records that it was.

**Tax is a provider contract** the core defines, which an app or a connector can fill, swappable both ways
([money and quantities](../product/universal-capabilities.md#money-and-quantities)). Given an entity, its lines (each
with its amount, quantity, tax code and behavior), where it's sold from and where it's delivered or done (two places,
both points as well as addresses), the customer's tax status and IDs, and the date, the provider answers each line's
taxes by jurisdiction: the rate, the taxable amount, the tax, and the reason (`taxable`, `exempt`, `reverse_charge`,
`zero_rated`, `not_registered`). Harbinger's own provider is a **rate table** a workspace fills: rates by area
([areas](#coordinates-and-areas)) and tax code, effective-dated. A tax provider app brings the rest of the world.

- **Every item carries a tax code**, never a "taxable" flag: what it is, from the provider's catalog; the provider
  decides what that means where.
- **Tax is a quote until a document is finalized**: on a cart, an estimate or a draft, it may change, and is labelled
  an estimate wherever it shows, offline above all. Finalizing calls the provider to commit, and the document keeps
  its whole answer per line (jurisdictions, rates, amounts, reasons, the provider and its transaction's ID), never
  computed again. A correction is a credit note, with its own tax lines at the original's rates.
- **Registrations are the entity's, dated**: where it's registered to collect, from when. A tax of zero where one was
  expected is a configuration question, and the provider's reason says which.
- **Exemptions are documents**, with the jurisdictions they cover, a reason and an expiry: files with an expiry and a
  verifier, as [requirements](../product/universal-capabilities.md#requirements-and-eligibility) keep them. A line
  exempted points at the certificate that allowed it.
- **When the provider is down**, a document's policy decides, never a timeout: wait, finalize later, or use the last
  quote and reconcile, each recorded.

What tax a business owes, and filing it, stay the business's and its provider's
([shared responsibility](../product/universal-capabilities.md#shared-responsibility)).

### The entity on every money record

A workspace may run several legal entities, as many as it has, at no cost per entity. Every record that holds money
names the entity it belongs to, from the first one stored, so consolidation across entities is a report later, never
a migration ([Core and apps](../product/core-and-apps.md#foundation-apps)).

- **Entities are the core's, in `tenants`**, beside the workspace's other settings: a legal name, a country, a
  functional currency, tax IDs and registrations, a fiscal year, its address (a location), and its own numbering for
  the documents numbering must keep apart. TypeID `entity`. Every workspace has one from the moment it's made, named
  for the workspace, its default; adding more is a setting, never a plan.
- **Every object with a money field has an `entity` system field.** Not only invoices and payments: a deal's value, a
  time entry's rates, a stored-value balance, an asset's cost. It's one column, and deciding later which objects
  "really" held money would be the migration this rule exists to avoid. The field is required, and set when the record
  is made from its context, in order: what the operation names; the record it's made from (a quote's invoice, an
  agreement's visits); its customer's entity; its location's entity; the workspace's default.
- **A document's entity is fixed once it's finalized.** Before then it may change; after, a document for another
  entity is a credit note and a new document. A document's lines belong to its entity: no line of another's.
- **Permissions, numbering, tax registrations and bank accounts hang off it** as they come: a role scoped to an
  entity ([scoped security](../product/core-and-apps.md#not-now-never-precluded)), gapless numbers per entity where
  law asks, registrations per entity, and Accounting's ledgers per entity in wave 6.
- **Intercompany** (one entity billing another) is Accounting's, then.

## What this asks of objects and fields

[Objects and fields](objects-and-fields.md#the-field-types) keeps the one list of field types; this page defines the
values of the types it names, and needs these from that design:

- **The types it names, with the values above:** `date`; `datetime`, an instant; `duration`, whole seconds;
  `recurrence`, its `rule`, `starts` and `zone`, with `exclusions` and `additions`; `money`, `rate` and `quantity`;
  `address`; `geo_point`; `area`.
- **Two kinds it adds:** a local time (a `datetime` field whose value is `{"local", "zone"}`, chosen when the field
  is defined and fixed after), and a calendar period (ISO 8601, `P1M`), beside `duration`'s exact seconds.
- **The address's other parts**: `dependent_locality` and `sorting_code` where a country uses them, and the read-only
  `location`, `zone` and `validation`.
- **Each type's operators in the filter language**, among them: within a distance of a point, within an area, nearest
  first, for places; on a date, in a range, relative to today in the reader's zone, for times; equal to an amount in a
  currency, and never across currencies, for money.
- **System fields** it relies on: `entity`, on every object with a money field; and the place flag on an object's
  definition, naming its address field.
- **Effective dating**, which areas, calendars, place rules and rates use, as the
  [capability](../product/universal-capabilities.md#effective-dating) describes it.
- **Restricted fields**, for gate codes, registries' personal data, and costs.

## What changes where

| Where                                                          | What changes                                                                                                                                                      |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `internal/timex` (new)                                         | The value types: `Date`, `Local` (a wall-clock time and its zone), `Period`, ranges; their JSON forms, their columns, and converting a local time to its instant. |
| `internal/recurrence` (new)                                    | Rules, overrides, splitting a series, expansion in a window, and the shared cases the phone app runs too.                                                         |
| `internal/calendar` (new)                                      | Working calendars, layering, holiday sets, open intervals and business-day arithmetic.                                                                            |
| `internal/money` (new)                                         | Amounts, rates and quantities; the ISO 4217 table; exact arithmetic, rounding, allocation; units and their conversions.                                           |
| `internal/geo` (new)                                           | Addresses (format, normalization, match keys), points, areas' GeoJSON; the geocoder, travel-time, rate and tax provider contracts' Go types.                      |
| `services/places` (new)                                        | Locations, areas, calendars, disruptions, place rules, the places projection and geocodes; its events, client and operations.                                     |
| `services/tenants`                                             | The workspace's zone and base currency; entities, with the default made beside each workspace.                                                                    |
| `internal/typeid/prefixes.go`                                  | `location`, `area`, `calendar`, `disruption`, `placerule`, `entity`.                                                                                              |
| `.docker/api.Dockerfile`                                       | The toolchain's `zoneinfo.zip`, and `ZONEINFO` pointing at it.                                                                                                    |
| The open datasets                                              | Public holiday sets, beside the jurisdiction rules, each row with its source, owner and checked-on date.                                                          |
| [Universal capabilities](../product/universal-capabilities.md) | The capabilities this page designs move from New to Planned, linking here.                                                                                        |

## Delivery plan

Each is one pull request, with its tests. The first four are platform packages any service can use as soon as they
land; the rest wait on [the event spine](events.md#delivery-plan) and objects and fields where they say so.

1. `docs(engineering): design time, place and money`: this page.
2. `feat(timex)`: instants, dates, local times, durations and ranges; the zone database pinned in the image, the
   check that no query converts zones, and the fingerprint of each zone's rules.
3. `feat(money)`: amounts, rates and quantities, the currency table, rounding and allocation, with property tests
   that every split and every document sums exactly.
4. `feat(recurrence)` and `feat(calendar)`: rules, overrides and splits, expansion; working calendars, layering,
   holiday sets as a dataset, business days.
5. `feat(tenants)`: the workspace's zone and base currency, and entities, a default made with each workspace. Before
   the first app with a money field.
6. `feat(places)`: the service, locations, calendars per place and their layering; then areas, membership and its
   preview, on PostGIS. Waits on the event spine, for the places projection.
7. `feat(geo)`: the provider contracts, Harbinger's own geocoder on open data, geocoding jobs, retention by license,
   suggestions while typing. Waits on objects and fields' address type.
8. `feat(money)`: exchange rates, the reference provider, a workspace's own rates; then the tax contract and the rate
   table provider, with Invoicing in wave 2.
9. `feat(places)`: disruptions and their proposals; place rules, their check, and registries as datasets. With field
   operations, in wave 3.

## Decided, and when to revisit

| Question                         | Decision                                                                                                                 | Revisit when                                                                                               |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- |
| How is a planned time kept?      | A local time and its IANA zone, the instant derived and recomputed when the zone's rules change.                         | Never cheaply: decide before the first booking is stored.                                                  |
| Which zone database?             | The Go toolchain's, pinned in the image; Postgres never converts zones.                                                  | A zone change people need before a toolchain release ships it: then a zone database of our own, versioned. |
| Clock changes?                   | RFC 5545's: a missing time moves forward, a repeated one is the first.                                                   | A business asking for another, which would be a policy on its object.                                      |
| Recurrence?                      | RFC 5545 rules, no second- or minute-level frequencies; overrides by original start; "this and after" splits the series. | A schedule people need that RRULE can't say.                                                               |
| Occurrences that are records?    | Made ahead over the object's horizon, keyed by series and original start.                                                | Horizons so long the made-ahead records crowd lists and reports.                                           |
| Where do working calendars live? | In `places`, the workspace's included, layered: workspace, location, area, resource.                                     | A layer the four can't express, such as one calendar shared by places that aren't related.                 |
| Public holidays?                 | An open dataset in this repository, curated like the jurisdiction rules.                                                 | A maintained public source we can import instead.                                                          |
| Are locations the core's?        | Yes: the business's own places, in `places`; any app's object can be a place too.                                        | The organization, in wave 5, making locations one of its units.                                            |
| Geocoding?                       | A provider contract; ours on open map data; every point with its source, precision and license.                          | Our own provider's accuracy measurably worse than a provider whose points we may keep.                     |
| PostGIS?                         | Yes, for areas and spatial queries.                                                                                      | The managed Postgres not offering it in an environment.                                                    |
| How is an amount written?        | An integer in minor units with its currency, on the wire and in Postgres; never a float or a decimal string.             | Never cheaply: decide before the first amount is stored.                                                   |
| Rates and unit prices?           | Exact decimal strings in minor units, with currency and unit.                                                            | A rate needing more than 12 decimal places.                                                                |
| Rounding?                        | Half to even, once, at named points; other rules as data per entity; splits by largest remainder.                        | A rule the named points can't express.                                                                     |
| Exchange rates?                  | A provider contract: reference rates for reporting, quotes with an expiry for transactions; a workspace's own rates win. | A business needing rates more often than daily for reporting.                                              |
| Tax inclusive or exclusive?      | Set on each price, fixed once used; one behavior per document.                                                           | A market that mixes them on one document.                                                                  |
| Which records carry an entity?   | Every object with a money field, set from its context, fixed on a finalized document.                                    | Never cheaply: decide before the first money record is stored.                                             |

## What we follow

From the playbook, read on 2026-12-10: instants in RFC 3339 and UTC, future wall-clock times as a local time and an
IANA zone, dates with no time, ISO 8601 durations, iCalendar for recurrence, business dates assigned once, and
deadlines stored with their inputs; addresses as lines and levels with the country first, geocodes with their
precision, a stored point only from a source licensed for storage, a person's pin over a vendor's, vendors behind an
interface and off the read path, the zone from the place; amounts as integers in minor units with an explicit
currency, exponents from a table, rounding once and half to even, splits that sum; both amounts and the rate on a
conversion, quotes that expire, reporting in a derived functional currency; a tax code per item, tax behavior per
price, tax a quote until finalization and a snapshot after, registrations dated and exemptions as documents.
