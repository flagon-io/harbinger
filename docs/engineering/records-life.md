---
title: A record's life
description: >-
  The design for what happens around every record, whatever its object: history and the timeline, comments,
  mentions and notes, tasks, files in the private bucket, tags, owners and statuses.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design, partly built: [what's built](#whats-built) says which parts, and how they're built. It's item 6 of [the foundation's order](../product/universal-capabilities.md#sequencing),
the core's [A record's life](../product/universal-capabilities.md#a-records-life), and every rule in
[AGENTS.md](../../AGENTS.md) applies. It comes after, and builds on, four other designs:

- **Objects and fields** ([Objects and fields](objects-and-fields.md): `objects`, `records` and its directory,
  `internal/fields`, custom fields, references, statuses): what a record is.
- **The event spine** ([Events and the outbox](events.md)): how a record's changes reach anyone who follows them.
- **Permissions** ([Permissions](permissions.md)): who may read and change a record, its fields, and the actions this
  page adds.
- **The filter language and search**: how lists are narrowed, and how text is found.

Where this page needs something from one of them, it says so under [what it needs from the others](#what-it-needs-from-the-others),
and doesn't build a model of its own beside theirs.

## What's built

Tags, tasks, comments with mentions, and the timeline, on the records of customers, contacts, deals, jobs and custom
objects, with a section on each of those record pages in the app and a member's My tasks.

- **The directory of a record's life** (`internal/recordref`) is the objects whose records have a life, each with its
  TypeID prefix and its owner. The API's composition (`cmd/harbinger/recordlife.go`) builds it from the owners'
  clients: customers', contacts', sales' and the field service's lookups, and `records`' for custom objects. Asking an
  owner is the readable check: until [permissions](permissions.md) add the record level, readable is "the
  workspace's, and not in the trash". There's no access copy yet: My tasks and a person's mentions read the service's
  own rows, then drop any on a record the check refuses.
- **Tags** are in `records`, as [tags, owners and statuses](#tags-owners-and-statuses) says.
- **Tasks** are the `tasks` service's: a title, a description, a status (`todo`, `doing`, `done`, `wont_do`), a due
  day or time, an assignee who must be a member, and an optional record. `POST /task-batches` assigns or closes up to
  100 at once, each answered alone. `GET /tasks?assignee=me&status=open` is My tasks, soonest due first. A task on a
  record the caller may not read is hidden, except from its assignee and its maker. It records `task.created`,
  `task.assigned`, `task.completed` and `task.reopened`, public, each with whom to tell. It isn't an object yet: no
  custom fields, views or board on it, and no reminders, recurrence or checklists.
- **Comments** are `activity`'s: append-only, an edit a new revision (its author's alone), a deletion leaving the
  comment in its thread with its body and revisions cleared, replies one level deep. A mention is a CommonMark link to
  `mention:user_…` or `mention:team_…`; one naming anyone not the workspace's is refused. `GET
/comments?mentions=me` lists the comments mentioning a person by name; a team's mention reaches no one yet.
- **The timeline** (`GET .../records/{recordId}/timeline-entries`) is a record's comments and the entries `activity`
  makes from the tasks service's events about it, newest first.

Not built yet: notes, followers, history and stages from `record.*` events, files, the access copy, entries from any
producer but `tasks`, and the notifications these events' recipients are for.

## The decisions

1. **Three core services, and two things in `records`.** `activity` keeps a record's history, its timeline, its
   comments, mentions and notes, and who follows it. `tasks` keeps tasks. `files` keeps files, their versions and what
   they're attached to, in the private bucket. Tags' definitions live in `records`; a record's tags, owner, team and
   status are fields on its own row, from `internal/fields`.
2. **Any object gets all of it by being an object.** An object registered in `objects`, an app's, a custom object or a
   third party's, has a timeline, comments, notes, tasks, files and tags on its records without its owner writing a
   line for them. The owner's only duties are the ones every object already has: record its change events, keep its
   entry in the directory, and answer [the readable check](#who-may-see-it), which its record-level policy already
   decides.
3. **What's attached to a record is seen by whoever may read the record.** A comment, a note, a file on it, an entry
   about it: readable exactly when the record is, with two exceptions said below (a task's assignee and maker, and a
   file on several records). The owner of the record decides; nothing here keeps a second answer.
4. **Tasks are an object; comments, notes, entries and files aren't.** A task is something a business wants fields,
   views, a board and a pipeline on, so it's `tasks.task`, declared by the `tasks` service as any coded service declares its objects, with everything an
   object gets. The others are a record's life itself.
5. **The producing service decides who hears of it; `notifications` only delivers.** `activity` and `tasks` know who
   follows a record and who's assigned, so each event that's worth telling someone carries its recipients, and
   [notifications](../product/universal-capabilities.md#notifications-to-members) applies each person's preferences.
6. **Events carry IDs, not text.** A comment's body, a note's and a file's name are read through their service's client
   by whoever must keep a copy (search), never carried in the log.

## How it fits together

![A person's browser calls the API through the app over HTTPS. The edge proves the caller and their membership and hands the request, in process, to one of the three services of a record's life: activity (the timeline, history, comments, notes and followers), tasks (tasks, a core object, with reminders and recurrence) and files (files, versions and attachments). Before it answers, activity asks the record's owner, an app's service or records, whether this caller may read the record. The owner records change events, which activity follows, and keeps its entry in records' directory, whose names, owners and teams the three services copy. Notifications and search follow the three services' events. The browser puts and gets a file's bytes in the private bucket directly, by a link that expires, which files signs.](diagrams/records-life.svg)

## A record, from outside

Every capability here hangs off a **record reference**: an object's key and a record's ID, as objects and fields
defines a reference. On the wire it's `{"object": "custom.project", "id": "rec_01kc5d0ksweqhgkcb9mqsmyq4v"}`; in a table,
`object_key text` and `record_id uuid`, the object's key and the bare UUID, as a reference is stored. A path addresses a record as the generic record
operations do: `/workspaces/{workspaceId}/objects/{objectId}/records/{recordId}`. What belongs to a record is
created and listed under it; once made, each thing has its own path in the workspace:

| On a record (create, list)                     | On its own (read, change, delete)                                   |
| ---------------------------------------------- | ------------------------------------------------------------------- |
| `.../records/{recordId}/timeline-entries`      | `/workspaces/{workspaceId}/timeline-entries/…`                      |
| `.../records/{recordId}/changes`               | (read only, on the record)                                          |
| `.../records/{recordId}/comments`, `.../notes` | `/workspaces/{workspaceId}/comments/{commentId}`, `/notes/{noteId}` |
| `.../records/{recordId}/tasks`                 | `/workspaces/{workspaceId}/tasks/{taskId}`                          |
| `.../records/{recordId}/attachments`           | `/workspaces/{workspaceId}/files/{fileId}`                          |
| `.../records/{recordId}/followers`             | (on the record)                                                     |

The operations belong to the service that keeps the thing, whatever service keeps the record: the API routes by
operation, so `.../records/{recordId}/comments` is `activity`'s on a deal as on a custom object. Every list is
paginated by cursor and takes the filter language, as every list does. Every create takes an `Idempotency-Key`.
Every change to something more than one person edits (a note, a task) takes `If-Match`.

### Who may see it

The [permissions design](permissions.md) decides who may read a record: its object's `read` permission at the caller's reach, and,
on an object with the record level, its owner, team and shares, enforced by a restrictive policy in the owner's
Postgres. This page asks that answer two ways, and never keeps one of its own:

- **The readable check.** Before anything on a record is read or written, the service asks the record's owner, through
  its client and as the caller, which of a set of records the caller may read: the owner selects them under its own
  policies, so the answer is exactly the record level's. One call per owner per page, in process as a rule. A record
  the caller may not read is 404, as another workspace's is, and its comments, tasks and files with it.
- **The access copy.** A list across records (my tasks, a person's mentions) can't ask record by record before it
  pages. So each of the three services keeps, in its own schema, a copy of what the record level reads for **the
  records it has something on**, and nothing else: the record's object, owner and team from `records`' directory, its
  shares from `record.shared` and `record.unshared`, its display name and whether it's in the trash, kept by
  `subject_version`. The copy is protected by the same policy `internal/access` puts on an owner's table
  (`protect_records`, comparing its `object_key` column as `records`' generic table does), so a list narrows in SQL
  exactly as the owner would. Then the page's records go through the readable check before it's answered, so a stale
  copy can only hide something for a second, never show it.

```sql
CREATE TABLE <schema>.record_refs (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object_key text NOT NULL,
  id uuid NOT NULL,                    -- the record's ID
  owner_id uuid,
  team_id uuid,
  display_name text NOT NULL,
  deleted_at timestamptz,
  subject_version bigint NOT NULL,
  CONSTRAINT record_refs_pkey PRIMARY KEY (tenant_id, object_key, id)
);
CREATE INDEX record_refs_tenant_id_owner_id_idx ON <schema>.record_refs (tenant_id, owner_id);
CREATE INDEX record_refs_tenant_id_team_id_idx ON <schema>.record_refs (tenant_id, team_id);
-- Its shares in <schema>.record_shares, as an owner keeps them. Row-level security enabled and forced: the tenant's
-- policy, and the record level's restrictive ones.
```

A row is added, from the directory through `records`' client, in the transaction that first attaches something to the
record; the subscriptions to the directory's and shares' events ignore records the service doesn't hold. So the copy
grows with what people attach, not with every record in the workspace.

**Restricted fields.** Whatever this page shows of a record's fields (a change's before and after, the fields an entry
shows) goes through `internal/fields`' projection for the caller, as the owner's own reads do: a field the caller may
not see is left out, never shown empty.

### What any object needs to do

| The owner of an object…                                   | So that                                                            |
| --------------------------------------------------------- | ------------------------------------------------------------------ |
| Registers it in `objects`, with the parts of its life on  | The app draws its record page's panels, and the operations take it |
| Records its change events through `internal/fields`       | `activity` keeps its history and timeline                          |
| Keeps its entry in `records`' directory                   | Names and the access copy are right                                |
| Answers the readable check                                | Nothing on a record is seen by someone who can't see the record    |
| Declares `tags`, `owner`, `team` and a `status` as fields | They're on its row, filterable, in its own transaction             |

An object's definition says which parts it takes: `timeline`, `comments`, `notes`, `tasks`, `files`, each on by
default, and the system fields it carries. A part that's off answers 404 on that object's records. Custom objects take
everything; an app turns off what makes no sense for its object (comments on a ledger line). A third party's object
gets the same, through the same definition: its records reach the life through the directory, as anyone's do.

## Timeline and activity

One stream per record of what happened to it and around it, from every app.

### History

Every change to a record, field by field, comes from its change event (`record.updated`, with each changed field's
before and after, which `internal/fields` writes). `activity` follows every producer's change events and keeps them:

```sql
CREATE TABLE activity.record_changes (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL,                    -- the event's ID: applying it twice changes nothing
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  subject_version bigint NOT NULL,
  kind text NOT NULL,                  -- created, updated, deleted, restored, merged, stage_changed
  actor jsonb NOT NULL,                -- the envelope's: user, app, installation, system, operator
  changes jsonb NOT NULL DEFAULT '[]', -- the event's changes, by path; a sensitive field's named without values
  occurred_at timestamptz NOT NULL,
  request_id text NOT NULL DEFAULT '',
  CONSTRAINT record_changes_pkey PRIMARY KEY (tenant_id, id)
);
CREATE INDEX record_changes_tenant_id_record_idx
  ON activity.record_changes (tenant_id, object_key, record_id, occurred_at DESC, id DESC);
```

`GET .../records/{recordId}/changes` lists them, newest first, each change projected for the caller. A sensitive
field's change is kept as "changed", by whom and when, without its values: the change event never carries them. Kept
as long as the record, then purged with it on `record.purged`; history past 90 days is metered as
[audit history](../product/pricing.md), so the meter reads it from here.

### Stages

From `record.stage_changed`, `activity` keeps each record's time in each stage:

```sql
CREATE TABLE activity.stage_periods (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  field_key text NOT NULL,             -- an object may have several status fields
  stage_key text NOT NULL,
  entered_at timestamptz NOT NULL,
  left_at timestamptz,                 -- null: it's there now
  CONSTRAINT stage_periods_pkey PRIMARY KEY (tenant_id, object_key, record_id, field_key, entered_at)
);
```

So a record page says "in Proposal for 12 days", and reports read time in stage without asking every owner.

### Entries

An **entry** is something that happened worth seeing on a record: a deal won, an email sent, a visit done, an invoice
paid, a form submitted, a call logged. Two ways in:

- **From an event.** A producer declares, beside an event type in its client package, that it's a timeline entry and
  how it reads, in `internal/timeline`'s registry, which the composition fills at start as it does events':

  ```go
  package timeline

  // Entry says how events of one type show on a timeline.
  type Entry struct {
      About   []string // which of the event's subjects it's on: "subject", "customer_id", "location_id"
      Summary string   // a message with placeholders from the payload: "{actor} won {subject} at {amount}"
      Show    []string // the payload's fields shown under it, rendered by their field types
      Icon    string   // one of the design system's icon names
  }

  func Register[T any](t events.Type[T], e Entry)
  ```

  `activity` subscribes to every registered type, and writes the entry in the subscription's transaction. Change events
  aren't entries: the timeline shows history beside them, grouped.

- **Posted.** `POST .../records/{recordId}/timeline-entries` with a type the caller's app registered and data against
  its schema: what an app on its own servers, or a connector syncing mail, writes. It's validated as an event's
  payload is, and becomes the same row.

```sql
CREATE TABLE activity.entries (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  event_id uuid,                       -- the event it came from; unique, so a replay adds nothing
  type text NOT NULL,
  version integer NOT NULL,
  actor jsonb NOT NULL,
  subject_object text NOT NULL,        -- the record it's mainly about
  subject_id uuid NOT NULL,
  data jsonb NOT NULL,                 -- only the fields Show names
  occurred_at timestamptz NOT NULL,
  CONSTRAINT entries_pkey PRIMARY KEY (id)
);
CREATE UNIQUE INDEX entries_tenant_id_event_id_key ON activity.entries (tenant_id, event_id) WHERE event_id IS NOT NULL;

CREATE TABLE activity.entry_records (  -- each record an entry is on
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  occurred_at timestamptz NOT NULL,
  entry_id uuid NOT NULL,
  CONSTRAINT entry_records_pkey PRIMARY KEY (tenant_id, object_key, record_id, occurred_at, entry_id)
);
```

**Fan-out is one level, at write.** An entry is on the records its event names in `About`: a visit's entry is on the
visit, the customer and the location. It's never copied to every contact of an organization. A record page that wants
what happened around it, too, asks with `include=related`: the timeline then reads the entries of the record's
references and associations, at most 50 of them, from the directory, in one keyset query. An organization with a
hundred thousand contacts costs the same as one with three.

**Who sees an entry.** On a record's timeline, an entry shows when the caller may read that record **and** the
entry's subject. The other records it names show as names where the caller may read them, and as "a record you can't
see" where not; its fields go through the caller's projection of the subject's object.

**Volume.** Tracked events (wave 6) are never an entry each: a type registered as tracked is summed per record per day
into one entry ("viewed pricing 3 times"). Until then, a type that records more than one entry a second for one record
is refused at registration's review, not discovered in production.

**The timeline read** merges three sources, newest first, by one keyset over `occurred_at` and ID: entries, history
(grouped: one actor's changes to one record within five minutes are one item), and comments and notes. Filters narrow
it by kind (`kind=comments,changes,entries`) and by entry type.

### Followers

Who hears of what happens on a record:

```sql
CREATE TABLE activity.followers (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  user_id uuid NOT NULL,
  reason text NOT NULL,                -- owner, participant (commented, mentioned), manual
  muted boolean NOT NULL DEFAULT false, -- unfollowed: never added again by participating
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT followers_pkey PRIMARY KEY (tenant_id, object_key, record_id, user_id)
);
```

A record's owner follows it (from the change event that sets `owner`), and so does anyone who comments on it or is
mentioned in it. Anyone may follow or unfollow a record they may read
(`PUT`/`DELETE .../records/{recordId}/followers/me`); unfollowing mutes, so commenting later doesn't follow again. A
member leaving the workspace stops following everything, from `workspace.member.removed`.

## Comments, mentions and notes

Both in `activity`, both on any record with the part on.

- A **comment** is a message in a thread on a record: a comment, or a reply to one (threads are one level deep).
  Short-lived conversation: its author edits it, and it says "edited".
- A **note** is a longer document on a record, with an optional title, that anyone who may edit the record may edit
  too, with `If-Match`, so two people never overwrite each other. Pinned notes show first.

Both bodies are the `rich_text` field type of `internal/fields`: CommonMark, raw HTML refused, validated and
normalized on write, rendered by the app and as plain text for search, email and the API.

```sql
CREATE TABLE activity.comments (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  thread_id uuid,                      -- the comment it replies to; null for the first of a thread
  author jsonb NOT NULL,               -- an actor: a member, an app, an agent; external accounts with the portal
  body text,                           -- rich_text; null once deleted
  audience text NOT NULL DEFAULT 'workspace', -- workspace, or portal once the portal ships
  edited_at timestamptz,
  deleted_at timestamptz,
  deleted_by jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT comments_pkey PRIMARY KEY (id),
  CONSTRAINT comments_audience_check CHECK (audience IN ('workspace', 'portal'))
);
CREATE INDEX comments_tenant_id_record_idx ON activity.comments (tenant_id, object_key, record_id, id);

CREATE TABLE activity.comment_revisions ( -- each edit's previous body, kept for the record's audit
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  comment_id uuid NOT NULL,
  body text NOT NULL,
  replaced_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT comment_revisions_pkey PRIMARY KEY (tenant_id, comment_id, replaced_at)
);

CREATE TABLE activity.mentions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  source_kind text NOT NULL,           -- comment, note
  source_id uuid NOT NULL,
  mentioned text NOT NULL,             -- 'user:<id>' or 'team:<id>'
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT mentions_pkey PRIMARY KEY (tenant_id, source_kind, source_id, mentioned)
);
CREATE INDEX mentions_tenant_id_mentioned_idx ON activity.mentions (tenant_id, mentioned, created_at DESC);
```

`activity.notes` has the same shape as a comment without `thread_id`, with `title`, `pinned` and a `version` its
`ETag` comes from, and `note_revisions` beside it. All five tables are tenant-owned, row-level security forced.

**Mentions.** A mention is a link in the body whose destination names a member or a team:
`[@Avery](mention:user_01kc…)`, `[@Support](mention:team_01kc…)`. The label is what was shown when it was written;
the app draws the member's or team's name as it is now. They're read out of the body on every write, and replace the comment's rows in `mentions`. Mentioning a member who may not read the record is
422, naming them, so nobody believes someone was told who wasn't; the composer warns before it's sent. Mentioning a
team tells those of its members who may read the record. A mention never grants access.

**Deleting.** The author deletes their own; `comments:moderate` (owners and admins, by default) deletes anyone's. A
deleted comment keeps its place in its thread as "deleted", with its body and revisions cleared in the same
transaction. The record's trash and purge take its comments and notes with it.

**The portal.** `audience` is there now, so nothing stored has to change when the portal ships (wave 2): a comment
shared to the portal says so in the app before it's sent, and external accounts with access to the record read those
and write their own. Until then, `portal` is refused.

| Operation                                                                                                     | What                                                           |
| ------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------- |
| `GET`, `POST .../records/{recordId}/comments`                                                                 | A record's threads, oldest first; start one                    |
| `POST /workspaces/{workspaceId}/comments/{commentId}/replies`                                                 | Reply in a thread                                              |
| `PATCH`, `DELETE /workspaces/{workspaceId}/comments/{commentId}`                                              | Edit (its author), delete                                      |
| `GET /workspaces/{workspaceId}/comments?mentions=me`                                                          | Where the caller or their teams were mentioned, across records |
| `GET`, `POST .../records/{recordId}/notes`; `GET`, `PATCH`, `DELETE /workspaces/{workspaceId}/notes/{noteId}` | Notes                                                          |
| `GET .../records/{recordId}/timeline-entries`                                                                 | The merged timeline                                            |
| `GET .../records/{recordId}/changes`                                                                          | History                                                        |

## Tasks

Work for a member or a team, due by a time, with reminders and a checklist, on a record or on none, made by hand,
recurring, or by a workflow. A new core service, `tasks`; the Tasks app is its pages.

**A task is an object**, `tasks.task`, declared in `tasks`' client package as any coded service declares its
objects, with the record level on. So it gets
custom fields, saved views (a list, a board by status, a calendar by due date), the filter language on its list,
search, history, comments and files of its own, and its change events, from the same places every object does. Its
own columns:

```sql
CREATE TABLE tasks.tasks (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  title text NOT NULL,
  description text,                    -- rich_text
  status text NOT NULL,                -- a status field: the task pipeline, its stages in categories
  object_key text,                     -- the record it's on; both null for none
  record_id uuid,
  owner_id uuid,                       -- its assignee, a member: the record level's owner
  team_id uuid,                        -- or a team, or both: the record level's team
  due_on date,                         -- due on a day: by its end, in the workspace's time zone
  due_at timestamptz,                  -- or by a time; never both
  recurrence jsonb,                    -- the recurrence field type: a rule, by schedule or after completion
  series_id uuid,                      -- the tasks one recurrence made
  completed_at timestamptz,
  completed_by jsonb,
  created_by jsonb NOT NULL,           -- an actor: a member, a workflow's run, an app
  custom_fields jsonb NOT NULL DEFAULT '{}',
  tags uuid[] NOT NULL DEFAULT '{}',
  version bigint NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,
  CONSTRAINT tasks_pkey PRIMARY KEY (id),
  CONSTRAINT tasks_due_check CHECK (due_on IS NULL OR due_at IS NULL),
  CONSTRAINT tasks_record_check CHECK ((object_key IS NULL) = (record_id IS NULL))
);
CREATE INDEX tasks_tenant_id_owner_id_idx ON tasks.tasks (tenant_id, owner_id, completed_at, due_at, due_on);
CREATE INDEX tasks_tenant_id_team_id_idx ON tasks.tasks (tenant_id, team_id);
CREATE INDEX tasks_tenant_id_record_idx ON tasks.tasks (tenant_id, object_key, record_id);

CREATE TABLE tasks.checklist_items (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  task_id uuid NOT NULL,
  position integer NOT NULL,
  text text NOT NULL,
  done_at timestamptz,
  done_by jsonb,
  CONSTRAINT checklist_items_pkey PRIMARY KEY (id)
);

CREATE TABLE tasks.reminders (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  task_id uuid NOT NULL,
  before interval,                     -- before it's due
  at timestamptz,                      -- or at a time; one of the two
  sent_at timestamptz,
  CONSTRAINT reminders_pkey PRIMARY KEY (id)
);
```

- **The pipeline.** Every workspace starts with one task pipeline, To do, Doing, Done and Won't do, in the categories
  not started, in progress, done and abandoned, which it may change as any object's. Done or abandoned sets
  `completed_at`; leaving them clears it.
- **Reminders and due times** are jobs (`internal/jobs`), each enqueued with its task's change at its time, keyed by
  the reminder, so changing the due time replaces it. When it runs it records `task.reminder_due`, or `task.overdue`
  at the due time for a task not completed, each with its recipients. A day-only due is due at the day's end in the
  workspace's time zone, and its reminders fire at 9:00 in each recipient's.
- **Recurrence.** One open task per series. Completing or abandoning it makes the next, in the same transaction: on a
  schedule, at the rule's next date after the last one's due (past dates skipped, never a pile of overdue copies); or
  after completion, so long after the day it was done. The checklist is copied unticked.
- **From workflows.** A workflow's "make a task" step calls `POST /workspaces/{workspaceId}/tasks` through the edge,
  as its principal, so the task says which workflow made it.

**Who sees a task.** A task has the permissions design's [record level](permissions.md#the-record-level): its assignee is
its `owner_id`, its team its `team_id`, and its maker gets a read share as it's made. Its permissions are the ones every
object gets, `tasks.tasks:read`, `:create`, `:edit`, `:delete`, `:assign` and `:share`; the built-in member role reads
every task and changes its own and its team's. On top of that, a task on a record is shown only to whoever may read
the record ([who may see it](#who-may-see-it)), or is its assignee, in its team, or its maker: the person doing the
work sees it even if the record is later closed to them, and sees the record's name only if they may read it.
Assigning a task on a record to someone who may not read the record is 422, as a mention is.

| Operation                                                                                                                | What                                                                                                       |
| ------------------------------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- |
| `GET`, `POST /workspaces/{workspaceId}/tasks`                                                                            | Every task the caller may see, by the filter language (`owner`, `team`, `due`, `status`, `record`); create |
| `GET`, `POST .../records/{recordId}/tasks`                                                                               | A record's tasks; create one on it                                                                         |
| `GET`, `PATCH`, `DELETE /workspaces/{workspaceId}/tasks/{taskId}`                                                        | One task, with `If-Match` on change                                                                        |
| `POST /workspaces/{workspaceId}/tasks/{taskId}/checklist-items`; `PATCH`, `DELETE .../checklist-items/{checklistItemId}` | The checklist                                                                                              |
| `PUT /workspaces/{workspaceId}/tasks/{taskId}/reminders`                                                                 | Its reminders, replaced as a set                                                                           |

## Files and attachments

Files attached to any record, with versions and previews, and photos from the field with when and where they were
taken. A core service, `files` ([`services/files`](../../services/files)), on
[`internal/storage`](../../internal/storage), in the private bucket
[Before real users](go-live.md#files-on-their-own-domain) plans.

**What runs today.** A record's files, on any object the catalog knows (a coded object declares itself there, as
Field service's jobs and Customers' customers do): upload and attach one by a presigned `PUT` of up to 64 MiB, then
complete it; `files` checks its size, its first bytes against its type and its SHA-256, then scans it or, with
`FILES_SCANNER=none`, says the scan was skipped. Attach to another record, detach (the last detach puts the file in
the trash), rename, delete, a changes feed with tombstones, and links that last 5 minutes, signed for the S3
endpoint. A sweep each hour deletes uploads never completed after a day, and purges the trash after 30 days. A
service keeps a file it made as a record through the client: **write-once**, never renamed, replaced, detached or put
in the trash, which triggers refuse whatever a query asks (a signed quote's copies, on the quote and its customer). The
app attaches files and photos (the phone's camera) on a job and a customer. Still to come: previews, multipart uploads
past 64 MiB, a file not attached yet (`POST .../files`), versions after the first, `file-links`, links on their own
domain, metering and the Free ceiling, the readable check (until permissions arrive, any member reads a workspace's
files), and the security log's entry for an infected file.

### The private bucket

- **Its own bucket**, apart from the avatars' public one: nothing in it is ever published, it has no public address,
  and nothing reads it but a link `files` signed. Its settings are the same five as the public bucket's under a
  `FILES_` prefix (`FILES_BUCKET_NAME` and the rest), failing closed outside `local` as storage's do; locally,
  `compose.yml`'s object store gains a second bucket.
- **Keys** are `<workspace>/<file>/<version>`, never a name a person chose. The database keeps the key, never an
  address.
- **Links on their own domain.** `files.harbingerusercontent.com` (`.dev` on staging) is attached to the private
  bucket, as `avatars.` is to the public one. A link is a presigned `GET` signed for that host, good for **5 minutes**,
  with the response's `Content-Type` set to the type the file was found to be and `Content-Disposition: attachment`,
  except for raster images and PDFs, which show `inline` so a preview can draw them. SVG, HTML and anything a browser
  might run are always downloads. No cookie of ours reaches that domain, and nothing on it runs on ours. If the
  provider won't honour a signature on an attached domain, `files.` is served by a small handler in the API's image
  that checks a signature of ours and streams from the bucket: the PR that builds it proves one or the other on
  staging.
- **`internal/storage` grows** `PresignGet` (a key, a time to live, the content type and disposition to answer with),
  multipart uploads (create, presign each part, list the parts uploaded, complete, abort), and `Copy`, for restoring
  a version.

### The data

```sql
CREATE TABLE files.files (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  name text NOT NULL,                  -- as people see it; renamed freely
  current_version_id uuid,             -- null until the first version is checked
  created_by jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  deleted_at timestamptz,              -- in the trash; purged 30 days later
  CONSTRAINT files_pkey PRIMARY KEY (id)
);

CREATE TABLE files.versions (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  id uuid NOT NULL DEFAULT uuidv7(),
  file_id uuid NOT NULL,
  number integer NOT NULL,
  key text NOT NULL,
  size bigint NOT NULL,
  content_type text NOT NULL,          -- as declared; then as found, from its first bytes
  sha256 bytea,
  state text NOT NULL DEFAULT 'uploading', -- uploading, checking, ready, rejected
  scan text NOT NULL DEFAULT 'pending',    -- pending, clean, infected, skipped
  preview_key text,
  captured_at timestamptz,             -- a photo's: from the phone, else from its metadata
  captured_at_point jsonb,             -- the geo point field type
  uploaded_by jsonb NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT versions_pkey PRIMARY KEY (id),
  CONSTRAINT versions_tenant_id_file_id_number_key UNIQUE (tenant_id, file_id, number)
);

CREATE TABLE files.attachments (
  tenant_id uuid NOT NULL DEFAULT current_setting('app.tenant_id')::uuid,
  file_id uuid NOT NULL,
  object_key text NOT NULL,
  record_id uuid NOT NULL,
  field_key text NOT NULL DEFAULT '',  -- '' for the record's files; a file field's key for that field
  attached_by jsonb NOT NULL,
  attached_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT attachments_pkey PRIMARY KEY (tenant_id, object_key, record_id, field_key, file_id)
);
CREATE INDEX attachments_tenant_id_file_id_idx ON files.attachments (tenant_id, file_id);
```

A **file field** on an object (`file`, a type `internal/fields` has) holds a file's ID on the owning row, as a
reference holds a record's; `files` keeps the attachment with that field's key, from the change event, so the file follows the record's
permissions and shows in its files.

### Uploading

As avatars are uploaded today: the bytes never pass through the API.

1. `POST .../records/{recordId}/attachments` (or `POST /workspaces/{workspaceId}/files`, for one not attached yet, or
   `.../files/{fileId}/versions`, for a new version) with the name, the declared type, the size and, optionally, its
   SHA-256. The answer is the file, its version `uploading`, and where to put it: one presigned `PUT` good for 15
   minutes for exactly that size and type, or, past 64 MB, a multipart upload, its parts presigned as they're asked
   for (`POST .../versions/{versionId}/parts`). Idempotent, with the links left out of what's kept.
2. The client puts the bytes. A phone on a bad network resumes: it asks which parts arrived
   (`GET .../versions/{versionId}/parts`) and puts the rest.
3. `POST .../versions/{versionId}/completions`. `files` checks what arrived (its size, its first bytes against its type),
   and the version becomes `checking`, with a job, in the same transaction, to scan it and make its preview. Uploads
   never completed are deleted, row and bytes, a day later.

**Limits.** A file up to 5 GB; the workspace's storage is metered ([below](#metering)). On Free, an upload that would
pass the ceiling is refused before its link is signed, with what's left, and nothing else stops.

### Checking, previews and links

- **Scanning.** The job sends the version to the install's scanner, a provider contract with one adapter for an
  open-source scanning daemon run beside the API. A version found infected is `rejected`: its bytes deleted, its
  uploader told, and the attempt kept in the security log. Outside `local`, `FILES_SCANNER` must be set; `none` is a
  setting an install chooses and every version it skips says `skipped`, so it's never silent.
- **Previews** are made for raster images, by Go's own decoders, after checking the dimensions first (at most 40
  megapixels), into a WebP of at most 1,024 pixels on its longest side, written without the original's metadata.
  PDFs' and documents' previews come with [text from files](../product/universal-capabilities.md#text-from-files), in a
  process of their own with limits on size and time, since parsing them is where untrusted files bite.
- **Photos from the field.** The phone sends when and where a photo was taken; failing that, the job reads them from
  the photo's metadata. They're kept as the version's fields, shown on the record, filterable, and never in the
  preview.
- **Links.** `GET /workspaces/{workspaceId}/files/{fileId}/link?variant=original|preview&version=` answers
  `{"url": …, "expires_at": …}`, `no-store`, for a version that's `ready` and not `infected`; and
  `POST /workspaces/{workspaceId}/file-links` signs up to 100 at once, for a page of thumbnails. A file list carries
  no links, so its `ETag` stays stable.

### Who sees a file

**A file is readable by whoever may read any record it's attached to.** Attaching a file to a second record is a
deliberate act by someone who may read it, so it shares it: a person's résumé attached to their submission is seen
by those who see the submission. Detaching takes that away. A file attached to nothing is its uploader's until it's
attached, and goes to the trash with its last attachment. Attaching needs read on the file and read on the record;
a file field needs edit on that field, as any field does.

Each version is the file's history: restoring an old one makes a new version, a copy of its bytes. Deleting a file
puts it, every version and every attachment, in the trash for 30 days, then a job deletes its bytes and rows; a legal
hold, when retention and legal hold arrive, stops the purge.

### Metering

File storage is an amount held: once a day, `files` records each workspace's bytes, every version and the trash
included, as one reading, the meter and the date its identifier ([billing](billing.md)). Previews aren't counted.

| Operation                                                                  | What                                    |
| -------------------------------------------------------------------------- | --------------------------------------- |
| `GET`, `POST .../records/{recordId}/attachments`                           | A record's files; upload and attach one |
| `PUT`, `DELETE .../records/{recordId}/attachments/{fileId}`                | Attach an existing file; detach         |
| `GET`, `PATCH`, `DELETE /workspaces/{workspaceId}/files/{fileId}`          | One file: rename, delete                |
| `GET`, `POST /workspaces/{workspaceId}/files/{fileId}/versions`            | Its versions; upload a new one          |
| `POST .../versions/{versionId}/completions`, `.../parts`                   | Finish, or continue, an upload          |
| `GET /workspaces/{workspaceId}/files/changes`                              | The changes feed, with tombstones       |
| `GET .../files/{fileId}/link`, `POST /workspaces/{workspaceId}/file-links` | Links that expire                       |

## Tags, owners and statuses

Owners and statuses are fields on the record's own row, so they're filtered, sorted and changed in the owner's
transaction like any field; tags are applied by reference, beside the record. This page fixes what a record's life
needs of them; objects and fields defines the fields.

- **Tags.** A workspace's tags are kept in `records` (`records.tags`: a name unique in the workspace regardless of
  case, a color from the design system's palette, a description, and archived or not), at
  `/workspaces/{workspaceId}/tags`, with a changes feed. A record's tags are rows of `records.record_tags` (the
  record's reference and the tag), applied with `PUT .../records/{recordId}/tags/{tagId}` and taken off with
  `DELETE`, on any object in the directory, after the readable check. So an object's owner keeps no tags column and
  writes nothing for them. A list filters by a tag through `GET /tags/{tagId}/records`, and a list's page reads its
  records' tags at once through `GET /objects/{objectId}/record-tags?record_id=…`. Applying an archived tag is
  refused; archiving keeps it where it's on. Deleting a tag takes it off every record in the same transaction.
- **Owner and team.** `owner` (a member) and `team` (a team) are system fields an object turns on. The permissions
  design's record level reads them. A change to either is a change like any other in history; `activity` makes the
  new owner a follower and records `record.assigned` with them as its recipient. Assignment rules (round robin, by
  territory, by load) are automation's steps, setting `owner` through the owner's operation.
- **Statuses.** A pipeline (stages, each in one of four categories, what a record needs to enter one, the moves
  allowed) is a definition in `objects`; the `status` field type enforces it in the owner's write and records
  `record.stage_changed`. `activity` keeps the time in each stage ([stages](#stages)), and the board view draws it.
  A stage that waits on an approval is a guard the status type asks before a move, which approvals fill later.

## Events

Each in its producer's client package, in the registry. The core nouns `comment`, `note`, `task`, `file`, `tag` and
`timeline` join the reserved ones (`record`, `object`, `workspace`…), so no app takes them as its key; so do the
services' own keys, `activity`, `tasks` and `files`. Every payload carries IDs and what a
follower needs to act, never a body, a note or a file's name.

| Type                                                | Producer   | Visibility | Scope              | Carries                                                        |
| --------------------------------------------------- | ---------- | ---------- | ------------------ | -------------------------------------------------------------- |
| `comment.created`, `.edited`, `.deleted`            | `activity` | Public     | `comments:read`    | The record, the thread, mentions, and `notify`: its recipients |
| `note.created`, `.updated`, `.deleted`              | `activity` | Public     | `comments:read`    | The record, mentions, `notify`                                 |
| `timeline.entry.posted`                             | `activity` | Public     | `timeline:read`    | The entry's type and records                                   |
| `record.assigned`                                   | `activity` | Internal   |                    | The record, the owner, `notify`                                |
| `task.assigned`, `.completed`, `.reopened`          | `tasks`    | Public     | `tasks.tasks:read` | The task, its record, `notify`                                 |
| `task.reminder_due`, `task.overdue`                 | `tasks`    | Internal   |                    | The task, `notify`                                             |
| `file.attached`, `.detached`, `.deleted`, `.purged` | `files`    | Public     | `files:read`       | The file, the record and field                                 |
| `file.version.ready`, `.rejected`                   | `files`    | Public     | `files:read`       | The file and version, its type and size                        |
| `tag.created`, `.updated`, `.deleted`, `.merged`    | `records`  | Public     | `tags:read`        | The tag; merged: into which                                    |

A task's own changes are `record.*` events of the object `tasks.task`, as every object's are. `notify` holds member IDs,
each already checked by the readable check when the event was recorded, the author never among them.

## Permissions

Three layers, each from [the permissions design](permissions.md), all of which must allow it:

1. **The token's scopes**, new in `internal/scope`: `timeline:read`, `comments:read`, `comments:write` (comments and
   notes), `files:read`, `files:write`, `tags:read`, `tags:write`; tasks take their object's, `tasks.tasks:read` and
   `:write`. An agent's MCP tools are
   these operations, so it's bounded the same way.
2. **The record.** Reading anything on a record needs read on the record; writing a comment, a note, a task or an
   attachment on it needs read too, as a conversation about a record shouldn't need the right to change it. Tags,
   owner, team, status and a file field are fields: they need edit on the record and the field.
3. **The permissions this page declares**, in each service's client package as [the permissions design](permissions.md#declaring-permissions)
   says, with what the built-in roles hold (tasks' are their object's, above):

| Permission          | What                                            | Owner | Admin | Member |
| ------------------- | ----------------------------------------------- | :---: | :---: | :----: |
| `comments:write`    | Comment and write notes on records one may read |   ✓   |   ✓   |   ✓    |
| `comments:moderate` | Delete anyone's comment or note                 |   ✓   |   ✓   |        |
| `files:write`       | Upload and attach files                         |   ✓   |   ✓   |   ✓    |
| `tags:write`        | Create tags, and apply them                     |   ✓   |   ✓   |   ✓    |
| `tags:manage`       | Rename, merge, archive and delete tags          |   ✓   |   ✓   |        |

Custom roles take or leave each, and an object may ask more (a permission of its own to attach files to it) through
its definition.

## Notifications

`notifications` is its own design, later in wave 0. What this page gives it: the events above with their `notify`, and
the notification types, registered by `activity` and `tasks` in the notifications registry, each on by default in the
product and by email unless said:

| Type                  | When                                      | By default        |
| --------------------- | ----------------------------------------- | ----------------- |
| `comment.mentioned`   | You, or a team you're in, were mentioned  | Product and email |
| `comment.on_followed` | A comment or reply on a record you follow | Product           |
| `record.assigned`     | You became a record's owner               | Product and email |
| `task.assigned`       | A task was assigned to you or your team   | Product and email |
| `task.reminder_due`   | A reminder on your task                   | Product and email |
| `task.overdue`        | Your task's due time passed               | Product           |
| `task.completed`      | A task you made was completed             | Off               |

Until notifications ship, the same lists are in the app from these services' own operations: the caller's mentions
(`comments?mentions=me`) and tasks (`tasks` filtered by assignee). Nothing is lost by the wait: the events are recorded
from the first PR.

## Search

Search is its own design; this page owes it what to index, all of it under the record it belongs to and with that
record's access (its object, owner, team and shares), so search filters by permission before ranking:

- **Comments and notes**, as passages of their record, their plain text read through `activity`'s client on
  `comment.*` and `note.*`, removed on deletion and purge.
- **Files**, by name and type under every record they're attached to, on `file.*`; their text, once text from files
  ships, by `file.text_extracted`.
- **Tasks** as records of the object `tasks.task`, as every object is.
- **Tags** as a record's field values, their names resolved from `records`.

Timeline entries and history aren't indexed: they're found on their record.

## In the app

Every object's record page is drawn from its schema, so every record gets this, first-party, custom or a third
party's, and nothing is drawn per app.

- **The header** shows the record's name, its status as a stage control (the moves allowed, and time in the stage),
  its owner and team as pickers, its tags as chips with a picker that can create one, and a follow toggle.
- **Activity**, the record's main tab: a composer for a comment, a note or a logged entry of a type an app registered,
  then the timeline, newest first, filtered by kind, with "include related" on records that have references. History
  shows as grouped lines ("Avery changed Amount and Close date"), expandable to before and after.
- **Tasks**, a panel: open tasks first, by due time; adding one inline, with assignee, due and checklist.
- **Files**, a panel: a grid of previews and a list, drag and drop to upload with progress and resume, versions, and
  each file's captured time and place.
- **The composer** is a rich-text editor of the design system, a wrapper of ours around what the editor gives, with
  `@` opening a picker of members and teams who can see the record. It's keyboard-first and accessible as everything
  is ([accessibility](accessibility.md)).
- **My work**, in the workspace's navigation: the caller's tasks (overdue, today, upcoming) and their mentions. The
  Tasks app is saved views over `tasks.task`: a list, a board by status, a calendar by due date.
- **Settings**: Tags in the workspace's settings, for owners and admins; pipelines in each object's settings, with
  objects and fields.

An agent does all of this through the same operations as MCP tools, and its entries say "via" its app.

## What it needs from the others

| From                                        | This needs                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| [Objects and fields](objects-and-fields.md) | Already there: the reference's wire form, `{objectId}` paths, `rich_text`, `file`, `member`, `team`, `status`, `geo_point` and `recurrence`, the `owner` and `team` system fields, `record.*` events with each change by path and sensitive values left out, `record.stage_changed`, the directory and the trash. Asked of it: a `tags` system field; the parts of a record's life in an object's definition; `rich_text` accepting `mention:` links; the directory's own events, carrying owner, team and display name. |
| [The event spine](events.md)                | Subscriptions to every producer's change events and registered types, backfill from `records`' directory, and `internal/timeline` registered as the composition registers event types.                                                                                                                                                                                                                                                                                                                                   |
| [Permissions](permissions.md)               | Already there: the record level's owner, team and shares, `record.shared` and `.unshared`, `protect_records`, the field projection, `access.AsSystem` for handlers, declaring permissions. Asked of it: the **readable check**, an internal operation every owner answers for a set of records as the caller, made by `internal/access` as sharing is; and `app.reach` set for every object, not only the service's own, in the three services' transactions, since their copies span objects.                           |
| The filter language                         | Every list here takes it; `has_any`, `has_all` and `has_none` on `tags`.                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| Search                                      | Passages indexed under a record, with the record's access.                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| Notifications                               | Its registry of types, and following events with `notify`.                                                                                                                                                                                                                                                                                                                                                                                                                                                               |

## Delivery plan

After objects and fields, the event spine's consumer side, permissions and the filter language. Each is one pull
request, with its tests against real Postgres, two workspaces in every one, and its part of the app.

1. `docs(engineering): design a record's life`: this page.
2. `feat(storage)`: the private bucket, `FILES_` settings, `PresignGet`, multipart and `Copy`, a second local bucket,
   and the `files.` domain proven on staging.
3. `feat(files)`: the `files` service: files, versions, attachments, uploads that resume, checking, scanning, raster
   previews, links, the trash, the storage reading, its events and scopes; the record page's files panel.
4. `feat(activity)`: the `activity` service: the access copy, history and stage periods from change events,
   `internal/timeline` and entries, posted entries, followers, the merged timeline; the record page's activity tab.
5. `feat(activity)`: comments, replies, mentions and notes, their revisions and events; the composer.
6. `feat(tasks)`: the `tasks` service and the `tasks.task` object: checklists, reminders and due times as jobs, recurrence,
   its record policy and events; the tasks panel, My work and the Tasks app's views.
7. `feat(records)`: tags (the list, the system field, archiving, merging and deleting); owner and team on record
   pages, with `record.assigned`; Tags in settings.
8. `test(records-life)`: one object of a first-party shape and one custom object, each taking every part, end to end
   through the edge, with a member who may not read one of the records.

## Decided, and when to revisit

| Question                                     | Decision                                                                                              | Revisit when                                                                         |
| -------------------------------------------- | ----------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| Which service keeps what?                    | `activity` the timeline, history, comments, notes and followers; `tasks`; `files`; tags in `records`. | One of them carries load the others don't, and splits.                               |
| Is a task an object?                         | Yes, `tasks.task`, a coded service's object. Comments, notes, entries and files aren't.               | Workspaces need fields and views on files (document types, expiry): then `file` too. |
| Who may see what's on a record?              | Whoever may read the record, decided by its owner each time; a copy only narrows lists.               | The readable check shows in pages' latency.                                          |
| A file on two records?                       | Readable through any of them: attaching shares it.                                                    | A business needs a file seen on one record and not another: then copy on attach.     |
| A task's visibility?                         | Whoever may read its record, and its own record level: assignee, team, and the maker's share.         | Assignees seeing tasks on records they've lost access to is a leak someone reports.  |
| Mentioning someone who can't see the record? | Refused, naming them; a team's mention reaches those who can.                                         | People want to mention to ask for access: then a request for access, not a mention.  |
| Timeline fan-out?                            | One level, at write, from the event's subjects; related records at read, 50 at most.                  | People need more than 50 related records' activity on one page.                      |
| Who decides who's told?                      | The producing service, in `notify`; notifications applies preferences.                                | Recipients depend on something only notifications knows.                             |
| What events carry                            | IDs, never bodies or file names.                                                                      | A follower's reads of text cost more than the log would.                             |
| Tags on the row?                             | Yes: a system field, filtered in the owner's query; the list in `records`.                            | A workspace's tags need permissions of their own per tag.                            |
| Link lifetime                                | 5 minutes; images and PDFs inline, everything else a download, on the files domain.                   | Long media need longer, or a player asks for ranges past it.                         |
| Scanning                                     | Required outside `local`; `none` is an explicit setting, and each skipped version says so.            | A scanner as a hosted provider is cheaper than running one.                          |
| Previews                                     | Raster images by Go's decoders now; documents with text from files, in a process of their own.        | Documents' previews are asked for before text from files.                            |
| Comments' edits and deletions                | Edits kept as revisions; a deletion leaves "deleted" and clears the body.                             | A retention policy needs revisions gone sooner.                                      |
