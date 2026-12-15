# search

The core's search and saved views. So far it keeps saved views: how a person comes back to an object's list, its
filter, sort, columns, grouping and layout. Start with [`search.go`](search.go). The design is
[the filter language and views](../../docs/engineering/filters.md#saved-views); search itself is
[search](../../docs/engineering/search.md), not built yet.

| What            | How                                                                                                                                                                                                     |
| --------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Views           | `/views`, `?object=` for one object's. A view is a member's own, a team's, or the workspace's (`owner_kind`)                                                                                            |
| Who sees one    | Postgres: `views_owner`, a restrictive policy beside the tenant's, shows the workspace's to everyone, a member's own to them alone, a team's to its members, through `internal/recordaccess`' functions |
| Sharing         | `views:share` (admins and owners by default) makes a team's or the workspace's view, and changes any shared one. Its maker may change it too. Anyone who sees one may copy it (`.../copies`)            |
| Checked on save | The definition against the object's, from the objects service's client: the filter and sort as the list checks them (`filter.CheckQuery`), and the columns, grouping and layout's fields                |
| Running one     | `GET /views/{viewId}/records`: the object's own list, by `QUERY`, through the API's router as the person asking (`server.Handler.ListAs`). Fresh, and exactly what they may see                         |
| Offline clients | Client-made `view_` IDs, `Idempotency-Key`, `version` and `If-Match`, soft deletes, and `/views/changes`                                                                                                |
| Scopes          | `views:read` lists, reads and runs views; `views:write` makes, changes, copies and deletes them. Running one needs the list's own scope and permission too                                              |

## Its seams

- **Objects.** An object's definition comes from the objects service's client, when a view is saved.
- **Lists.** A view's records come from the API's own handler (`WithLists`), as the assistant's actions and
  workflows' do. A process running `search` without the API can't run a view: it answers 503.

## What we follow

From the playbook, read on 2026-12-15:

- [Filtering & Sorting](https://www.syntaqx.com/docs/requests/filtering-and-sorting): only allowlisted fields filter
  and sort, else 422; filters and sort are part of the result set's identity, so a page's cursor holds only with the
  query that made it, which a view's paging keeps by sending the same query each page.
- [HTTP QUERY](https://www.syntaqx.com/docs/requests/http-query): a structured filter goes in a body, never a URL.
- [Pagination](https://www.syntaqx.com/docs/requests/pagination#navigation-lives-in-the-link-header): the next page
  in `Link`, followed as given.
- [Search: tenants and permissions in results](https://www.syntaqx.com/docs/building-blocks/search#tenants-and-permissions-in-results):
  visibility applied in the query, before paging and counts, by the layer, never the caller: a view runs the owner's
  list, under its own policies, rather than keeping results.
- [Caching & Conditional Requests: If-Match](https://www.syntaqx.com/docs/requests/caching#optimistic-concurrency-if-match)
  and [Offline-First Sync](https://www.syntaqx.com/docs/building-blocks/offline-sync#the-device-outbox): versions,
  `If-Match` and 412, and client-made IDs that make a retry safe.
