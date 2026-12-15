# routing

The Routes app's service: territories, and each day's route plan. It orders a day's Field service visits into the
routes of the resources Scheduling has on the road, on the routing engine
([`internal/routing`](../../internal/routing/routing.go)), and books them in [Field service](../fieldservice/README.md).
Start with [`routing.go`](routing.go), then [`draft.go`](draft.go).

| What                      | How                                                                                                                                                                                                               |
| ------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Territories               | `/territories`: a name and color, postal codes or a drawn area (a GeoJSON polygon), its route days (ISO weekdays), technicians and depot                                                                          |
| Planning a day            | `POST /route-plans`: a day (in the depot's zone, worked out from its point), a territory or the members (`technician_ids`) and resources (`resource_ids`), and a depot; kept, and applied unless `apply` is false |
| Who's on the road         | Scheduling's roster: each resource's open hours that day (within `shift_start` and `shift_end`), the gaps in them its breaks, its skills, and its home                                                            |
| Who's off                 | A member with no active resource, or a calendar with no hours that day (a closed date): listed in the plan's `off`, with why                                                                                      |
| Which visits a plan takes | Field service's: the jobs booked that day and those unbooked with an arrival window that day, in the territory (postal code, or a point inside the area)                                                          |
| What a visit asks         | Its arrival windows (local, converted to instants here), its required skills, its pinned technician, and its priority (low 0, normal 25, high 60, urgent 100)                                                     |
| Work kept where it is     | A locked job or one under way keeps its technician and start; the plan works around it and never moves it. One booked with someone outside the plan is left                                                       |
| Applying a plan           | Each visit's technician, place in the route and start, with the job's version as read: a job changed since, locked or started, or gone is skipped, with why                                                       |
| Applying later            | `PUT /route-plans/{id}/application`, once, for the day's newest plan only (an older one is 409); the skipped are kept on the plan                                                                                 |
| The engine                | Roads when `ROUTING_TRAVEL_URL` names one, straight lines when it's `none`; a configured engine that doesn't answer is 503, never lines                                                                           |
| Plans are a record        | Append-only (a trigger refuses every update and delete but the one application): planning again makes another plan                                                                                                |
| Offline clients           | Client-made IDs, `version` and If-Match on territories, soft deletes, and `/territories/changes` and `/route-plans/changes`                                                                                       |

Shift bounds are minutes after midnight in the plan's zone, so a day that changes clocks still starts at 08:00.

## Its seams

- **Field service.** Routing reads a day through `client.PlanningVisits` and books it through `client.AssignVisits`,
  never Field service's tables. A stop names its job (Field service's planning visits carry the visit too, which
  routing doesn't send back yet); it carries the job's version,
  which the assignment sends back so a job changed since is never overwritten. With `FIELDSERVICE_URL` set it calls
  Field service's process.
- **Scheduling.** Who's on the road, their hours, skills (a license's only while it's valid) and home come from
  `client.Roster`. With `SCHEDULING_URL` set it calls Scheduling's process.

What's still to come is in [Open work](../../docs/engineering/open-work.md#routes-the-rest).
