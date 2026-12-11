# tasks

Tasks: something to do, by a day or a time, for a member, on a record of any object or on none. Part of a record's
life ([the design](../../docs/engineering/records-life.md#whats-built)), in the core. Hosted by the API
(`cmd/harbinger`).

| What                                    | Where                                                                        |
| --------------------------------------- | ---------------------------------------------------------------------------- |
| The service and its operations          | [`tasks.go`](tasks.go)                                                       |
| Its events, and its log for followers   | [`client`](client/client.go)                                                 |
| Tables, under forced row-level security | [`migrations/20261211031500_tasks.sql`](migrations/20261211031500_tasks.sql) |
| A record's reference and its owners     | [`internal/recordref`](../../internal/recordref/recordref.go)                |

## The API

Under `/workspaces/{workspaceId}`, for every member and a workspace's own token: `tasks:read` and `tasks:write`.

| Operation                                  | Does                                                                             |
| ------------------------------------------ | -------------------------------------------------------------------------------- |
| `GET /tasks`, `POST /tasks`                | Lists them soonest due first (`assignee=me`, `status=open`, a record); adds one. |
| `GET`, `PATCH`, `DELETE /tasks/{taskId}`   | Reads one; changes it (`If-Match`); deletes it, leaving a tombstone.             |
| `GET`, `POST .../records/{recordId}/tasks` | A record's tasks; adds one to it.                                                |
| `POST /task-batches`                       | Assigns or closes up to 100 at once, each answered alone.                        |
| `GET /tasks/changes`                       | What changed since a cursor, tombstones included: for copies kept offline.       |

A task's assignee must be the workspace's member (the tenants client says). One on a record the caller may not read
(the record's owner says) is hidden from them, unless they're its assignee or its maker. It records `task.created`,
`task.assigned`, `task.completed` and `task.reopened`, each with whom to tell, never the acting person.
