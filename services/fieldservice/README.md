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
| Their visits                            | [`visits.go`](visits.go)                                                       |
| Their status                            | [`status.go`](status.go)                                                       |
| Calls from other services (Invoicing)   | [`internal.go`](internal.go), through [`client`](client/client.go)             |
| The demo's jobs                         | [`seed.go`](seed.go), from [`internal/seed`](../../internal/seed/demo_work.go) |
| Tables, under forced row-level security | [`migrations/00001_jobs.sql`](migrations/00001_jobs.sql)                       |

## The API

Under `/workspaces/{workspaceId}`, with `jobs:read` and `jobs:write`.

| Operation                                      | Does                                                                                      |
| ---------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `GET /jobs`, `POST /jobs`                      | Lists them, newest first (`status`, `customer_id`, `technician`, `id`, `q`); creates one. |
| `GET`, `PATCH`, `DELETE /jobs/{jobId}`         | Reads one; changes its summary, notes or place; deletes it, cancelling its visit.         |
| `POST /jobs/{jobId}/lines`                     | Adds a catalog item, at its price now.                                                    |
| `PATCH`, `DELETE /jobs/{jobId}/lines/{lineId}` | Changes a line's quantity; removes it.                                                    |
| `PUT`, `DELETE /jobs/{jobId}/visit`            | Books or moves the visit with a technician; unschedules it.                               |
| `POST /jobs/{jobId}/status-changes`            | Moves it along: in progress, done, cancelled, or new again.                               |
| `GET /jobs/changes`                            | What changed since a cursor, tombstones included: for copies kept offline.                |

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

`new` (no visit), `scheduled` (a visit booked), `in_progress`, `done`, `cancelled`. Booking a visit makes a new job
scheduled and unscheduling it new again; the rest move by status changes: new or scheduled to in progress, in
progress to done, anything open to cancelled (which cancels the visit), and cancelled to new. Each change is kept,
with when the server took it and, from `Harbinger-Recorded-At`, when the technician's device says it happened.

## Invoicing

Invoicing isn't built. Its seam is the client's `Jobs`: a job's status, customer, place and lines, each with its
amount, in the price it was added at. An invoice made from a done job reads it there.
