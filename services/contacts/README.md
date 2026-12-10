# contacts

The Contacts foundation app: everyone a business talks to, people and organizations, before or without any sale
([Core and apps](../../docs/product/core-and-apps.md#foundation-apps)). Every workspace has it, and it's built as an
app in every way: its own service and schema, and a client ([`client`](client/client.go)) others reach it through.

| What                                              | Where                                                                                             |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| Contacts, their emails and phones                 | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql), under forced row-level security |
| The operations, under `/workspaces/{id}/contacts` | [`contacts.go`](contacts.go)                                                                      |
| Finding contacts for other services               | [`client`](client/client.go): `Lookup`, by ID, in one workspace                                   |
| The people holding the demo's customers           | [`seed.go`](seed.go), at the seed's IDs, before Customers seeds the customers                     |
| Tests against real Postgres, two workspaces       | [`contacts_test.go`](contacts_test.go)                                                            |

A contact is a person or an organization (`kind`, fixed once made): a name, a person's title and organization (an
organization contact), an organization's website, emails and phones in order, the first the primary, phones in E.164,
and an owner, one of the workspace's members. Its own fields are typed columns; `custom_fields` holds the workspace's
own once [objects and fields](../../docs/engineering/open-work.md#crm-on-objects-and-fields) defines them.

Every write is [offline-ready](../../docs/engineering/architecture.md#offline-ready-writes): a create may name its own
ID (a UUIDv7 TypeID) and is idempotent on it, every write takes an `Idempotency-Key`, every contact has a `version`
(its `ETag`) that `If-Match` checks (412), a delete is a tombstone, and `GET .../contacts/changes` is the feed of what
changed since a cursor, ordered by the transaction that wrote each row and never past one still running. Every change
goes through one path, `write`, where permission checks and change events join it.
