# example

The reference service: the one every other is copied from. It keeps notes, a tenant's short texts, and does each thing
a service does once, the way every service does it. Start with [`example.go`](example.go).

| What                                                        | Where                                                                |
| ----------------------------------------------------------- | -------------------------------------------------------------------- |
| Its schema, built by its own migrations                     | [`migrations/`](migrations/), applied by `harbinger migrate`         |
| Tenant-owned rows under forced row-level security           | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql)     |
| Queries in SQL, compiled by sqlc                            | [`queries.sql`](queries.sql) into `internal/store` (`make generate`) |
| Documented Huma operations acting for the request's tenant  | [`example.go`](example.go)                                           |
| The permission each operation needs                         | [`client/permissions.go`](client/permissions.go)                     |
| Tests against real Postgres, each with two tenants          | [`example_test.go`](example_test.go)                                 |
| A test through the edge, as the API serves it               | [`example_test.go`](example_test.go)'s `TestThroughTheEdge`          |
| A list reaching related records, within and across services | [`related_test.go`](related_test.go)                                 |

It's never hosted or deployed: the API doesn't wire it, and no environment has its schema. Its tests run locally
(`make up`, then `make test`) and in CI.

## Making a service from it

1. Copy the directory to `services/<name>`, and rename the package, `Name`, the schema in the migrations, queries and
   `schema.sql`, and the table. Its migrations are new, so each is named for the UTC time it's written, never
   numbered as this one's first ones are: make each with `make migration IN=services/<name> NAME=<what_it_does>` and
   copy in what it needs (a test refuses a new numbered migration).
2. Run `make generate`.
3. Add it to the hosted services in [`cmd/harbinger/main.go`](../../cmd/harbinger/main.go). Its operations appear in
   the API's OpenAPI document, and the docs' reference, on their own.
4. Name whose it is: add it to its app's `Services` in
   [`services/apps/catalog_data.go`](../apps/catalog_data.go), or, if it knows no domain, to the core's in
   [`services/apps/owners.go`](../apps/owners.go), then run `make generate` for `.github/CODEOWNERS`. Every service is
   one app's or the core's, and `cmd/harbinger`'s `TestOwnership` fails until it is
   ([apps own their parts](../../docs/engineering/architecture.md#apps-own-their-parts)). Its pages go in the app's
   route group, `web/app/app/[workspace]/(workspace)/(<app>)/`.

A tenant-owned table always has `tenant_id`, row-level security enabled and forced, and a policy:
`harbinger migrate` refuses to finish otherwise. The policy reads the tenant as
`current_setting('app.tenant_id')::uuid`, never with `missing_ok` or `NULLIF`, so a query without a tenant errors
rather than seeing no rows: copy it from
[`migrations/00001_baseline.sql`](migrations/00001_baseline.sql), whose notes' policy is the one to copy.

## Routes in a workspace

A tenant's resources live in its workspace, and their routes under it: `/workspaces/{workspaceId}/notes`, by the
workspace's ID. Only there does the edge ([`internal/server/edge.go`](../../internal/server/edge.go)) set a tenant: it
makes the workspace in the path the request's tenant through the caller's membership, or answers 404 (another's
workspace, or an ID that isn't one) before the operation runs. A route outside a workspace has no tenant, so every
query in it is refused.

1. Put the path under `/workspaces/{workspaceId}/`, and embed `httpapi.InWorkspace` in the operation's input, which
   declares that parameter. The path is flat, with no app or service in it (`/workspaces/{workspaceId}/notes`), and
   its top-level name is given to the service in
   [`internal/httpapi/resources.go`](../../internal/httpapi/resources.go), once: the API won't start with an
   operation under a name that isn't the service's own, another service's included. A sub-resource
   (`/notes/{noteId}/revisions`) is the parent's, and needs no line.
2. Declare `Security: auth.SessionOnly()`, or `auth.User(...)` with the scopes a personal access token needs
   (`internal/scope`, adding one with the first operation that checks it): only a member acts in a workspace, and the
   API won't start otherwise.
3. Name the permission it needs: `Extensions: httpapi.Permission(exampleclient.ReadNotes)`, declared in the service's
   client package ([`client/permissions.go`](client/permissions.go)) with what the built-in roles hold, or
   `httpapi.AnyMember()` for what's every member's (their own things, what the workspace shows everyone). The edge
   checks it before the operation runs, and the API won't start with an operation that names neither, a permission
   nobody declared, or one whose scope the operation's tokens don't need
   ([declaring permissions](../../docs/engineering/permissions.md#declaring-permissions)).
4. Act for the tenant in the request's context (`tenancy.FromContext`, through `database.InTenant`), never for the
   path's ID: the edge has already checked the one against the caller.

## Lists

Every list is paginated by cursor ([`internal/httpapi/pagination.go`](../../internal/httpapi/pagination.go)), as
`GET /workspaces/{workspaceId}/notes` is:

1. Embed `httpapi.Page` in the operation's input: `limit` (25 by default, 100 at most; past it is 422, never a silent
   clamp) and an opaque `cursor`.
2. Give its output a ``Link string `header:"Link"` `` field, and its body the bare array.
3. Write the query as a keyset: rows after the cursor's sort key, in the list's order, with the ID as the tiebreaker,
   `LIMIT` its parameter ([`queries.sql`](queries.sql)'s `ListNotes`). Pass it `in.Fetch()`, one more than the page,
   so the page knows whether another follows.
4. Read the cursor with `in.After(ctx, &key)` (false on the first page; a cursor from another list, or with other
   filters, is 422), and cut the rows with `httpapi.Paginate`, which returns the `Link` to the next page, or none on
   the last.

Never `OFFSET`: rows added while someone pages would shift every page after, and deep pages get slower.

## Creates that are safe to retry

A POST that creates takes an `Idempotency-Key` ([`internal/idempotency`](../../internal/idempotency/idempotency.go)),
as `POST /workspaces/{workspaceId}/notes` does:

1. Copy the `idempotency_keys` table from [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql) into a new migration
   (`make migration IN=services/<name> NAME=idempotency_keys`), renaming the schema: the service's own
   `idempotency_keys` table. Where the writes belong to no tenant yet, drop `tenant_id` and the policy,
   as [`services/tenants`](../tenants/migrations/00001_baseline.sql)' does.
2. Make the service's keys, `idempotency.New(pool, Name)`, and register the operation through `keys.Accept(api, op)`.
3. In the transaction of the write, call `idempotency.Claim(ctx, tx)` before writing, and return its error.

Never on an operation whose answer carries a secret: the answer is kept, to replay.
