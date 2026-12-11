# files

A workspace's files, attached to any record ([files and attachments](../../docs/engineering/records-life.md#files-and-attachments)):
their names, the versions of their bytes in a private bucket of their own, and the records each is attached to by
reference, an object's key and a record's TypeID. The bytes never pass through the API: a browser uploads them by a
presigned `PUT` and reads them by a presigned `GET` that lasts five minutes. The service is hosted by the API
(`cmd/harbinger`), which also runs its job runner and its events relay.

| What                                               | Where                      |
| -------------------------------------------------- | -------------------------- |
| The service, its settings and its jobs             | [`files.go`](files.go)     |
| The operations                                     | [`api.go`](api.go)         |
| Checking what arrived, the scan, and links         | [`check.go`](check.go)     |
| The scanner: `none`, or a ClamAV daemon            | [`scan.go`](scan.go)       |
| The sweep: abandoned uploads, and the trash        | [`sweep.go`](sweep.go)     |
| Tables, under forced row-level security            | [`migrations`](migrations) |
| Keeping a file a service made, write-once          | [`keep.go`](keep.go)       |
| The client other services list and keep files with | [`client`](client)         |
| Seeding the demo's photos                          | [`seed.go`](seed.go)       |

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

## Write-once files

A service keeps a file it made as a record through the client (`filesclient.Keep`, the internal `/file-keeps`): a
signed quote, say. It sends the bytes (8 MiB at most), a name, a type, an ID it made, and the records to attach it to.
The file is made with its one version ready as it's made (nobody uploaded it, so it's neither sniffed against a
declared type nor scanned), its bytes put in the bucket in the same transaction, and it's marked `write_once`. The
same keep again answers the same file; another at its ID is 409 (`ErrTaken`). With no bucket it's 503
(`ErrUnavailable`), for the caller to try later.

A write-once file is never renamed, given another version, detached or put in the trash: the API answers 409, and
triggers refuse it whatever a query asks, its version's bytes, key and hash included. Attaching it to another record
adds a reference, and is allowed. A deleted workspace's purge deletes it with the rest. Its link downloads it, as any
file that isn't a raster image or a PDF.

## Seeding

`harbinger seed` keeps the demo's photos (`seed.DemoPhotos`): pictures the seed draws, never taken of anything real,
each a file at a fixed ID with one version, ready as it's made and its scan skipped, its bytes put in the bucket, and
attached to its job by the technician who took it. `--missing` makes only the ones that aren't there; `--reset` puts
each back as written: its name, out of the trash, its seeded version current and its bytes in the bucket again. With
files off, it keeps none and says so.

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
