# catalog

What a workspace sells: the services it performs and the products it supplies, each with its price per unit. A
foundation app, always present: jobs, quotes and invoices price their lines from it, and copy the price they used, so
changing an item never changes what already priced it. Hosted by the API (`cmd/harbinger`).

| What                                   | Where                                                                     |
| -------------------------------------- | ------------------------------------------------------------------------- |
| The service, its operations            | [`catalog.go`](catalog.go)                                                |
| Lookups for other services             | [`internal.go`](internal.go), called through [`client`](client/client.go) |
| Items, under forced row-level security | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql)          |
| Idempotency keys                       | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql)          |

## The API

Under `/workspaces/{workspaceId}`, for every member. Reading needs the `catalog-items:read` scope, changing
`catalog-items:write`.

| Operation                                        | Does                                                                                   |
| ------------------------------------------------ | -------------------------------------------------------------------------------------- |
| `GET /catalog-items`, `POST /catalog-items`      | Lists them by name (`kind`, `active`, `q`); adds one.                                  |
| `GET`, `PATCH`, `DELETE /catalog-items/{itemId}` | Reads one; changes it (merge patch); deletes it, softly.                               |
| `GET /catalog-items/changes`                     | Every item made, changed or deleted since a cursor, in order: for copies kept offline. |

An item's price is a [rate](../../internal/money/money.go): an exact decimal string of the currency's minor units, its
ISO 4217 currency, and the unit it's per (`{"amount": "12500", "currency": "USD", "per": "each"}` is $125.00 each).
Every price has a tax behavior (`exclusive`, tax added on top, unless it says) and a tax code (`general`).

A regulated product carries its `registration_number` with its regulator and its `active_ingredient`, as its label
gives them: an item with a registration number is one, and `regulated=true` lists them. Application records copy both
when a product is applied, so a technician picks the product and never types them.

## Offline and retries

Every write is safe to make offline and to retry:

- A create may carry the `id` the client made (an `item_` TypeID over a UUIDv7): the same create again answers 200 with
  the item it made; one with another body is 409. An ID is unique in its workspace, never across them.
- Every write takes an `Idempotency-Key`.
- Every item has a `version`, one more with each change; `PATCH` and `DELETE` take `If-Match` with it, and a stale one
  is 412.
- A delete is soft: the item leaves the catalog, the feed reports its tombstone (`deleted_at` set), and a delete repeated is 204.
- The feed is ordered by the transaction that last wrote each item, and reads only those older than every one still
  running, so nothing commits behind a cursor. An item's `ETag` is its version.

## For other services

`client.Items(ctx, ids)` answers the items with those IDs, deleted ones left out, for a job or a document to copy
their name and price onto its lines.
