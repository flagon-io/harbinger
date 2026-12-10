# exports

A workspace's exports and imports ([import and export](../../docs/engineering/import-and-export.md)). An export is
everything the workspace holds, built into one archive that its owners download. An import is such an archive brought
into a workspace: checked by a dry run, applied, and undone if need be. Both read and write every part through the
seam in `internal/export`, never another service's tables. The service is hosted by the API (`cmd/harbinger`), which
also runs its job runner.

| What                                      | Where                          |
| ----------------------------------------- | ------------------------------ |
| The service, and its export operations    | [`exports.go`](exports.go)     |
| Building an export, and expiring it       | [`build.go`](build.go)         |
| The import operations                     | [`imports.go`](imports.go)     |
| An import's check, apply, undo and expiry | [`importjob.go`](importjob.go) |
| The emails, and their previews            | [`email.go`](email.go)         |
| Tables, under forced row-level security   | [`migrations`](migrations)     |

## The API

Everything is under `/workspaces/{workspaceId}`, for the workspace's owners only: anyone else gets 403, and another
workspace's export or import is 404. Reading needs `exports:read`, and changing needs `exports:write`.

| Operation                               | Does                                                                                              |
| --------------------------------------- | ------------------------------------------------------------------------------------------------- |
| `GET`, `POST /exports`                  | Lists exports; asks for one, built in the background, with an email to the owner when it's ready. |
| `GET /exports/{exportId}`               | One export, and how far it has come.                                                              |
| `POST /exports/{exportId}/downloads`    | A link to the archive that works for five minutes.                                                |
| `GET`, `POST /imports`                  | Lists imports; starts one, answering where to upload the archive.                                 |
| `GET`, `DELETE /imports/{importId}`     | One import with its summary; discards one that wasn't applied.                                    |
| `GET /imports/{importId}/results`       | The diff: every row that would change, or changed, something.                                     |
| `POST /imports/{importId}/checks`       | Checks it: a dry run that writes nothing.                                                         |
| `POST /imports/{importId}/applications` | Applies a checked import.                                                                         |
| `POST /imports/{importId}/undos`        | Undoes an applied import.                                                                         |

## Jobs

| Kind             | Does                                                                            |
| ---------------- | ------------------------------------------------------------------------------- |
| `exports.build`  | Builds an export's archive and puts it in the bucket.                           |
| `exports.expire` | Deletes an export's archive 7 days after it's ready.                            |
| `imports.check`  | Checks an import's archive, then dry-runs every row.                            |
| `imports.apply`  | Applies an import, picking up where a run before stopped.                       |
| `imports.undo`   | Reverts what an import did, newest first.                                       |
| `imports.expire` | Deletes an import's archive after 7 days, and discards it if it wasn't applied. |
