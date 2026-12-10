# sales

The Sales app: pipelines with stages, and deals that move through them
([Core and apps](../../docs/product/core-and-apps.md)). It's a first-party app a workspace installs, the catalog's
Pipeline: its operations answer 404 in a workspace without it. It requires Contacts. It names Contacts' contacts and
Customers' customers by ID, and checks them through those apps' clients, never their tables.

| What                                        | Where                                                            |
| ------------------------------------------- | ---------------------------------------------------------------- |
| Pipelines, deals and the contacts on each   | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql) |
| The operations, under `/workspaces/{id}/`   | [`sales.go`](sales.go): `pipelines` and `deals`                  |
| Tests against real Postgres, two workspaces | [`sales_test.go`](sales_test.go)                                 |

- **A pipeline** has stages in order, as a status field's settings: each a `key` deals name, which never changes, a
  `label`, and a `category`, `open`, `won` or `lost`. A new one gets Lead, Qualified, Proposal, Negotiation, Won and
  Lost unless it's given its own. Removing a stage deals are in, or deleting a pipeline with deals, is 409.
- **A deal** is in one pipeline, at one of its stages (its first, unless given), and carries its stage's category, so
  a board shows won and lost apart. Its value is money as the core keeps it: an integer count of the currency's minor
  unit and the currency (`{"amount": 1250000, "currency": "USD"}` is $12,500.00). It has an expected close (a day),
  a customer, the contacts working it in order, an owner, and notes in `description`. Moving it on the board is a
  merge patch of `stage`; `stage_changed_at` says when it last moved.

Every write is [offline-ready](../../docs/engineering/architecture.md#offline-ready-writes), as Contacts' and
Customers' are, with a changes feed per object: `/pipelines/changes` and `/deals/changes`. What joins it as the
foundation lands is in [open work](../../docs/engineering/open-work.md#crm-on-objects-and-fields).
