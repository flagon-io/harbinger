# scheduling

What a workspace books (its resources: a technician, a van, a room), when each is open, the time booked on each, and
the open slots left. A foundation app, always present: Field service books its jobs' visits through it, and later
appointments will. Hosted by the API (`cmd/harbinger`).

| What                                      | Where                                                              |
| ----------------------------------------- | ------------------------------------------------------------------ |
| The service                               | [`scheduling.go`](scheduling.go)                                   |
| Resources and their working calendars     | [`resources.go`](resources.go)                                     |
| Bookings                                  | [`bookings.go`](bookings.go)                                       |
| Open slots                                | [`slots.go`](slots.go)                                             |
| Calls from other services                 | [`internal.go`](internal.go), through [`client`](client/client.go) |
| Tables, under forced row-level security   | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql)   |
| A local time and its zone                 | [`internal/localtime`](../../internal/localtime/localtime.go)      |
| A working calendar and its open intervals | [`internal/calendar`](../../internal/calendar/calendar.go)         |

## The API

Under `/workspaces/{workspaceId}`, for every member. Resources need `resources:read` and `resources:write`; bookings
and open slots `bookings:read` and `bookings:write`.

| Operation                                         | Does                                                                        |
| ------------------------------------------------- | --------------------------------------------------------------------------- |
| `GET /resources`, `POST /resources`               | Lists them by name (`q`, `user_id`, `active`); adds one, with its calendar. |
| `GET`, `PATCH`, `DELETE /resources/{resourceId}`  | Reads one; changes it; deletes it, unless it has bookings to come (409).    |
| `GET /bookings`, `POST /bookings`                 | Lists them by start (`from`, `to`, `resource_id`, a subject); books time.   |
| `GET`, `PATCH`, `DELETE /bookings/{bookingId}`    | Reads one; moves it (a start alone keeps its length); cancels it.           |
| `GET /open-slots`                                 | The times resources could be booked for a duration, in their hours.         |
| `GET /resources/changes`, `GET /bookings/changes` | What changed since a cursor, tombstones included: for copies kept offline.  |

## Time

A booking is what the person meant: a local start and end and their IANA zone
([time, place and money](../../docs/engineering/time-place-money.md#time)), stored with the instants derived from them
in Go, against the zone database the binary carries; Postgres never converts zones. A local time that doesn't happen
(the spring gap) takes the offset before it, and one that happens twice the first. The range is half-open, so 9:00 to
10:00 and 10:00 to 11:00 don't overlap, and an exclusion constraint (`btree_gist`) refuses two live bookings of one
resource that do: no race double books anyone.

A resource's working calendar is weekly local hours in its zone, several a day, one may run past midnight, and
exceptions by date. Open slots are its open intervals between `from` and `to`, less its bookings, cut to the
duration on a step. Hours outside the calendar can still be booked by hand.

A resource also has skills (lowercase words, such as `ladder`), licenses (a skill with its number and the dates it's
valid from and until), and a home: where its day starts and ends on a route, or none for the planner's depot.

## Offline and retries

As every service's records: a create may carry the client's ID (the same create again is 200, another body 409),
every write takes an `Idempotency-Key`, every record has a `version` (its `ETag`) and writes take `If-Match` (412), a
delete leaves a tombstone, and each object has a changes feed ordered by the writing transaction.

## For other services

`client.Book` (with the caller's booking ID, so it's safe to repeat), `Move`, `Cancel`, `Bookings` and `Resources` by
ID; `SubjectBookings`, the live bookings for one object's records starting in a span; and `Roster`, a day for route
planning: each resource asked for (by ID, or by its member), its open intervals that day (none is a day off), its
skills that day (a license's only while it's valid), and its home. A booking names what it's for as a subject (`{"object": "fieldservice.job", "id": "job_…"}`): a reference, never a
foreign key.
