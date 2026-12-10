# customers

The Customers foundation app: the commercial relationship, an account held by a person or an organization, with its
places and the contacts who act for it ([Core and apps](../../docs/product/core-and-apps.md#foundation-apps)). Every
workspace has it. It requires Contacts, whose contacts it names by ID and checks through Contacts' client, never its
tables.

| What                                               | Where                                                                 |
| -------------------------------------------------- | --------------------------------------------------------------------- |
| Customers, places and roles                        | [`migrations/`](migrations/)                                          |
| The demo's customers and places, at the seed's IDs | [`seed.go`](seed.go), after Contacts' seeds their holders             |
| The operations, under `/workspaces/{id}/customers` | [`customers.go`](customers.go)                                        |
| Finding customers and their places for other apps  | [`client`](client/client.go): `Lookup` and `Places`, in one workspace |
| Tests against real Postgres, two workspaces        | [`customers_test.go`](customers_test.go)                              |

- **A customer** is held by one contact, a person or an organization; its `kind` is the contact's, and its name the
  contact's unless given. It has a currency and an owner.
- **Places** are where work happens for it, apart from where its bills go: a label, an address in the core's shape
  (the country leads, then lines and the administrative levels, [as designed](../../docs/engineering/open-work.md#crm-on-objects-and-fields)),
  its point on the map (the core's geo_point: named `latitude` and `longitude`, to six decimals), and notes for whoever goes there.
  Apps that work at a customer's places, routing among them, read them through the client.
- **Roles** are contacts acting for it: `primary`, `admin`, `billing`, `authorized` and `read_only`. A contact may
  hold several, on several customers.

Every write is [offline-ready](../../docs/engineering/architecture.md#offline-ready-writes), as Contacts' are, with a
changes feed per object: `/customers/changes`, `/customer-places/changes` and `/customer-roles/changes`. Deleting a
customer leaves tombstones of its places and roles too.
