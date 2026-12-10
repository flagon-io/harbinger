---
title: Notifications
description: >-
  How a workspace's members hear what they need to: types every service and app registers, an inbox in the product with
  read state delivered as it happens, email at once or in digests, push later, each person's choices by category and
  workspace, mentions, and security mail nobody can turn off.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: what's built today is [identity's account mail](#what-there-is-today); the rest isn't yet. It's
[notifications to members](../product/universal-capabilities.md#notifications-to-members) from the foundation's wave.
Every rule in [AGENTS.md](../../AGENTS.md) applies; this page says how a notification is made, delivered and chosen,
and why.

A **notification** tells one member of a workspace about something: a mention, an assignment, an approval waiting on
them, a run that failed. It's always about a **subject** (a record, a request, a run), for a **reason** (mentioned,
assigned, asked to approve, following it), of a registered **type** in a **category** people choose by. It reaches them
on **channels**: the inbox in the product always, and email and push as they choose. Notifications are for members;
messages to anyone outside a workspace are [messaging's](../product/universal-capabilities.md#messaging-channels), past
the contact gate.

## What there is today

[`services/identity/notifications.go`](../../services/identity/notifications.go) is **account mail**: what Harbinger
sends a person about their account, for any service, through identity's `POST /messages`, since only identity knows a
person's addresses ([how services talk](architecture.md#how-services-talk-to-each-other)).

- **Two categories**: `security` (sign-in codes, changes to how they sign in, apps given access, and, to a workspace's
  owners, its tokens, recovery codes and verified domains), **required**, always sent to the address it's about or their
  primary; and `invitations`, on until they turn it off.
- **Where it goes**: a default address for notifications, one of their proven addresses or their primary, and a route
  per workspace to another of them (`identity.notification_settings`, `identity.notification_routes`).
- **Whether**: a preference per category and channel, email the one channel (`identity.notification_preferences`).
- **Never metered.** Account email is free on every plan and counts against nothing
  ([the free allowance](../product/pricing.md#the-free-allowance)).

All of it stays. This design adds what a workspace sends its members, beside it.

## The decisions

1. **A new service, `notifications`,** owns the types' registry, the inbox, read state, the person's choices for
   workspace notifications, digests and devices. Identity keeps addresses, routes and account mail.
2. **Account mail stays identity's**, and the security category stays required: no setting, route or workspace stops it,
   and it never passes through `notifications`, so nothing a workspace or app does can quiet it. It's never metered.
3. **Every notification is in the inbox.** The inbox is the record of what a person was told; email and push are
   copies, by choice. A person who turns every email off still misses nothing.
4. **The inbox is a workspace's.** Each workspace has its own, in its own pages, tenant-owned; nothing of one workspace
   shows in another's. A person's choices, which span their workspaces, live in account settings
   ([the settings](#choices)).
5. **Types are registered**, as event types are: by the core and by apps, namespaced, each with its category, its
   default channels, its template and the subject it's about. A notification of an unregistered type is refused.
6. **The producer decides who; `notifications` delivers.** The service a notification comes from knows who follows,
   owns, is assigned or was mentioned, and names them, each already through the subject's
   [readable check](records-life.md#who-may-see-it). `notifications` applies each person's choices, as
   [a record's life](records-life.md#the-decisions) has it. Recipients named by team or role (a workflow's, an app's)
   pass the same check before anything is written.
7. **A notification names its subject, never its content.** Its title is the type's words over the subject's display
   name and the actor's; a comment's body, a field's value or a file's name is read when the person opens the subject,
   through its owner, so nothing shows that they can't read now.
8. **Email is coalesced and skipped when read.** A notification's email waits a short window, joins others about the
   same subject, and isn't sent if the person read it in the product meanwhile.
9. **Notification email is metered**, one `email` per email sent, a digest included. At the Free ceiling it pauses and
   the inbox carries on.
10. **Real time is the event spine**, followed in memory by each API machine and pushed to the browser over server-sent
    events, with polling as the floor.

## Types and categories

```go
package notificationsclient

// Type is a kind of notification, declared once in its producer's client package and registered at start.
type Type struct {
    Name        string   // <namespace>.<name>: automation.approval_requested, crm.deal_assigned
    Category    string   // what people choose by: approvals, mentions, assignments, automation, or an app's own
    Subject     string   // what it's about: an object's key, or approval, workflow_run
    Channels    Channels // on by default: InApp always; Email, Push
    Urgent      bool     // may break through quiet hours, when the person allows it
    Template    string   // its title, over the subject's and actor's names, per locale (internal/template)
    Description string
}
```

- **The core's categories**, and the types in them, with the defaults their producers register:

  | Category                    | Types                                                                                                              | By default          |
  | --------------------------- | ------------------------------------------------------------------------------------------------------------------ | ------------------- |
  | Mentions                    | `comment.mentioned` ([a record's life](records-life.md#notifications))                                             | The inbox and email |
  | Assignments                 | `record.assigned`, `task.assigned`                                                                                 | The inbox and email |
  | Tasks                       | `task.reminder_due` (the inbox and email), `task.overdue` (the inbox), `task.completed` (off)                      | As each says        |
  | Comments on what you follow | `comment.on_followed`                                                                                              | The inbox           |
  | Approvals                   | `automation.approval_requested`, `_reminder`, `_decided`, `_stale` ([approvals](approvals.md#notifying-approvers)) | As each says        |
  | Automation                  | `automation.run_failed`, `automation.reminder` and a workflow's own notices ([workflows](workflows.md#steps))      | The inbox and email |
  | The workspace               | For owners and admins: billing, apps and members, where it isn't account mail                                      | The inbox and email |

- **An app's** are its own (`crm.deals`), listed under the app in the settings, so a person can quiet one app without
  touching the rest.
- **Registered at start**, by the composition, from each service's client package; an installed app's in its manifest
  (`notification_types`, `manifest_version` 2), checked like its events. A name outside its namespace, a category no
  one declared, or a template that doesn't render with the type's sample stops the process from starting, or the
  manifest from publishing.
- **None is required.** Required belongs to account mail alone; a workspace's notification can always be turned off by
  email, and an app can never declare one that can't.

## Sending one

A service notifies through its client, as a side effect of the change that causes it, enqueued in the change's own
transaction ([the outbox](events.md#the-outbox)), so it's sent exactly when the change commits:

```go
notificationsclient.Notify(ctx, tx, notificationsclient.Notification{
    Type:       ApprovalRequested,
    Subject:    notificationsclient.Subject{Object: "approval", ID: req.ID},
    Recipients: approvers, // members, each through the subject's readable check
    Reason:     notificationsclient.ReasonApprover,
    Actor:      actor,
    Key:        "approval/" + req.ID.String() + "/step/1",
})
```

- **Recipients** are members, each already through the readable check of the subject's owner, never an address. A
  workflow or an app may name teams and roles instead; `notifications` resolves those to members through tenants'
  client, and asks the subject's owner which of them may read it, before anything is written.
- **The key** makes it once: a second with the same key is the same notification.
- **The actor isn't notified** of their own action.
- **A workflow's `notify` step** calls the same operation, its type one the workflow's role may use
  ([steps](workflows.md#steps)). **An installed app** calls `POST /workspaces/{workspaceId}/notifications` with an
  installation token holding `notifications:write`, for its own types alone, rate limited per installation.
- **Following events**: an event whose payload carries `notify`, as `activity`'s and `tasks`' do
  ([events](records-life.md#events)), is a notification already: `notifications` follows those producers and delivers
  each to the members it names, so they never call `Notify` for it ([mentions](#mentions)).

What happens to one, in `notifications`, as a job:

1. **Resolve**: teams and roles to members, through the readable check; then without the actor and the members who've
   left.
2. **Render**: each recipient's title, in their locale, from the type's template over the subject's display name, from
   `records`' directory, and the actor's name.
3. **Inbox**: write each recipient's notification and update their thread ([the inbox](#the-inbox)), recording
   `notification.created` for real time.
4. **Channels**: for each recipient's choice of email and push, a delivery, due after the coalescing window or at their
   next digest.

## The inbox

Notifications gather into **threads**, one per recipient and subject: the inbox lists threads, newest activity first,
each with its latest notification, every reason it reached them, and a count of what's new. So ten comments on one
record are one line, not ten.

| State  | Means                                                                             |
| ------ | --------------------------------------------------------------------------------- |
| Unseen | Arrived since the person last opened the inbox: what the badge counts.            |
| Unread | Not opened. Opening the subject from anywhere marks its thread read.              |
| Done   | Cleared from the inbox; a new notification on the subject brings the thread back. |
| Saved  | Kept at hand, apart from done, until unsaved.                                     |

- **Filters**: unread, by reason (mentioned, assigned, approver, following), by category, by app, saved, done.
- **Following is `activity`'s** ([followers](records-life.md#followers)): who follows a record is in its events'
  `notify`. A thread offers Follow and Unfollow, which call `activity`'s operation; unfollowing stops comments on what
  they followed, a mention or an assignment aside.
- **Kept 90 days** after a thread's last activity; saved threads until unsaved. A notification names its subject and
  actor, so it's erased with either.
- **Removed with access.** A member who leaves loses the workspace's inbox, from `workspace.member.removed`. A subject
  they can no longer read shows in their inbox as "no longer available", never with its name, and opening it is 404 as
  the subject is: the inbox asks the readable check for each page of threads it shows.
- **Across workspaces**: the workspace switcher shows each workspace's unread count, from
  `GET /users/me/notification-counts`, numbers alone, so a person knows where to look without anything of one
  workspace showing in another.

### Real time

- **Each API machine follows** `notifications`' log volatilely, from the head, for `notification.created` and
  `notification.read` ([volatile following](events.md#the-transport)): one long poll a machine.
- **The browser listens** with server-sent events, `GET /workspaces/{workspaceId}/notification-stream`, on the
  person's session. Each event is a thread's ID and the new counts, never its text, which the page then reads through
  the API as it always would, permissions and all.
- **Dropped is fine.** The stream says only that something changed, so a reconnect (with `Last-Event-ID`) reads the
  counts again and nothing is lost; with no stream at all, the page polls the counts every 60 seconds.
- **Bounded**: a stream lasts at most an hour, then reconnects, and a person has at most five open at once, so a
  machine's connections stay countable and a deploy drains them.

## Email

- **One at a time, coalesced.** A notification's email waits 2 minutes (an urgent one, none), joined by any others
  about the same subject for the same person, and goes as one email. Read in the product meanwhile: not sent.
- **Digests.** A person may take a category by digest instead: daily or weekly, at a time they pick in their zone. The
  digest gathers what's unread from those categories, per workspace, as one email; nothing unread, no email.
- **Quiet hours.** A person may set hours when no email or push reaches them; what's held goes at the hours' end, as a
  digest when there's more than one. An urgent type breaks through only for people who allow it.
- **Sent by identity.** `notifications` asks identity's `POST /messages` with the new category `workspace`, meaning
  `notifications` has already decided whether; identity decides only where (the person's route for that workspace,
  their default, their primary), and sends. An address never reaches `notifications`.
- **Each email says why** it was sent and links to the choice that stops it, and carries `List-Unsubscribe` and
  one-click unsubscribe (RFC 8058) for its category, as every email a person can turn off should.
- **Rendered** with `internal/template` in the person's locale, through the same layout as account mail, with the
  workspace's name and brand.

### Metering

Each notification email sent (one at a time, coalesced, or a digest) is one `email` event, its identifier the delivery's
ID, recorded through billing's client by the outbox side effect that sends it, so it's counted once whatever retries
([the usage ledger](billing.md#the-usage-ledger)). Account mail never is. At the Free ceiling, notification email
pauses: the inbox goes on, and the owners are told once, by account mail, which isn't metered. Email not sent at the
ceiling isn't sent later: what it said is in the inbox.

## Push, later

Push comes with [the app shell for phones](../product/universal-capabilities.md#in-the-field-and-offline), in wave 2:

- **Devices** are a person's: registered by the app on a phone, with the platform's token, removed on sign-out, when
  the platform says it's gone, and with every session when a person is signed out everywhere.
- **Through a provider contract**, as messaging's channels are, [swappable both ways](../product/universal-capabilities.md#replace-or-integrate):
  the platforms' own push services first.
- **What a push shows** is a person's choice: the title, or only that there's something new, the default on a locked
  screen. The body is never in it; opening it reads the notification through the API.
- **Not metered**, as the inbox isn't; revisited if a provider charges by the message.

## Choices

A person's choices for workspace notifications are in **account settings**, beside their account mail, since they
reach across their workspaces; a workspace's pages link there and never hold them:

- **By category and channel**: for each category (and each app's), in the inbox (always on, shown so), by email (at
  once, by digest, or off) and by push (on or off).
- **By workspace**: the same choices, set for one workspace over their defaults, so someone can hear everything from
  one workspace and only mentions from another.
- **Quiet hours, digest time and zone**, their own.
- **Where email goes** stays identity's: their default address and each workspace's route, as today.

`notifications.preferences` holds a row only where a person has chosen, by category, channel and workspace (none for
their defaults), so a new category starts as its type says. It's the person's, not a workspace's: under row-level
security by `app.user_id`, as identity's choices are, and deleted with them on `user.deleted`.

A workspace's owners can't change a member's choices, and can't force email on: they may set the workspace's defaults
for new members, by category, which each member then changes as they like.

## Mentions

Mentions are `activity`'s ([comments, mentions and notes](records-life.md#comments-mentions-and-notes)): it reads them
out of a comment's or note's body by ID, refuses (422) a member who may not read the record, resolves a team to those
of its members who may, makes each one a follower, and names them in `comment.created`'s `notify`. `notifications`
delivers them as `comment.mentioned`, reason `mention`, in the mentions category, on in the inbox and by email by
default. Nothing about a mention is decided twice.

## The tables

| Table                | Holds                                                                              | Tenancy                    |
| -------------------- | ---------------------------------------------------------------------------------- | -------------------------- |
| `notifications`      | Each recipient's notification: type, subject, reason, actor, rendered title.       | Tenant-owned, by recipient |
| `threads`            | Each recipient's thread per subject: latest, reasons, unseen, unread, done, saved. | Tenant-owned               |
| `deliveries`         | Each email and push: due, sent, skipped (read, off, paused), its message ID.       | Tenant-owned               |
| `preferences`        | A person's choices by category, channel and workspace.                             | The person's               |
| `settings`           | A person's quiet hours, digest time, zone and what push shows.                     | The person's               |
| `devices`            | A person's phones, for push.                                                       | The person's               |
| `workspace_defaults` | A workspace's defaults for new members.                                            | Tenant-owned               |

Tenant-owned tables have `tenant_id` leading their indexes, and a second policy reads `app.user_id`, so a member reads
only their own notifications even inside their workspace. Jobs: `notifications.fan_out`, `notifications.deliver`,
`notifications.digest` (periodic, per person and workspace with a digest), and the retention sweep.

## The API

| Operation                                                         | Does                                                                 |
| ----------------------------------------------------------------- | -------------------------------------------------------------------- |
| `GET /workspaces/{workspaceId}/notification-threads`              | The inbox: threads, filtered, newest first.                          |
| `PATCH /workspaces/{workspaceId}/notification-threads/{threadId}` | Read, unread, done, saved.                                           |
| `POST /workspaces/{workspaceId}/notification-threads/read-all`    | Marks every thread read, or those a filter matches.                  |
| `GET /workspaces/{workspaceId}/notification-stream`               | Server-sent events: what changed, never what it says.                |
| `POST /workspaces/{workspaceId}/notifications`                    | An app or a workflow notifies members of one of its types.           |
| `GET /users/me/notification-counts`                               | Unread counts, by workspace.                                         |
| `GET`, `PATCH /users/me/notification-preferences`                 | Choices by category, channel and workspace; quiet hours and digests. |
| `GET /notification-types`                                         | Every registered type and category, for the settings and the docs.   |

IDs are TypeIDs: `notification` and `notifthread`. Every operation is documented and, where a token may call it, an MCP
tool, so an agent can work through a person's inbox as they could.

## What we need from the other designs

| From                               | What                                                                                                                 |
| ---------------------------------- | -------------------------------------------------------------------------------------------------------------------- |
| Identity                           | A `workspace` category on `POST /messages` that decides only where; a person's locale and time zone; `user.deleted`. |
| Tenants                            | Teams and roles resolved to members; `workspace.member.removed`; the workspace's brand for email.                    |
| Permissions                        | The readable check, asked of a subject's owner, for recipients a workflow or an app names by team or role.           |
| [A record's life](records-life.md) | Events carrying `notify`, already checked; the types it registers; following and unfollowing through `activity`.     |
| The event spine                    | `notifications` as a producer, followed volatilely by the API's machines; the events it maps to notifications.       |
| Objects and fields                 | A subject's display name and link, from the directory.                                                               |
| Templates                          | `internal/template`, rendering per locale with a sample for checking at start.                                       |
| Billing                            | `Record` for `email`; the workspace's ceiling state.                                                                 |
| Apps                               | `manifest_version` 2's `notification_types`; the `notifications:write` scope.                                        |
| Workflows, approvals               | The `notify` step; the approvals types ([approvals](approvals.md#notifying-approvers)).                              |

## Proof

Against real Postgres through the pooler, two workspaces in each:

| Test         | Shows                                                                                                                                         |
| ------------ | --------------------------------------------------------------------------------------------------------------------------------------------- |
| Once         | A notification sent twice with one key, or its event replayed, arrives once.                                                                  |
| Who may see  | A team a workflow names reaches only the members who may read the subject; a subject someone can no longer read shows as no longer available. |
| Isolation    | One workspace's notifications never show in another's inbox, stream or counts beyond its number.                                              |
| Account mail | Security mail goes whatever the person chose, unmetered; no workspace notification can be made required.                                      |
| Coalescing   | Three comments in a minute are one email; read in the product first, none.                                                                    |
| The ceiling  | At the Free ceiling, email pauses and the inbox doesn't.                                                                                      |
| Real time    | A notification reaches an open stream within a second; a dropped stream loses nothing.                                                        |
| Leaving      | A member removed loses the workspace's inbox at once.                                                                                         |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design notifications`: this page.
2. `feat(notifications)`: the service, the types' registry, `Notify` as a side effect, the inbox, threads and read
   state, its API; the core's types for approvals and automation.
3. `feat(identity)`: the `workspace` category on `POST /messages`; locale and zone on a person.
4. `feat(notifications)`: email, coalesced, skipped when read, metered; choices by category, channel and workspace;
   quiet hours and digests.
5. `feat(notifications)`: real time: the API's volatile following and the stream.
6. `feat(app)`: the inbox, the badge and counts in the switcher, the choices in account settings.
7. `feat(notifications)`: delivering `activity`'s and `tasks`' events by their `notify`: mentions, assignments,
   comments on what people follow, and tasks' reminders.
8. `feat(apps)`: apps' notification types and `POST .../notifications`.
9. `feat(notifications)`: push, with the app shell for phones.

## Decided, and when to revisit

| Question                         | Decision                                                                                | Revisit when                                                                           |
| -------------------------------- | --------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| Who decides who's told?          | The producer, through the readable check; `notifications` applies choices and delivers. | A type needs recipients no producer knows: then a rule of its own, in `notifications`. |
| Who owns account mail?           | Identity, as today; required security mail never passes `notifications`.                | Never cheaply: it's what keeps security mail out of anyone else's reach.               |
| One inbox, or one per workspace? | One per workspace; counts alone across them.                                            | People ask for one place across workspaces: then a view of counts and links.           |
| Is the inbox optional?           | No: every notification is in it.                                                        | Never.                                                                                 |
| Email at once?                   | After 2 minutes, coalesced, skipped when read.                                          | People find it late, or still too much.                                                |
| Real time?                       | Server-sent events of what changed; polling under it.                                   | The app needs two-way real time for something else: then one transport.                |
| Metered?                         | Notification email, one per email; not the inbox, not push.                             | A push provider charges by the message.                                                |
| Kept?                            | 90 days after a thread's last activity.                                                 | People lose what they needed.                                                          |
