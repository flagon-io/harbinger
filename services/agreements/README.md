# agreements

The Agreements foundation app ([Core and apps](../../docs/product/core-and-apps.md#foundation-apps)): recurring
commitments to a customer at a place, and the occurrences they promise. Start with [`agreements.go`](agreements.go).

An agreement names one of Customers' customers and one of its places, and one of the catalog's services (how long a
visit takes defaults to the service's). It says how often (an RFC 5545 recurrence anchored at a local time: every so
many weeks or months, chosen weekdays, a season's months), at what price (per visit or per period, in minor units),
from when and until when, optionally a first visit apart from the rest at its own price, and an arrival window
(`arrival_window_seconds`) each visit is promised within.

## Occurrences, jobs and visits

An **occurrence** is the promise: one date the agreement owes a visit. Agreements owns it and its status:

| Status      | Means                                                                                                    |
| ----------- | -------------------------------------------------------------------------------------------------------- |
| `upcoming`  | Made ahead, beyond the job horizon: no job yet                                                           |
| `open`      | Its job is in Field service, nobody booked; or a trip failed (not home, no access) and a make-up is owed |
| `booked`    | Its job's visit has a technician                                                                         |
| `completed` | The visit was completed                                                                                  |
| `skipped`   | The customer called it off (`customer_declined`, `customer_asked`)                                       |
| `missed`    | Still owed when the next occurrence came: the make-up window closed                                      |
| `cancelled` | The agreement was paused or cancelled before it came                                                     |

The work is Field service's: an occurrence inside the agreement's job horizon (`job_horizon_days`, 7 to 60, 28 by
default) becomes a **job** there with `source` `occurrence`, and the job has one or more **visits** (trips), each with
its window, its state from held to completed, and its reason when it ends with nothing done. Agreements never reads
Field service's tables; Field service never reads Agreements'.

| What                                      | How                                                                                                                                                                                               |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Occurrences made ahead, idempotently      | A row each, keyed by the agreement and its original local time (`visits_occurrence_key`), out to `horizon_days` (365 by default)                                                                  |
| Jobs made inside the job horizon          | The occurrence reserves its job's ID once (`job_id`), then sends it through Field service's client, `Occurrences`: sending again never makes a second                                             |
| Rolled forward every day                  | A periodic job per workspace (`agreements.roll`): restores, marks missed, makes occurrences, asks how past-due ones went, sends what changed                                                      |
| Sent after every write                    | A sync (`agreements.sync`) queued in the write's transaction, and tried at once after it commits                                                                                                  |
| How a visit went                          | Field service's events (`fieldservice.visit.*`), heard by a follower (`agreements.visits`); the roll asks the client too, so a missed event is caught up                                          |
| Changing the recurrence, service or place | Occurrences still to come are taken back (tombstones) and made again as it now says; their untouched jobs are withdrawn                                                                           |
| Pause, resume, cancel                     | `POST /agreements/{id}/status-changes`, the reason kept in the agreement's events (`agreements.history`); the occurrences to come are cancelled with their jobs, or reopened                      |
| Offline clients                           | Client-made IDs, `version` and If-Match, soft deletes, and `/agreements/changes` and `/occurrences/changes` ([offline-ready writes](../../docs/engineering/architecture.md#offline-ready-writes)) |
| Recurrence                                | [`internal/recurrence`](../../internal/recurrence/recurrence.go), the only code that expands a rule                                                                                               |

Times follow [Time, place and money](../../docs/engineering/time-place-money.md): an occurrence is due at a local time
and its zone, with the instant derived in Go (never by Postgres); an amount is an integer in its currency's minor
units.

## The API

Under `/workspaces/{workspaceId}`, with `agreements:read` and `agreements:write`.

| Operation                                         | Does                                                                                                   |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| `GET /agreements`, `POST /agreements`             | Lists them; makes one, for a customer's place and a service (`customer.id`, `place_id`, `service.id`). |
| `GET`, `PATCH`, `DELETE /agreements/{id}`         | Reads one; changes it (merge patch, If-Match); deletes it, taking back its occurrences.                |
| `POST /agreements/{id}/status-changes`            | Pauses, resumes or cancels it, with a reason.                                                          |
| `GET /agreements/{id}/occurrences`                | Its occurrences, by due time.                                                                          |
| `GET /occurrences`, `/occurrences/{id}`           | A span's occurrences, every agreement's (`from`, `until`, `status`); one.                              |
| `GET /agreements/changes`, `/occurrences/changes` | What changed since a cursor, tombstones included.                                                      |

A customer, place or service that isn't the workspace's is 404, as another workspace's would be; an ID of another
type is 422.

## Its seams

- **Customers** and **Catalog**, through their clients: the customer's name, the place's address and point, and the
  service's name and duration are copied onto the agreement as it's written, as a document keeps them.
- **Field service**, through its client's `Occurrences` (make, cancel, withdraw a job, or ask how it stands) and its
  events. A job is made for an occurrence whether or not the workspace has Field service installed.

What's still to come is in [Open work](../../docs/engineering/open-work.md#agreements-seams).
