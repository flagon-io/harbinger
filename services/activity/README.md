# activity

What happens around a record of any object: its comments, with replies and mentions, and its timeline, which merges
them with the entries other services' events put on it. Part of a record's life
([the design](../../docs/engineering/records-life.md#whats-built)), in the core. Hosted by the API (`cmd/harbinger`).

| What                                    | Where                                                                              |
| --------------------------------------- | ---------------------------------------------------------------------------------- |
| The service and its operations          | [`activity.go`](activity.go)                                                       |
| Comments, revisions and mentions        | [`comments.go`](comments.go), [`mentions.go`](mentions.go)                         |
| The timeline                            | [`timeline.go`](timeline.go)                                                       |
| Entries from the tasks service's events | [`follow.go`](follow.go)                                                           |
| Its events, and its log for followers   | [`client`](client/client.go)                                                       |
| Tables, under forced row-level security | [`migrations/20261211033000_activity.sql`](migrations/20261211033000_activity.sql) |

## The API

Under `/workspaces/{workspaceId}`. Reading needs `comments:read` (`timeline:read` for the timeline), which a
workspace's own token may hold; writing needs `comments:write`, a person's alone.

| Operation                                     | Does                                                          |
| --------------------------------------------- | ------------------------------------------------------------- |
| `GET`, `POST .../records/{recordId}/comments` | A record's comments, oldest first; starts a thread on it.     |
| `POST /comments/{commentId}/replies`          | Replies in its thread: a reply to a reply joins the same one. |
| `GET`, `DELETE /comments/{commentId}`         | Reads one; deletes your own, leaving it in its thread, empty. |
| `POST /comments/{commentId}/revisions`        | Edits your own (`If-Match`), keeping each revision.           |
| `GET /comments?mentions=me`                   | The comments mentioning you, newest first.                    |
| `GET /comments/changes`                       | What changed since a cursor: for copies kept offline.         |
| `GET .../records/{recordId}/timeline-entries` | Its comments and entries, newest first (`kind`).              |

A mention is a CommonMark link, `[@Avery Stone](mention:user_…)` or `mention:team_…`; naming anyone who isn't the
workspace's is 422, naming them. Events carry IDs and whom to tell, never a comment's body.
