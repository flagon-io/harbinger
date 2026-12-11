# fieldservice

Field service: jobs (work orders) a business does for its customers at their places, priced from the catalog,
assigned to a technician and booked on their schedule, from new to done. An installable app, never on by default; it
needs Customers, the Catalog and Scheduling. Hosted by the API (`cmd/harbinger`).

| What                                    | Where                                                                          |
| --------------------------------------- | ------------------------------------------------------------------------------ |
| The service and the clients it calls    | [`fieldservice.go`](fieldservice.go)                                           |
| A job, as the API answers it            | [`job.go`](job.go)                                                             |
| Jobs                                    | [`jobs.go`](jobs.go)                                                           |
| Their lines                             | [`lines.go`](lines.go)                                                         |
| Their visits: booking one               | [`visits.go`](visits.go)                                                       |
| A day's visits, and changing one        | [`dayvisits.go`](dayvisits.go)                                                 |
| What's recorded at a visit              | [`visitevents.go`](visitevents.go)                                             |
| Occurrences' jobs, for Agreements       | [`occurrences.go`](occurrences.go), through [`client`](client/occurrences.go)  |
| Its events                              | [`events.go`](events.go), declared in [`client`](client/events.go)             |
| Their status                            | [`status.go`](status.go)                                                       |
| What route planning reads and books     | [`planning.go`](planning.go), [`planning_internal.go`](planning_internal.go)   |
| Calls from other services (Invoicing)   | [`internal.go`](internal.go), through [`client`](client/client.go)             |
| The demo's jobs                         | [`seed.go`](seed.go), from [`internal/seed`](../../internal/seed/demo_work.go) |
| Tables, under forced row-level security | [`migrations`](migrations)                                                     |

## The API

Under `/workspaces/{workspaceId}`, with `jobs:read` and `jobs:write`.

| Operation                                      | Does                                                                                        |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------- |
| `GET /jobs`, `POST /jobs`                      | Lists them, newest first (`status`, `customer_id`, `technician`, `id`, `q`); creates one.   |
| `GET`, `PATCH`, `DELETE /jobs/{jobId}`         | Reads one; changes it (its place, its planning fields); deletes it, cancelling its visit.   |
| `POST /jobs/{jobId}/lines`                     | Adds a catalog item, at its price now.                                                      |
| `PATCH`, `DELETE /jobs/{jobId}/lines/{lineId}` | Changes a line's quantity; removes it.                                                      |
| `PUT`, `DELETE /jobs/{jobId}/visit`            | Books or moves the visit with a technician; unschedules it.                                 |
| `POST /jobs/{jobId}/status-changes`            | Moves it along: in progress, done, cancelled, or new again.                                 |
| `GET /jobs/changes`                            | What changed since a cursor, tombstones included: for copies kept offline.                  |
| `GET /visits`                                  | A span's visits, each with its job (`from`, `until`, `technician`, `unassigned`, `status`). |
| `GET`, `PATCH /visits/{visitId}`               | Reads one; locks it or sets its place in the route (If-Match).                              |
| `POST`, `GET /visits/{visitId}/events`         | Records what happened there, the device's time and place kept; lists it.                    |
| `GET /visits/changes`                          | What changed since a cursor.                                                                |

## What it owns, and what it doesn't

It owns its jobs, their lines and their status history, nothing else. The customer and the place are the Customers
app's, read through its client when they're set; the items the Catalog's; the technician (a resource) and the visit
(a booking) Scheduling's. What a work order must keep as it was is copied onto it: the customer's name and the place's
address when they're set, and each line's name, price and tax when it's added, so a price changed in the catalog
later never changes a job.

A visit is booked through Scheduling's client with an ID the job keeps before the booking is made, so a retry after a
failure between the two books the same one, never a second. A booking cancelled in Scheduling is never made again
under its ID: the next visit gets a new one. Scheduling's exclusion constraint is what keeps a technician from being
booked twice; a job asks, and a 409 comes back.

## Status

A job is the work order: `new` (nobody booked), `scheduled` (a visit booked), `in_progress`, `done`, `cancelled`.
Booking a visit makes a new job scheduled and unscheduling it new again; the rest move by status changes or by its
visit's events: new or scheduled to in progress, in progress to done, anything open to cancelled (which cancels its
visit), and cancelled to new. Each change is kept, with when the server took it and, from `Harbinger-Recorded-At`,
when the technician's device says it happened.

## Visits

A visit is one trip to do a job, and a job may have several: a trip that ends with nothing done leaves the job open,
and the next booking makes another visit. Each visit has its window (local wall-clock times and their IANA zone), its
technician and booking, its place in the technician's route, whether it's locked, and its state:

`held`, `scheduled`, `dispatched`, `en_route`, `on_site`, then `completed`, `not_completed` or `cancelled`. Ending
`not_completed` or `cancelled` takes a reason from a fixed list (`no_access`, `not_home`, `customer_declined`,
`part_needed`, `weather`, `unsafe_condition`, `technician_unavailable`, `customer_asked`, and a few more); when it
arrived and when it was completed are kept in UTC. A technician's device records `en_route`, `arrived`,
`completed` (with a note, a signer and a signature), `not_completed` and notes as events, each with its own ID, so a
replay answers what was recorded.

Its events (`visit.assigned`, `visit.completed`, `visit.not_completed`, `visit.cancelled`) carry the job's agreement
and occurrence, when an occurrence made it: how Agreements hears how its occurrences went.

## Occurrences' jobs

Agreements makes a job for each of its occurrences through the client's `Occurrences`: a job with `source`
`occurrence`, its customer, place and service, one line at the occurrence's price, and a visit at its time and
window, nobody assigned. Each item names the job's ID, made by Agreements before the call, so a retry (or two at once)
makes one job; and what's wanted of it: `open`, `cancelled` (its agreement paused or cancelled), `withdrawn` (the
occurrence was taken back: deleted when nobody has touched it, kept otherwise) or `state` (only answer how it
stands). Each answer is the job's status and its latest visit.

## Route planning

A job carries what a route plan needs: its point (copied from the place), its arrival windows (local times in the
place's zone, up to four, all in one zone), the skills a technician needs for it, its priority (low, normal, high,
urgent), whether it's locked (its technician and time fixed), a technician it's pinned to, and its place in its
technician's day as a plan assigned it (`route_position`, cleared when the visit is moved by hand).

Routing reads and books them through the client, never the tables:

- `PlanningVisits(from, until)`: the open jobs booked in the span (from Scheduling's bookings of `fieldservice.job`)
  and those not booked with an arrival window in it, each with its visit under way (`visit_id`, nil for a job with
  none yet), its version, its route position, and `fixed` when a plan must leave it as it is: the job or its visit
  locked, or under way.
- `AssignVisits`: books each as planned, with its technician, start and place in the day, sending the version the
  plan read as If-Match, and the visit planned when it had one. A job changed since, locked or started meanwhile,
  done, cancelled or gone, a visit that's no longer the job's under way, or a technician booked then, is skipped with
  why, never overwritten; the same assignment again is done already.

## Invoicing

Invoicing isn't built. Its seam is the client's `Jobs`: a job's status, customer, place and lines, each with its
amount, in the price it was added at. An invoice made from a done job reads it there.
