# reporting

The core's Reports and Dashboards: the numbers a business runs on, counted from the events the apps publish. It never
reads another service's tables. It follows their logs into read models of its own, in its own schema, and answers
reports from those. Start with [`reporting.go`](reporting.go). The design it's the first step of is
[Reporting](../../docs/engineering/reporting.md).

| What                | How                                                                                                                                                                                                    |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Its read models     | `visits`, `agreements` and `agreement_statuses`, `route_plans` and `route_plan_routes`, and `applications`. Each is filled by a follower ([`follow.go`](follow.go))                                    |
| Following           | One subscription per producer's log, named for the log (`reporting.fieldservice`). Each starts at the log's horizon (`events.FromStart`), so it counts what the log still holds                        |
| Idempotent          | A snapshot is kept only when its `subject_version` is newer than the one already kept. An append-only fact is kept once, by its ID. Replaying a log changes nothing                                    |
| Reports             | `GET /reports` lists the definitions. `GET /reports/{reportId}` answers one over `from` to `to`, by `group_by`, with the filters it allows. `.../report.csv` gives it as CSV                           |
| Definitions         | Each report is a versioned definition ([`definitions.go`](definitions.go)): every measure says what it counts, from what, and on which clock. The version is stamped on every answer and every CSV row |
| Dashboards          | `/dashboards`: every workspace has a default (`Overview`), which every member sees and its owners and admins change. A member's own dashboards are theirs alone                                        |
| A dashboard's cards | Each card is a report's measure over a range (`today` to `this_year`), with an optional breakdown. `GET /dashboards/{dashboardId}/card-values` answers all of a dashboard's cards at once              |
| Offline clients     | Dashboards take client-made IDs, `Idempotency-Key`, `version` and `If-Match`, and soft deletes, with `/dashboards/changes` as their feed                                                               |
| Scopes              | `reports:read` covers reports and reading dashboards. `dashboards:write` covers making, changing and deleting dashboards                                                                               |

## The reports

| Report             | Counts                                                                                                         | From                                                                                                                |
| ------------------ | -------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| `production`       | Completed visits, revenue and average ticket, by day, week, month, technician or service                       | Agreements' `agreement.occurrence.changed`, Field service's `job.changed` (an occurrence's job is its occurrence's) |
| `completion`       | Completed against not completed (missed, skipped, left open past their day), with reasons; cancellations apart | The same                                                                                                            |
| `route-efficiency` | Planned stops against completed ones, with planned driving and time at stops                                   | Routing's `route.plan.made`, beside the jobs done                                                                   |
| `agreements`       | Active, new, cancelled and renewals due, and monthly recurring revenue, as each period's book stood            | Agreements' `agreement.changed`                                                                                     |
| `customers`        | Customers with an active agreement, new ones, churned ones, and the churn rate                                 | The same                                                                                                            |
| `products-applied` | Applications and the amount applied, by product and unit; a correction replaces what it corrects               | Application records' `application_record.recorded`                                                                  |
| `receivables`      | Defined, not available: invoicing isn't built                                                                  |                                                                                                                     |
| `payments`         | Defined, not available: payments aren't built                                                                  |                                                                                                                     |

A job made from an agreement's visit is that visit, counted once. A series by day, week or month has every one of
the window's, an empty one with zeros.

## Its seams

- **The producers.** Agreements, Field service, Routing and Application records each record their events in the
  transaction that writes. Agreements and Field service record from one place, `inWorkspace`: every write in a
  workspace runs through it, and it records a snapshot of every row the transaction wrote (`change_xid`). Reporting
  reads each log through the producer's client, `Events()`, which works in process or over `<NAME>_URL`.
- **Names.** A technician's name comes from Identity (members) or Scheduling (resources), through their clients, when
  a report is answered. It is never copied into a read model.
- **The seed.** `harbinger seed` relays the producers' logs and catches reporting up (`Follower.CatchUp`) before it
  finishes, so the Demo workspace's dashboards have numbers as soon as it's seeded. Field service's seed also tells
  of jobs written before it had events, once each.

## What we follow

From the playbook, read on 2026-12-10:

- [Data pipelines](https://www.syntaqx.com/docs/data/data-pipelines): one definition per metric, versioned and
  stamped on its outputs; the business date assigned once, in local time; pipelines that are replayable and
  idempotent.
- [Separating production from analytics](https://www.syntaqx.com/docs/data/separating-production-and-analytics):
  across a service boundary, data travels by published events, never by reading the owner's tables.
- [Service boundaries](https://www.syntaqx.com/docs/architecture/service-boundaries): every piece of data has one owner.
- The field operations reference book's
  [operating metrics](https://www.syntaqx.com/books/field-operations/operating-metrics): completion counts missed and
  no-show visits against the scheduled and leaves cancellations out; logo churn is kept apart from agreement churn;
  aging is counted from the ledger.

Where this differs from the playbook: the read models live in the production Postgres, and reports are answered as
they're asked. The playbook keeps analytics off the production primary. The design decides on Postgres first, with an
analytics store when measured triggers are met
([when an analytics store earns its place](../../docs/engineering/reporting.md#when-an-analytics-store-earns-its-place)).
Reports run on the primary while there's one database: each reads only reporting's own read models, in one workspace,
inside the 5-second statement timeout every query has. When they show in the primary's load, they move to a replica kept
for reporting alone, never the one the application reads, with a date to replace it with the analytics store, as the
playbook accepts.

What's still to come is in [Open work](../../docs/engineering/open-work.md#reporting-the-rest).
