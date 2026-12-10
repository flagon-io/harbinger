# connectors

Accounts a workspace and its members connect at other systems: members' calendars, synced both ways, and the
workspace's contacts, imported once. Hosted by the API (`cmd/harbinger`), which also runs its job runner. How it works,
and why: [docs/engineering/connectors.md](../../docs/engineering/connectors.md).

| What                                                        | Where                                                                                                                        |
| ----------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| The service, its options and its jobs                       | [`connectors.go`](connectors.go)                                                                                             |
| The registry of connectors: capabilities, owners, scopes    | [`catalog.go`](catalog.go)                                                                                                   |
| Connections: connect (OAuth with PKCE), read, disconnect    | [`connections.go`](connections.go), [`feed.go`](feed.go)                                                                     |
| Tokens: sealed, refreshed, re-sealed; activity              | [`tokens.go`](tokens.go)                                                                                                     |
| The Test action                                             | [`tests.go`](tests.go)                                                                                                       |
| Busy times and calendar entries, and the internal endpoints | [`calendar.go`](calendar.go), [`client`](client/client.go)                                                                   |
| Calendar sync: reading, writing out, conflicts              | [`sync.go`](sync.go), [`syncengine`](syncengine/syncengine.go)                                                               |
| Contacts import                                             | [`contacts.go`](contacts.go)                                                                                                 |
| Calendar notifications: channels, and the public endpoint   | [`notifications.go`](notifications.go)                                                                                       |
| The providers: Google, Microsoft, and the test provider     | [`provider.go`](provider.go), [`google.go`](google.go), [`microsoft.go`](microsoft.go), [`testprovider.go`](testprovider.go) |
| The fake provider both protocols are tested against         | [`fake`](fake/fake.go)                                                                                                       |
| Tables, under forced row-level security                     | [`migrations`](migrations/00001_baseline.sql)                                                                                |

## The API

Under `/workspaces/{workspaceId}`. A member's connected account is theirs alone, owners and admins included, and goes
when they leave the workspace; the workspace's integrations (contacts) are its owners' and admins'; another
workspace's connection, or another member's, is 404. Reading needs `connections:read`,
acting `connections:write`; busy times `calendar:read`, entries `calendar:write`.

| Operation                                                                                     | Does                                                                                       |
| --------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| `GET /connectors`                                                                             | Lists the connectors, each `available` or not on this server (and why), test ones labeled. |
| `POST /connection-requests`, `POST /connection-callbacks`                                     | Starts connecting (the provider's consent URL), and finishes it with the code.             |
| `GET /connections[/{connectionId}]`, `GET /connections/changes`                               | Lists or reads connections, with their health; the changes feed, tombstones too.           |
| `DELETE /connections/{connectionId}`                                                          | Disconnects, with `If-Match`: revokes where it can, and forgets its busy times.            |
| `POST /connections/{connectionId}/tests`                                                      | Tests it, step by step, in plain words.                                                    |
| `POST /connections/{connectionId}/syncs`                                                      | Syncs a calendar now.                                                                      |
| `GET /connections/{connectionId}/activities`                                                  | Its recent activity, newest first.                                                         |
| `POST /connections/{connectionId}/contact-imports`                                            | Previews (`dry_run`) or runs a contacts import.                                            |
| `GET /busy-times[/changes]`                                                                   | Members' busy times from their calendars; the changes feed.                                |
| `GET`, `PUT`, `DELETE /calendar-entries/{calendarEntryId}`, `GET /calendar-entries[/changes]` | Entries on members' calendars, by IDs clients choose, with `If-Match`.                     |

One operation is public, outside any workspace: `POST /connection-notifications/{connectionId}`, where a calendar's
provider says it changed, proven by its channel's token; it queues the connection's sync.

## Tests

`make test` runs them against Postgres: the whole connect, sync, conflict and disconnect cycle for both protocols
against the fake provider over HTTP, the test provider, contacts import, refresh and reconnect, calendar notifications
over HTTPS, and the changes feed, each with two workspaces. The contract tests check every request against the
providers' pinned specs (`testdata/specs`), with no network.
