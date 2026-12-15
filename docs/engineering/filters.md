---
title: The filter language and views
description: >-
  One JSON grammar for every condition: its form, its operators by field type, how every list operation takes it with
  sorting and paging, saved views, and how a filter compiles to SQL safely under row-level security.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design, built as far as its [delivery plan](#delivery-plan) says: `internal/filter` parses, checks,
compiles to SQL and matches a filter, each type's operators are `internal/fields`', and a test proves the SQL and the
match agree for every operator; `filter.List` serves an object's list through its three doors, and the example
service's notes, the records service's custom objects, the customers service's customers and Field service's jobs list through it, reaching related records and paths through
references within the service and, through a client, in another; and `search` keeps saved views and runs each through
its object's list as the person opening it. It's the fourth of
[the foundation's designs](open-work.md#the-foundations-designs), and it follows
[one filter and expression language](../product/universal-capabilities.md#one-filter-and-expression-language), the
product's decision, with [saved views](../product/universal-capabilities.md#saved-views). Every rule in
[AGENTS.md](../../AGENTS.md) applies.

A condition is written in many places: a list's query, a view, a segment, a workflow's condition, a report, a share by
rule. If each invents its own grammar, the platform feels like five products, and none of them can be fixed once. So
there's one, `internal/filter`, and everything that selects records speaks it. It stands on
[objects and fields](objects-and-fields.md): the operators a field takes are its type's, from `internal/fields`'
catalog ([the field types](objects-and-fields.md#the-field-types)), never a list of the filter's own.

## The decisions

1. **JSON, a tree of groups and conditions**, the same on the wire, in a stored view and in a workflow's definition
   ([the form](#the-form)).
2. **A type's operators are its type's.** `internal/fields` declares, for each field type, the operators it takes and
   how each compiles; the filter package knows no type itself ([operators by field type](#operators-by-field-type)).
3. **Every object's list operation takes it**, by `QUERY` with a body, or `POST` with the method override where `QUERY`
   can't be sent, and simple conditions in the query string by `GET`: one query model, three doors. A house rule checks
   every object's list operation does ([lists](#lists-sorting-and-paging)).
4. **Checked, then compiled, never concatenated.** A filter is parsed, checked against the object's definition and the
   caller's access, and compiled to SQL with every value a parameter and every identifier from the definition
   ([compiling to SQL](#compiling-to-sql)).
5. **It only narrows.** A compiled filter is a `WHERE` clause inside the owner's `database.InTenant`, under the
   tenant's and the record level's policies: nothing it says can reach a row the caller couldn't list without it
   ([safely under row-level security](#safely-under-row-level-security)).
6. **One meaning in SQL and in memory.** The same checked filter compiles to SQL for a list, to the search projection's
   query, and to a Go predicate for a workflow's condition on an event's record, and a test proves all three agree.
7. **A saved view is configuration**: a filter, a sort, columns, grouping and a layout, personal or shared, versioned
   like every definition, and always run as the person looking at it ([saved views](#saved-views)).

## The form

A filter is a **node**: a group or a condition.

```json
{
  "and": [
    { "field": "stage", "op": "in", "value": ["qualified", "proposal"] },
    { "field": "owner", "op": "is_me" },
    {
      "or": [
        { "field": "amount", "op": "gte", "value": { "amount": "10000.00", "currency": "USD" } },
        { "field": "close_date", "op": "in_next", "value": { "count": 30, "unit": "day" } }
      ]
    },
    { "not": { "field": "tags", "op": "has_any", "value": ["on-hold"] } }
  ]
}
```

- **Groups** are `{"and": [...]}`, `{"or": [...]}` (one or more nodes each) and `{"not": node}`.
- **A condition** is `{"field", "op", "value"}`. `field` is a field's key on the object, or a path through one
  reference to the record it points at (`"customer.tier"`): one hop, no more. `op` is one of the field type's
  operators. `value` is what the operator takes, in the field's own JSON form (money as `{"amount", "currency"}`, a
  reference as a TypeID), validated and normalized by its type, as a write would be: a phone in E.164, an email
  lowercased.
- **Whoever's asking** is an operator, never a value: a member field's `is_me`, a team field's `is_mine` (the
  caller's teams and those below them, [as permissions reaches them](permissions.md#teams)). A shared view that says
  "my open deals" then means each viewer's.
- **Ranges**: `between` takes `[from, to]`, both included, `from` no greater than `to`.
- **Relative dates** are operators too: a date's or a date and time's `in_last` and `in_next` take a count and a unit
  (`day`, `week`, `month`, `quarter`, `year`), evaluated in a time zone (below), in whole days there: `in_last` from
  that many units before today through today, `in_next` from today through that many units after it. A comparison takes `{"today": n}`
  where a date would go, `n` days from today (`{"today": 0}` is today), so "overdue" is `lt` `{"today": 0}` and
  stays overdue tomorrow: a value form `internal/fields` resolves for `date` and `datetime`, in the context's time
  zone.
- **Related records**: `{"has": {"object": "billing.invoice", "via": "customer", "where": node}}` matches a record
  that at least one record of another object references through `via`, matching `where`: "has an unpaid invoice".
  `"count": {"gte": 3}` beside `where` asks for at least that many. It, too, reaches one hop.
- **Behavior**, once [tracked events](../product/universal-capabilities.md#tracked-events) arrive in wave 6, is a
  node of its own (`{"did": ...}`); the key is reserved now so nothing else takes it.

Alongside the node, a request or a view carries its **context**: `time_zone` (an IANA name; the member's own by default,
and the workspace's for a shared view or a workflow; a list takes UTC when a request names none, since a person's time
zone isn't in the request's context), and `as_of` (a date, for fields with
[effective dating](../product/universal-capabilities.md#effective-dating): a filter reads the values in effect then;
today by default).

**Limits**, each past which is 422: 50 conditions, nesting 5 deep, 500 values in a list, 1,000 characters in a text
value, 64 KB for the body, and at most 3 related-record or reference-path conditions in one filter.

An empty `{"and": []}` matches everything, and is how a view says "no filter".

## Operators by field type

Each field type declares its operators in `internal/fields`, with the value each takes and how it compiles: the
catalog is [objects and fields' table](objects-and-fields.md#the-field-types), served at `GET /field-types`, and this
page adds none of its own. In short:

| Types                                         | Operators                                                                                                                            |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `text`                                        | `eq` `neq` `in` `not_in` `contains` `starts_with`                                                                                    |
| `email`; `phone`; `url`                       | `eq` `neq` `in` `not_in` `contains` `ends_with` (a domain); `eq` `neq` `in` `not_in` `starts_with` (a country code); `eq` `contains` |
| `number`, `decimal`, `percentage`, `duration` | The comparisons: `eq` `neq` `in` `not_in` `lt` `lte` `gt` `gte` `between`                                                            |
| `date`, `datetime`                            | The comparisons, `in_last`, `in_next`                                                                                                |
| `money`, `quantity`, `rate`                   | The comparisons within one currency, one unit's dimension, or both; money adds `currency_in`                                         |
| `boolean`                                     | `eq`                                                                                                                                 |
| `select`; `status`                            | `eq` `neq` `in` `not_in`; status adds `category_in`                                                                                  |
| `multi_select`                                | `has_any` `has_all` `has_none`                                                                                                       |
| `reference`; `member`; `team`                 | `eq` `neq` `in` `not_in`, and related records' conditions; member adds `is_me`, team `is_mine`                                       |
| `address`                                     | `country_in`, `region_in`, `eq` on each part                                                                                         |
| `geo_point`; `area`                           | `within_distance`, `within_area`; `contains_point`, `intersects`                                                                     |
| `long_text`, `rich_text`                      | `contains`                                                                                                                           |
| `recurrence`; `file`                          | `occurs_between`; none                                                                                                               |
| `formula`, `rollup`                           | Their result type's                                                                                                                  |

Every type also takes `is_empty` and `is_not_empty`.

**Where each runs.** A list compiles a condition to its owner's tables: an app's typed columns, and, for a custom
field, the owner's typed index table, `field_values`
([filtering and sorting custom values](objects-and-fields.md#filtering-and-sorting-custom-values)). Only fields marked
`filterable` can be filtered or sorted there, and the types that table can't hold (`long_text`, `rich_text`,
`address`, `geo_point`, `area`, `recurrence` and `file`) can't be marked so. Their operators run where those values
are indexed, search's projection ([search](search.md#whats-indexed-and-from-what)), through the
same `Checked` filter; a list given one is 422, saying to search instead. An app's own built-in field of one of those types (a visit's location) may be filterable in
its list when the app declares the index that serves the operator, a GiST index for `within_distance`.

What's deliberately absent:

- **No regular expressions.** A pattern a person writes can take time exponential in its input; `contains` and its
  kin cover what lists need, escaped so `%` and `_` are literal.
- **No arithmetic or comparison between fields** (`amount > cost`). That's the expression language, the other half of
  the product's decision, designed with formulas: a `formula` field holds it, and the filter compares the formula.
- **No negated text matching** (`not_contains`): `{"not": ...}` around `contains` says it.
- **Text is compared as the field normalizes it**, in the workspace's collation: an email by its lowercased domain, a
  phone by its digits.

`neq` and `not_in` match an empty value too, as people mean them ("not Closed" includes "no stage yet"), and the
compiled SQL says so (`IS DISTINCT FROM`, or `NOT EXISTS` against the index table), rather than leaving three-valued
logic to surprise anyone. Through a reference the same holds: `customer.tier neq gold` matches a record with no
customer, or one it can't reach, since it's compiled as the negation of `customer.tier eq gold`.

## Lists, sorting and paging

Every object's list operation takes a filter, a sort and the API's paging ([lists](architecture.md#requests)): one
query model, three doors, as the playbook's HTTP `QUERY` sets out.

| Door                                        | When                                                      | Example                                                                    |
| ------------------------------------------- | --------------------------------------------------------- | -------------------------------------------------------------------------- |
| `GET` with a query string                   | Simple conditions: equality, a comma for "any of", ranges | `GET .../deals?stage=qualified,proposal&amount_gte=10000&sort=-close_date` |
| `QUERY` with a body                         | The filter language, for anything structured or long      | `QUERY .../deals` with `{"filter": {...}, "sort": "-close_date"}`          |
| `POST` with `X-HTTP-Method-Override: QUERY` | Where `QUERY` can't be sent                               | The same body; handled exactly as `QUERY`, with no side effects            |

The query string's form is a shorthand for the language, parsed into the same node: `field=a` is `eq`,
`field=a,b` is `in`, `field_gte` and `_lte` are `gte` and `lte`, and `_after` and `_before` are `gt` and `lt` on a date
or a time (`created_after` is `created_at`'s, as the playbook names a time's operators). A reference to one object's
records takes its record's ID alone (`customer=customer_01...`). Every door reaches one handler,
so they can't drift. A `QUERY` answers `Location` with its stored query's URL, the list's own `GET` with its ID
(`.../deals?query_id={queryId}`, from a hash of the normalized body, kept
24 hours from its last use), and `Link`'s next page points there, so paging is a plain `GET` and the filter never
lands in a URL or a log. It's a parameter of the list rather than a path under it, so it never collides with a
record's own paths (`.../deals/{dealId}/shares`). Responses to a `QUERY` or an override are `Cache-Control: private, no-store`. Each resource
says `Accept-Query: application/json`.

Huma knows only OpenAPI 3.1's methods and refuses to document another, so `httpapi.RegisterQuery` registers a `QUERY`
operation hidden, which routes `QUERY <path>` on the API's mux through every middleware and check an operation has (the
edge, its permission, Huma's validation), and documents it beside its path's other operations under the path item's
`x-query`, in the shape OpenAPI 3.2's `query` operation has. The server turns a `POST` with
`X-HTTP-Method-Override: QUERY` into the `QUERY` before routing it; any other override is 400. A stored query's ID is a
`query_` TypeID over a name-based UUID: the first 16 bytes of the SHA-256 of the list's operation and the normalized
body (its members ordered, its whitespace gone, its numbers as written, its defaults filled in), as version 8
([RFC 9562](https://www.rfc-editor.org/rfc/rfc9562.html)'s name-based form with SHA-256). Stored queries are a
platform component, `filter.Migrations`, in the owner's schema beside `internal/fields`' tables.

- **Sorting.** `sort` is a comma-separated list of field keys, `-` for descending, applied left to right; the ID is
  always the last tiebreak. Only fields their type sorts
  ([the field types](objects-and-fields.md#the-field-types): not `long_text`, `rich_text`, `multi_select`, `url`,
  `area` or `file`), that are filterable, and that the caller may read; a `geo_point` sorts by distance from a point
  the sort names (`location@51.5,-0.12`). The default is `-created_at`, unless the object declares another.
  Text sorts by the workspace's collation; empty values sort last either way, by sorting on `(value IS NULL, value)`.
  A select or a status sorts by its options' or stages' order; money and a rate by currency (and unit), then amount; a
  quantity by unit, then value; a custom text by the index table's first 200 characters, the ID breaking ties past
  them. Every record's `created_at` and `updated_at` are fields a list filters and sorts by wherever its table names
  their columns (`filter.System`). Sorting by distance isn't built: no list has a filterable point yet, and it arrives
  with the first app that declares one's GiST index. At most 5 fields.
- **Paging.** A cursor holds the last row's sort values and its ID, so each page is a keyset query; one used with
  another filter, sort, `as_of` or `time_zone` is 422, since they're part of the result set's identity. `limit` stays 25
  by default, 100 at most. No total count by default; `count=true` asks for one, in the `Total-Count` header, capped
  at 10,000 (`10000+` beyond).
- **Search is not a filter.** `q` is search, its own parameter, ranked and fuzzy ([search](search.md#a-query)); a filter is exact, a yes or no. A list given both asks
  search for the ranked IDs and filters them. Until search answers a list, a list may keep `q` as a parameter of its
  own (`Listing.Params`), documented by the list: the customers' finds names containing it, the jobs' words in a job's
  summary or its customer's name. A list's own parameters are for what the language can't say (the customers a
  contact holds or has a role on, since roles aren't an object; a job's technician, read from its visits), never a
  second way to say a condition. The owner compiles each to SQL, every value a parameter. Every door takes them in its
  query string, a `QUERY` beside its body too, and a stored query keeps them: they're part of the result set's
  identity, as the filter is, so a cursor is good only with them and a stored query's `GET` takes no other. A saved
  view doesn't hold them: they narrow whatever the list shows.
- **Errors.** A filter that can't run is 422, each problem keyed by its JSON Pointer in the body
  (`"filter/and/2/value": ["Use a currency the field allows."]`), in the one error shape.
- **The house rule.** The OpenAPI test already checks every list paginates; it also checks every object's list takes
  `QUERY` with the filter, and `sort`, as `internal/filter`'s handler gives them.

The handler is the platform's: `filter.List(object, query)` registers an object's list operation, its three doors, its
stored queries and its OpenAPI description, given the owner's base query. An owner writes the base query once; the
filter, sort and page are added to it. One list may serve many objects whose records share a table, each request
listing the one its path's `{objectId}` names: the records service's, at `.../objects/{objectId}/records`, for every
custom object. Its `Listing` names the objects it's the list of as a pattern (`custom.*`, in `x-object`, which the
house rule and `ListAs` read) and the column naming each record's object, and each request's base condition, index
rows and stored queries are its object's alone.

## Compiling to SQL

```go
package filter

// Parse reads a node's shape: groups, conditions, limits. Nothing about any object yet.
func Parse(raw jsontext.Value) (Node, error)

// Check binds a node to an object's definition and the caller's access: each field exists, is filterable, may be
// read by the caller; each operator is its type's; each value is valid, normalized by the type; is_me, is_mine and
// {"today": n} resolved for this caller. Every problem, not the first, keyed by its path.
func Check(n Node, def fields.Object, a access.Access, ctx Context) (Checked, error)

// SQL compiles a checked filter for the owner's table, its arguments numbered from next.
func (c Checked) SQL(t fields.Table, next int) (where string, args []any)

// Match evaluates a checked filter against a document, in memory: a record's stored values, by field key.
func (c Checked) Match(d Document) bool

// Resolve asks the owner of each other service's object the filter reaches, through its client and as the caller,
// for the IDs that answer its condition there, before SQL compiles it.
func (c Checked) Resolve(ctx context.Context) error
```

Each condition is its type's: `Field.Condition` in `internal/fields` reads the operator's value and compiles it, to a
built-in field's typed column (`fields.Table` names the owner's columns) or to the index table for a custom one, and
matches it in memory. The filter package joins them.

What makes it safe:

- **No text from a caller becomes SQL.** Values are parameters, always. Identifiers come from the definition, never the
  request: a built-in field's key is looked up, and its column comes from what the object registered, quoted as an
  identifier. A key the definition doesn't have never reaches the compiler.
- **Custom fields** compile to the index table, the object's and field's keys as parameters, served by its
  `(tenant_id, object, field, value, record_id)` indexes; a sort on one joins it and pages by `(value, record_id)`.
  Every value there went through the type's validation, in its typed column, so a comparison never meets a value of
  another type:

  ```sql
  EXISTS (SELECT 1 FROM <schema>.field_values v
          WHERE v.tenant_id = t.tenant_id AND v.object = $1 AND v.field = $2
            AND v.record_id = t.id AND v.number_value >= $3)
  ```

- **As of another day.** With `as_of` other than today, a dated field's condition reads its periods
  (`field_periods`, [effective dating](objects-and-fields.md#effective-dating)) at that day instead of the index
  table, which holds today's values.
- **Patterns are escaped**: `contains` is `ILIKE '%' || $n || '%'` with `\`, `%` and `_` escaped in the value. On a
  custom field, `contains`, `starts_with` and `ends_with` read the record's own stored value (`custom_fields ->> $n`,
  `fields.Table.Values`), not the index table, which keeps a text's first 200 characters: a pattern reaches the whole
  value. Every other operator reads the index table.
- **Related records** compile to `EXISTS (SELECT 1 FROM <related> r WHERE r.<via> = t.id AND <where>)` when the related
  object is the same service's (a count to `(SELECT count(*) ...) >= n`), the related table read under its own base
  condition in the list's own transaction, so its own policies apply to it too: "has an unpaid invoice" counts only
  invoices the caller may see. A reference path within the service (`parent.code`) is the same `EXISTS`, the other
  way round. A `via` or a path's reference that's a custom field is matched through the index table, whose
  `text_value` holds `<object>/<id>`. A list says where each object is through its `Listing`'s `Related`: its table
  when it's the service's own, or its owner's client when it's another's.
- **Through a client.** When the related object is another service's, the owner can't read its tables: before
  compiling, `Resolve` asks that service, through its client, for the IDs its records reference through `via`,
  matching `where` (or, for a path such as `customer.tier`, the IDs of its records matching the condition), and the
  list filters by them. The call carries the caller: its service token asserts their principal and membership, and
  the owner's `Listing.Answer` compiles their access from it as the edge does, refuses them without the object's
  read permission, checks the condition against its own definition and their access (a restricted field they can't
  read is refused there too), and runs the query in its own `database.InTenant` with their reach, so the tenant's
  and the record level's policies decide which related records count, exactly as on the owner's own list. Every
  service with a list serves its objects' answers at `filter.IDsPath` on its internal handler (`filter.ServeIDs`),
  and its client package hands lists `filter.RemoteIDs` over it. At most 10,000 IDs; beyond that, 422 at the
  condition, asking for a narrower condition or a segment; a condition the owner refuses is 422 where it is.
- **Every filterable field is indexed.** An app's typed column is marked filterable only with an index that serves its
  operators (the registry checks one exists); a custom field, by the index table's.
- **A list has a budget.** Its query runs with `SET LOCAL statement_timeout = '3s'`, inside the app role's 5 seconds;
  past it, 422 saying the filter is too broad, with the condition most likely at fault named, never a 500.

## Safely under row-level security

The compiled filter is a `WHERE` clause on a query that runs in the owner's `database.InTenant`, with the caller's
access set ([the record level](permissions.md#the-record-level)). So:

- **It can't widen anything.** The tenant's policy and the record level's restrictive policies apply to the table and
  to every related table a `has` or a path reads, in the same transaction; in another service, to its table, read as
  the caller in its own transaction. A filter is ANDed under them, whatever it says. Reaching another object's
  records at all takes its read permission, and its restricted fields their own.
- **It can't learn what it can't see.** Postgres evaluates a table's policies before any operator that isn't marked
  leakproof, so a condition can't raise an error, or take a different time, on a row outside reach. And a restricted
  field the caller can't read can't be filtered or sorted on at all (422, as if it weren't filterable), so its value
  can't be guessed one condition at a time.
- **Counts and groups follow it.** A count, a board's column totals, or a group's size is over what the caller can
  see, since it's computed by the same query.
- **Search uses the same check.** `Checked` compiles to search's projection too, where the same access is applied as
  a condition on the projection's own columns ([permissions in search](search.md#filtered-by-permission)).

## Saved views

A view is how a person comes back to a list: its filter, its sort, its columns, its grouping and its layout.

| Part     | What                                                                                                                                                  |
| -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Object   | One object's key: a view lists one object's records.                                                                                                  |
| Filter   | A node, with its context's `time_zone` when it isn't the viewer's.                                                                                    |
| Sort     | As the list takes it.                                                                                                                                 |
| Columns  | Field keys in order, with widths; a reference's field by path.                                                                                        |
| Grouping | A select, status, member, team or reference field, or a date by day, week or month; with a group's collapsed state per person.                        |
| Layout   | `list`, `board` (by a status or select field), `calendar` (by a date or a range), `map` (by an address or a point), `timeline` (by a range of dates). |

- **Personal or shared.** A personal view is its maker's alone. A shared view is the workspace's, or a team's: making
  one needs `views:share`, and changing one needs it too, or being its maker. Any member may copy a shared view into a
  personal one.
- **Run as the viewer.** A shared view stores its filter, never its results, and runs it through the object's list
  operation as whoever opens it: what they see is exactly what they may, `is_me` is them, and a column of a
  restricted field they can't read isn't shown.
- **Fresh.** It lists through the owner's operation, never a copy, so a record changed a moment ago shows as it is.
- **Configuration.** Views are definitions, versioned and exported with a workspace's other configuration
  ([configuration is versioned data](../product/universal-capabilities.md#configuration-is-versioned-data)); a
  bundle can bring its views. A shared view's change is a new version; its history says who changed it.
- **A field goes away.** An archived field stays in a view's definition and is shown as missing, so restoring the
  field restores the view; the filter's condition on it is skipped with a notice rather than failing the list.
- **Defaults.** An object declares its default view, and a workspace may choose another; a person may pin their own.

Views live in `search`, [as decided](../product/universal-capabilities.md#saved-views):
`search.views (tenant_id, id, object, owner_kind, owner_id, name, definition jsonb, created_by, version, ...)`,
tenant-owned. Who sees one is Postgres's to say, not the code's: beside the tenant's policy, a restrictive one shows
the workspace's views to everyone, a member's own to them alone, and a team's to its members (and those of the teams
above it), read through the record level's functions (`internal/recordaccess`), so a transaction without the
request's access is refused. It isn't the record level itself (`access.ProtectRecords`): a view isn't an object's
record, and the record level's reach of all would let an owner or admin into another member's personal views, which
are their maker's alone whatever anyone's role.

Their API is `/workspaces/{workspaceId}/views`, filtered by `object`, offline-ready (a client-made `view_` ID,
`Idempotency-Key`, `version` as the `ETag` with `If-Match`, soft deletes, `.../views/changes`), with
`POST .../views/{viewId}/copies` making a member's own copy of one they see. Saving checks the definition against
the object's, through the objects service's client: the filter, its `time_zone` and the sort as the list would
(`filter.CheckQuery`), and each column, the grouping and the layout naming a field that fits, so a view that can't
run is 422 then. `GET .../views/{viewId}/records` runs one: the object's list by `QUERY` with the view's filter, sort
and time zone, through the API's own router as the person opening it (`server.Handler.ListAs`, which the edge takes
for an object's list alone, checked as any request of theirs), its page's cursor carried into the view's own `Link`.
A list they may not read is its refusal, and an object with no list yet is 409.

## Where else it's spoken

The same `Checked` filter, compiled or matched, in each place that selects records:

| Where                 | How                                                                                                                                                                                                                                                                                                                                                                                                           |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Lists and views       | Compiled to SQL in the owner, as above.                                                                                                                                                                                                                                                                                                                                                                       |
| Search                | Compiled to the projection's query, beside the words and meaning ([search](search.md#a-query)).                                                                                                                                                                                                                                                                                                               |
| Workflows' conditions | `Match` against the run's document ([conditions and values](workflows.md#conditions-and-values)): fields by path (`trigger.record.stage`, `steps.<key>.output`), plus `changed`, `changed_to` and `changed_from`, which read a change's before and after and exist only where there is one. A list refuses them, and `Match` refuses `has` and paths through references, which need a read: a step does that. |
| Segments              | A stored filter over contacts, run as a list; membership kept by a job when a segment must be counted over time.                                                                                                                                                                                                                                                                                              |
| Reports               | First, an object's list operation answering aggregates over the filter; later, the reporting store's query.                                                                                                                                                                                                                                                                                                   |
| Shares by rule        | Later: "share every deal over 100,000 with Finance", a filter a job applies to shares as records change, since a policy can't run a stored filter cheaply.                                                                                                                                                                                                                                                    |

A stored filter (in a view, a segment, a workflow) is checked again against the current definition each time it
runs, so a field changed since it was saved is caught then, not trusted.

## Proof

Every test against real Postgres through the pooler, with two workspaces.

| Test                   | Shows                                                                                                                                                                                   |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Every operator         | For each type and operator, against values chosen to sit on every boundary (empty, equal, either side, other currencies and units): SQL, the projection and `Match` give the same rows. |
| Injection              | Field keys, values and patterns carrying quotes, `%`, `_`, backslashes and SQL: each is a parameter or refused, never part of the statement.                                            |
| Under the record level | A filter, a `has` and a reference path can't return, count or group a record out of reach; a restricted field can't be filtered or sorted on.                                           |
| Two workspaces         | A filter naming another workspace's IDs matches nothing; a stored query from one isn't another's.                                                                                       |
| Paging                 | Every sort, with empty values, walked to the end with records added and removed between pages: nothing missed, nothing twice; a cursor with another filter is 422.                      |
| Doors agree            | `GET` with the shorthand, `QUERY` and the override return the same pages.                                                                                                               |
| Limits and budget      | Each limit is 422 just past it; a filter past its time is 422, never a 500.                                                                                                             |
| The house rule         | An object's list operation without the filter fails the OpenAPI test.                                                                                                                   |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design the filter language and views`: this page.
2. `feat(filter)`: `internal/filter`: `Parse`, `Check`, `SQL` and `Match`, with each field type's operators declared
   in `internal/fields`; the agreement test over every operator. With objects and fields' types. Done.
3. `feat(filter)`: `filter.List`: the three doors, stored queries, sorting, keyset paging, `count`, the budget, and the
   house rule; the example service's notes listing through it as the reference. Done: the notes list through it,
   with stored queries, any sort of filterable fields with empty values last, keyset cursors bound to the query,
   `Total-Count`, the 3-second budget, and a custom text's patterns reading its whole value. The records service's
   custom objects list through it too, one list of many objects, each request's object named in its path. So do the
   customers: their built-in fields (name, kind, currency, owner) each filterable and indexed, by name unless a sort
   says, a name in the Unicode collation's order, beside the list's own `q`, `contact_id` and `id`. So do Field
   service's jobs: a job's summary, status, customer, priority and times are filterable built-in fields, beside the
   workspace's own fields on jobs, and its technician, agreement, IDs and words are the list's own parameters. Sorting
   by distance comes onto it with the objects that need it.
4. `feat(filter)`: related records and reference paths, within a service and through a client. Done: `has` (with
   `count`) and one-hop paths, at most 3 a filter, compile to an `EXISTS` within a service and, through a client, to
   the IDs the owner answers as the caller, at most 10,000; `Match` refuses both. The example service's notes reach
   other notes through a reference, and another service's object through its client, proved against a protected
   table. The records service serves `filter.ServeIDs` for every custom object, and its client's `IDs` is what a list
   in another service reaching them is given; within it, a custom object's filter reaches another's records through
   a reference in the same table, read under `records.record:read`, the permission custom objects' records share
   (`Related`'s `Permission`). The customers service serves it for customers and Field service for jobs, and each
   one's client's `IDs` is what a list reaching them from another service is given: a job's filter reaches its
   customer's fields (`customer.kind`) through the customers' client, and other jobs through a reference in its own
   table. What's left: each list reaching customers or jobs is handed its owner's client's `IDs` as it needs them.
5. `feat(search)`: saved views: the table, the API, running a view as its viewer. Done: `search.views` under the
   tenant's and an owner policy, the API with copies and the changes feed, `views:share`, definitions checked when
   saved, and `.../records` through the object's list as the viewer. Still to come: a shared view's history of
   versions and its export in a workspace's configuration and bundles; an archived field's condition skipped with a
   notice when a view runs (it's 422 today, from the list); defaults (an object's, a workspace's choice, a person's
   pin); a group's collapsed state per person; a shared view's time zone defaulting to the workspace's; and running a
   view where the API isn't in the process (`search` in a process of its own answers 503).
6. `feat(app)`: the list's filter builder and the views bar, laid out as list and board first; calendar, map and
   timeline as the objects that need them arrive. Done: a custom object's list draws its controls when the list
   answers its `QUERY` (the `POST` override), and is drawn unfiltered as before when it refuses one (405): a builder of
   conditions by field, the type's operators from `/field-types` and a value input by type (relative dates, `is_me`,
   references), and/or groups one level deep, shown as chips; sort and columns pickers; list and board (by a status
   or select field) layouts; a views bar with yours, your teams' and the workspace's views, save as new, save with
   `If-Match` (a 412 says it changed elsewhere), copy, rename and delete, sharing offered to owners and admins; the
   open view in the address as `?view=`, the filter itself never; and pages by `Link`, with a "Load more". Custom objects' lists answer it (the records service's list is on `filter.List`), so their controls are on, and so
   do the customers' and jobs', whose pages draw them too, each record's name linking to its page, the jobs' page
   with the list's own technician and words in a form beside them, in the address, narrowing whatever it shows, an
   open view too: an app's list joins by its object's key and resource (`APP_LISTS`). What's left: `views:share` from the caller's own permissions rather than their role; `has` and reference
   paths in the builder (a view holding one shows its filter locked); inputs for addresses, places, areas,
   recurrences, quantities and rates; a board's counts beyond the loaded pages, and moving a card between columns;
   and calendar, map and timeline.

## Decided, and when to revisit

| Question                         | Decision                                                                           | Revisit when                                                                                    |
| -------------------------------- | ---------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| The form?                        | JSON groups and conditions, a type's operators from `internal/fields`.             | A condition people need can't be said in it.                                                    |
| How a list takes it?             | `QUERY` with a body, the `POST` override, and a query-string shorthand: one model. | Never cheaply once clients depend on it.                                                        |
| Comparing two fields?            | Not in the filter: a computed field, from the expression language.                 | The expression language's design finds it belongs in both.                                      |
| Related records across services? | Through the related owner's client, as the caller, at most 10,000 IDs.             | A common condition passes the cap: then a projection of the relation in the owner, from events. |
| Filters on custom fields?        | The owner's typed index table, as objects and fields decided.                      | Lists hit the budget on it: then objects and fields' own revisit.                               |
| Totals?                          | Only when asked, capped at 10,000.                                                 | People need exact large counts on lists: then from the reporting store.                         |
| Where views live?                | In `search`, run through the owner's list as the viewer.                           | Views need state of their own that isn't a definition (a board's manual order).                 |

## What we follow

From the playbook, read on 2026-12-10: filters and sort as part of a result set's identity, carried by the cursor;
sortable and filterable fields allowlisted and indexed, a filter on a hidden field refused since it leaks its value;
`id` as the last tiebreak; free text in `q`, apart from exact filters; and a structured query in the body by HTTP
`QUERY`, with the `POST` override and stored queries, rather than a filter language in the URL. From relationships and
expansion, read on 2026-12-15: a related record is authorized as a request for it would be, never revealed through
another's, and how far a request reaches into related records is limited (a related condition reaches one hop).
