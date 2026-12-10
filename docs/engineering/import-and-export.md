---
title: Import and export
description: >-
  How everything a workspace holds leaves it and comes back: the export seam every service and app implements, the
  archive's format, the workspace export, the import with its dry run, idempotent rows and undo, and switching.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

A workspace's data is its own. Any owner can export everything it holds, on every plan, whenever they ask, for free.
They get an archive in a documented format that a script or another system reads without guessing. The same archive
imports into another workspace, in this installation or another. Import checks every row first, writes only once an
owner has reviewed the check, and can be undone. Leaving takes everything with it, and nothing about leaving costs
anything.

## The seam

Every part of a workspace leaves through one contract, `internal/export`, and comes back through it. A **part** is
what one service holds: today `tenants`, `apps`, `webhooks`, `billing`, `ai`, `contacts`, `customers` and `sales`, plus
the platform's own, the security log.
Apps will be parts too, the first-party ones included. Every part implements the same contract, with no special path
for any of them.

A part holds **kinds** of object, such as members, teams, webhooks or usage. A kind is a list, read a page at a time.
The contract is a set of internal endpoints on the part's internal handler. They are called over HTTP through
`internal/rpc`, in process or remote, like any other call between services:

| Endpoint           | In                                                                | Out                                                                                                |
| ------------------ | ----------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `/export-kinds`    | the workspace                                                     | each kind: its name, what a row is, its columns, and whether an import takes it back, and how      |
| `/export-pages`    | the workspace, a kind, a cursor, a limit                          | a page of rows, each a JSON object as the API shows it, and the next cursor                        |
| `/import-rows`     | a page of one kind's rows, an import, who imports, dry run or not | each row's outcome (create, update, unchanged, skip, invalid), what it became, and what it changes |
| `/import-undos`    | a kind, an import                                                 | how many of the import's changes were reverted                                                     |
| `/import-discards` | an import                                                         | the import's dry run forgotten                                                                     |

A part reads only its own tables, in the workspace's tenant (`database.InTenant`), so row-level security bounds what
it can answer, as it bounds a request. A row uses TypeIDs and times in UTC, and never holds a secret: no token or
token hash, no password, no signing secret, no sealed key, and no header a webhook attempt sent. Every kind's
description says what it leaves out.

A kind that imports declares it (`ImportInfo`): whether it's imported, a note saying what doesn't carry over or why
it isn't imported, and its **fresh** columns, the ones the workspace makes anew (an ID, when it was made). Every other
column comes back as it was. Whether a kind imports is the importing workspace's to say, at the time of the import,
never the archive's.

## The archive

`harbinger.workspace_export`, version 1: a zip, with one folder per part.

- `<part>/<kind>.jsonl`: one row a line, as the part gave it. This is the file an import reads.
- `<part>/<kind>.csv`: the same rows for a spreadsheet. It has a header of the kind's columns and CRLF line endings
  (RFC 4180). Nested values are written as JSON. A cell a spreadsheet would read as a formula starts with `'`.
- `manifest.json`, written last. It holds the format and its version, the export's ID, the workspace's ID, slug and
  name, when the export was asked for and finished, and every part's kinds. Each kind lists its description, columns,
  import information, row count, its two files, and the SHA-256 of its JSON Lines file.

The version changes only when a reader written for the old one would misread the new one. Adding a part, a kind or a
column doesn't change it. Renaming or removing one does, and so does changing what a field means. An import reads
every version up to its own and refuses a newer one, saying so.

## The workspace export

An owner asks for one (`POST /workspaces/{workspaceId}/exports`). Anyone else gets 403. While another export is
queued or being built, asking again is 409, and the error names it. The export is a job on the `exports` service's
queue (`exports.build`) that runs on every API machine:

1. It reads every part a page at a time into an archive on the machine's disk. It writes its progress (kinds written,
   rows) every few seconds and yields to requests between pages (`jobs.Pace`).
2. It puts the archive in the private bucket (`internal/storage`), under `exports/`.
3. It marks the export ready until 7 days from then, and emails the owner who asked, through identity, as security
   mail. The email links to the settings page, never to the archive.

A download (`POST .../exports/{exportId}/downloads`) is a presigned link to the archive that works for five minutes.
A new link is made each time one is asked for, and each request is written to the security log, as asking for the
export was. When an export expires, its job (`exports.expire`) deletes the archive and keeps the export as the record
that it was made.

A build that fails is tried again three times. After the last, the export fails and the owner is told. An export
whose build stops reporting progress for an hour is failed the next time someone asks for an export, so a lost build
never blocks another.

## Import

An import brings an export's archive into a workspace in four steps. Each runs as a job and can be watched.

1. **Upload.** `POST /workspaces/{workspaceId}/imports` takes the archive's size (up to 1 GiB) and answers with a
   presigned `PUT` the browser uses to send the zip straight to the bucket. Only one import is under way in a
   workspace at a time.
2. **Check (dry run).** `POST .../checks` reads the archive back:
   - It checks the archive whole before reading any row: the manifest, the format's version, and every kind's file
     against its checksum and its row count.
   - It then sends every row to the part that takes it, as a dry run. Each row runs inside a savepoint that is always
     rolled back, so nothing the importer did is kept.
   - The result is a summary per kind and a diff of every row that would change something (create, update, skip or
     invalid), field by field.
   - Kinds the workspace doesn't take are listed with their reasons.
3. **Apply.** `POST .../applications`, once checked, makes what the check said, written to the security log as the
   same changes made by hand are, by the owner who imports.
4. **Undo.** `POST .../undos` reverts what the import did, newest first: what it made is deleted, and what it changed
   is put back.

Instead of applying, `DELETE .../imports/{importId}` discards the import. An archive is kept for 7 days. An import not
applied by then is discarded, and its archive is deleted.

### Idempotent and resumable

Each part keeps an **import ledger** in its own schema (`export.LedgerMigrations`, a component like the job queue):

- **The map** (`import_map`) records, for each kind and each row's ID in its archive, the object the row became, or
  matched. A row imported again finds its object and compares itself with it, so importing the same archive twice
  changes nothing the second time.
- **The changes** (`import_changes`) record what each import created or updated, in order. They hold the row's answer,
  so the same page sent again by the same import gets the same answer, and what each update replaced, so undo can put
  it back.
- **The plans** (`import_plans`) record what a dry run would create or match. Later rows of the same dry run use them
  to resolve their references (a team member's team) exactly as the apply will.

An import's progress (the kind and the row) is written in the same transaction as each page's results. A phase run
again, because its machine stopped or a part failed, picks up at the page where it stopped. Anything it sends twice is
answered from the ledger. Where a row has no record of its own, an importer looks for the row's own ID in the
workspace, then matches a natural key, before it creates anything: a team by its slug, a webhook by its URL. A
restored archive updates the objects it finds instead of duplicating them.

An importer creates through the same writes the API's creates use, as a client that works offline does
([offline-ready writes](architecture.md#offline-ready-writes)): each row it creates keeps its ID from the archive, since an ID is unique only in
its workspace, so links to it from outside still find it. An export holds each record's `version`, and an import
makes it afresh: the workspace's records count their own changes.

### What comes through today

| Part        | Kind                                                         | Imported | How                                                                                           |
| ----------- | ------------------------------------------------------------ | -------- | --------------------------------------------------------------------------------------------- |
| `tenants`   | `workspace`                                                  | Yes      | Its settings: the longest a token may last. Its name and address stay the importer's own.     |
| `tenants`   | `teams`, `team_members`                                      | Yes      | Matched by slug. Only people who are already members are put in teams; the rest are skipped.  |
| `tenants`   | `members`, `invitations`                                     | No       | People join by invitation, never by an import.                                                |
| `tenants`   | `domains`, `sso_connections`, `access_tokens`, `scim_tokens` | No       | Proof and secrets don't carry over: verify again, set up again, make new tokens.              |
| `tenants`   | `legal_holds`                                                | No       | A hold keeps what its own workspace holds: an owner places one where it's needed.             |
| `webhooks`  | `webhooks`                                                   | Yes      | Switched off, each with a new signing secret: rotate it, give it to the receiver, turn it on. |
| `webhooks`  | `deliveries`, `attempts`                                     | No       | A record of what the old workspace sent.                                                      |
| `apps`      | `installations`, `registered_apps`                           | No       | An import never grants an app access, and an app's credentials are never exported.            |
| `billing`   | `accounts`, `usage`                                          | No       | Billing belongs to the workspace that pays.                                                   |
| `ai`        | `policies`                                                   | Yes      | Whether the assistant is on, set by the owner who imports.                                    |
| `contacts`  | `contacts`                                                   | Yes      | Organizations first, each with its emails and phones, keeping its ID.                         |
| `customers` | `customers`, `places`, `roles`                               | Yes      | Each keeping its ID and naming the same contacts; a role a contact holds already is kept.     |
| `sales`     | `pipelines`, `deals`                                         | Yes      | Each keeping its ID; a deal names the same customer and contacts. Shown once Pipeline is in.  |
| `platform`  | `security_log`                                               | No       | A workspace's own record. The import is recorded in the new workspace's log.                  |

A record names another by its ID, in its own part or another's: a person their organization, a customer its contact, a
deal its customer and contacts. An import keeps every ID, and the parts come in an order where each comes before those
whose rows name it (contacts, then customers, then sales), so whatever a row names is in the workspace by the time it's
applied. A dry run reads a reference to another part's row it hasn't applied yet as one the import will make; the
apply checks it, and refuses a row whose reference isn't there. Custom fields are in the export; an import sets them
once objects and fields lets a workspace define its own.

The assistant's conversations aren't in a workspace's export: each is private to the person who had it, and the
workspace's owners never read them ([the assistant](assistant.md#conversations)).

A new kind becomes importable by giving it an `Importer` (`Source`, `Apply`, `Revert`) and mounting it with
`export.MountImports`. Apply answers a dry run by the same checks it applies, and writes nothing. It refuses a row with
`invalid` or `skip` and a sentence saying why, never with an error, because an error fails the whole page so it is
sent again.

### Importers from other systems

Moving from another system is the same pipeline with a different first step. A **connector** reads the other system
through its public API and writes it through ours, as any integration does. It keeps a crosswalk from that system's
IDs to ours, runs a dry run first, suppresses side effects while history comes in, and moves in cohorts
([universal capabilities](../product/universal-capabilities.md#import-and-export)). Spreadsheet imports into an
object (mapping columns, converting by field type, matching on a unique field) follow once objects and fields exist,
through the same ledger, dry run and undo.

## Switching

A workspace that leaves takes everything with it, free, on every plan:

- the export of every kind of object it holds;
- a documented format with a version, and a manifest that names every file and how to check it;
- an import that reads it back.

Nothing about leaving is charged, delayed or held back, as [our promises](../product/pricing.md#our-promises) and the
EU Data Act ask.

## Where it lives

| What                                                        | Where                                                                                                    |
| ----------------------------------------------------------- | -------------------------------------------------------------------------------------------------------- |
| The seam: export, import, the ledger, the archive           | [`internal/export`](../../internal/export)                                                               |
| Exports and imports, their jobs, their API and their emails | [`services/exports`](../../services/exports/README.md)                                                   |
| Each service's part                                         | `services/<name>/export.go` and `import.go`                                                              |
| The settings page                                           | `web/app/app/[workspace]/settings/export`                                                                |
| The tests, end to end with two workspaces                   | `cmd/harbinger/exports_test.go`, `cmd/harbinger/imports_test.go`, `cmd/harbinger/records_import_test.go` |
