# applicationrecords

Application records: that a regulated product was applied at a place, kept as regulators require. Start with
[`applicationrecords.go`](applicationrecords.go).

A record is a snapshot of everything as it was when the application was done, copied in and never looked up again:
the product (its catalog item, name, registration number and active ingredients), the amount, rate and area (decimals
as written, with their units), the target and method, the weather, when it was applied and in what zone, the
applicator and their license, the customer, the place (its address in its country's shape, and its point), where at
the place (`location`, precisely enough to return to the spot) and the visit or job it was applied at. Beside it are
the device's own time and place, and when the server received it.

| What                     | How                                                                                                                                                                       |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Append-only              | No `PATCH`, `PUT` or `DELETE`; a trigger refuses `UPDATE`, `DELETE` and `TRUNCATE` on `applicationrecords.records`, whoever asks                                          |
| Corrections              | A new record with `corrects_id`; lists and the report show the latest of each chain, and a corrected record names its newest correction (`corrected_by_id`)               |
| The list                 | Newest first, narrowed by `jurisdiction`, `visit_id`, `job_id`, `applicator_id`, `product_item_id`, and `applied_from` and `applied_until` (instants, half-open)          |
| Jurisdictions as data    | `/jurisdictions`: a code (`US-DE`), the fields a record must have there (`required_fields`) and `retention_years`; a record missing one is 422, naming each               |
| The report               | `GET /application-records/report.csv?jurisdiction=&from=&until=`: one row a record, columns in a fixed order (`reportColumns`), formula-like text escaped                 |
| Offline clients          | Client-made IDs (a replay is 200, another body 409), `Idempotency-Key`, and `/application-records/changes` and `/jurisdictions/changes` ([offline-ready writes][offline]) |
| Jurisdictions, mergeable | `version`, `ETag` and `If-Match` (412 when stale), soft deletes kept as tombstones in the feed                                                                            |

A jurisdiction's code never changes: records name it by its code, as it was when each was checked. Changing a
jurisdiction's rules or deleting it leaves the records made under it as they are.

## Its seams

Every other record a snapshot names is a reference alone, an ID kept beside what was copied, never called: the
product's catalog item (`item_`, a regulated product: one with a registration number, which the record copies), the
applicator (`user_`), the customer (`customer_`), the place (`place_`), and the visit (`visit_`, an agreements visit) or
job (`job_`, a field service job) it was applied at.

The app records products applied from a stop on My day (`web/app/app/_records`, a form any page with a stop can draw),
and lists, corrects and reports them on the workspace's Application records page. What's still to come is in
[Open work](../../docs/engineering/open-work.md#application-records-the-rest).

[offline]: ../../docs/engineering/architecture.md#offline-ready-writes
