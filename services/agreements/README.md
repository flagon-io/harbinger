# agreements

The Agreements foundation app ([Core and apps](../../docs/product/core-and-apps.md#foundation-apps)): recurring
commitments to a customer at a place. Start with [`agreements.go`](agreements.go).

An agreement says what's provided (a service and how long a visit takes), how often (an RFC 5545 recurrence anchored
at a local time: every so many weeks or months, chosen weekdays, a season's months), at what price (per visit or per
period, in minor units), from when and until when, and optionally a first visit apart from the rest at its own price.

| What                                      | How                                                                                                                                                                                          |
| ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Visits made ahead, idempotently           | Each occurrence is a row keyed by the agreement and its original local time (`visits_occurrence_key`), out to the horizon                                                                    |
| Rolled forward every day                  | A periodic job per workspace (`agreements.roll`), scheduled when its first agreement is made                                                                                                 |
| Changing the recurrence, service or place | Visits nobody is assigned yet are taken back (tombstones) and made again as it now says                                                                                                      |
| Pause, resume, cancel                     | `POST /agreements/{id}/status-changes`, the reason kept in the agreement's events (`agreements.history`)                                                                                     |
| Assigning and ordering visits             | `PATCH /visits/{id}`: `technician_id`, `route_position`, `scheduled` (by hand; a route plan does it for a day)                                                                               |
| What's recorded in the field              | `POST /visits/{id}/events`, appended (a trigger refuses updates and deletes), the device's time and place kept                                                                               |
| Offline clients                           | Client-made IDs, `version` and If-Match, soft deletes, and `/agreements/changes` and `/visits/changes` ([offline-ready writes](../../docs/engineering/architecture.md#offline-ready-writes)) |
| Recurrence                                | [`internal/recurrence`](../../internal/recurrence/recurrence.go), the only code that expands a rule                                                                                          |

Times follow [Time, place and money](../../docs/engineering/time-place-money.md): a visit is planned as a local time and
its zone, with the instant derived in Go (never by Postgres); an amount is an integer in its currency's minor units.

## Its seams

- **Customers.** `customer.id` and `place_id` are Customers' records, by reference; the customer's name and the
  address are copied, as a document keeps them. Until Customers is installed, an agreement names its customer and
  place by name and address alone, and `customer.id` is null.
- **Catalog.** The service is named by `service.name`; `service_id` (stored, not yet in the API) takes Catalog's item
  when Catalog lands.
- **Field service.** Each visit becomes a job in Field service's pool (`job_id`) when it's installed, through its
  client; until then the visit is the work's record.
- **Routing.** [Routing](../routing/README.md) reads a day's scheduled visits and writes back each one's technician,
  place in the route and start, through this service's client (`client.Plannable` and `client.Assign`, over its
  internal endpoints `/planning-visits` and `/visit-assignments`). An assignment only moves a visit still scheduled.

Each is listed in [Open work](../../docs/engineering/open-work.md#agreements-seams).
