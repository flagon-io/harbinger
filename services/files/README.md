# files

A workspace's files, attached to any record ([files and attachments](../../docs/engineering/records-life.md#files-and-attachments)):
their names, the versions of their bytes in a private bucket of their own, and the records each is attached to by
reference, an object's key and a record's TypeID. The bytes never pass through the API: a browser uploads them by a
presigned `PUT` and reads them by a presigned `GET` that lasts five minutes. The service is hosted by the API
(`cmd/harbinger`), which also runs its job runner and its events relay.

| What                                                 | Where                      |
| ---------------------------------------------------- | -------------------------- |
| The service, its settings and its jobs               | [`files.go`](files.go)     |
| The operations                                       | [`api.go`](api.go)         |
| Checking what arrived, the scan, and links           | [`check.go`](check.go)     |
| The scanner: `none`, or a ClamAV daemon              | [`scan.go`](scan.go)       |
| The sweep: abandoned uploads, and the trash          | [`sweep.go`](sweep.go)     |
| Tables, under forced row-level security              | [`migrations`](migrations) |
| The client other services list a record's files with | [`client`](client)         |

## The API

Everything is under `/workspaces/{workspaceId}`. Reading needs `files:read`, and changing needs `files:write`.
Another workspace's file, or a record's that isn't there, is 404; a record ID of another object's type is 422.

| Operation                                                        | Does                                                                         |
| ---------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| `GET`, `POST /objects/{objectId}/records/{recordId}/attachments` | A record's files; makes a file, attached, answering where to upload it.      |
| `PUT`, `DELETE .../attachments/{fileId}`                         | Attaches a file to another record; detaches it (the last detach trashes it). |
| `GET /files/changes`                                             | The changes feed, with tombstones.                                           |
| `GET`, `PATCH`, `DELETE /files/{fileId}`                         | One file; renames it; puts it in the trash.                                  |
| `POST /files/{fileId}/versions/{versionId}/completions`          | Says the bytes are up: they're checked, then scanned.                        |
| `GET /files/{fileId}/link`                                       | A link to the bytes that works for five minutes.                             |

## Jobs

| Kind          | Does                                                                                                       |
| ------------- | ---------------------------------------------------------------------------------------------------------- |
| `files.scan`  | Streams a version's bytes to the scanner; ready when clean, rejected (bytes deleted) when not.             |
| `files.sweep` | Each hour, per workspace: deletes uploads never completed after a day, and purges the trash after 30 days. |

## Settings

`FILES_AWS_ENDPOINT_URL_S3`, `FILES_BUCKET_NAME`, `FILES_AWS_REGION`, `FILES_AWS_ACCESS_KEY_ID`,
`FILES_AWS_SECRET_ACCESS_KEY` and `FILES_SCANNER`
([the settings](../../web/docs/content/docs/get-started/self-hosting/settings.mdx)). Locally each defaults to
`compose.yml`'s RustFS and `none`. Anywhere else, with neither credential set files are off and every operation
answers 503; with either, every setting is required.
