# routing

The Routes app's service: territories, and each day's route plan. It orders a day's recurring visits into each
technician's route on the routing engine ([`internal/routing`](../../internal/routing/routing.go)) and assigns them in
[Agreements](../agreements/README.md). Start with [`routing.go`](routing.go).

| What                      | How                                                                                                                                      |
| ------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| Territories               | `/territories`: a name and color, postal codes or a drawn area (a GeoJSON polygon), its route days (ISO weekdays), technicians and depot |
| Planning a day            | `POST /route-plans`: a day and zone, a territory or the technicians and depot; the plan is kept, and applied unless `apply` is false     |
| Which visits a plan takes | The day's scheduled visits in the territory (postal code, or a point inside the area), less those already given to someone else          |
| Applying a plan           | Each visit's technician, place in the route and start, through Agreements' client; a visit no longer scheduled is skipped, and listed    |
| The engine                | Roads when `ROUTING_TRAVEL_URL` names one, straight lines when it's `none`; a configured engine that doesn't answer is 503, never lines  |
| Plans are a record        | Append-only (a trigger refuses updates and deletes): planning again makes another plan, and the newest of a day is the one in force      |
| Offline clients           | Client-made IDs, `version` and If-Match on territories, soft deletes, and `/territories/changes` and `/route-plans/changes`              |

Shift times are minutes after midnight in the plan's zone, so a day that changes clocks still starts at 08:00.

## Its seams

- **Agreements.** Routing reads a day through `client.Plannable` and writes through `client.Assign`, never
  Agreements' tables. With `AGREEMENTS_URL` set it calls Agreements' process.
- **Customers and Field service.** The address and point a stop shows are the visit's copies; when visits become Field
  service's jobs, a plan assigns the jobs instead.

What's still to come is in [Open work](../../docs/engineering/open-work.md#routes-the-rest).
