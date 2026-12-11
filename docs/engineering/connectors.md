---
title: Connectors and sync
description:
  How a workspace and its members connect accounts at other systems, how a connection's tokens are kept, how calendar
  sync reads and writes both ways without loops, and how it's proven without a real account.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

A connector links a workspace, or one of its members, to an account at another system. The connectors service
(`services/connectors`) holds every connection, speaks each provider's protocol, and runs the syncs. Calendar is a
core capability, not an app's: any app (Scheduling first) asks it when a member is busy, and puts entries on their
calendar, through its client (`services/connectors/client`), never its tables.

## The registry

Connectors are a registry defined in the binary (`catalog.go`). Each entry declares, as data:

- the provider it speaks to;
- its **category**, what a business keeps the system for (calendars, contacts, payments, corporate cards and spend,
  banking, accounting, payroll and HR, messaging and calls, email and marketing, e-signature, files and storage, maps,
  developer tools, support, commerce, tax), which the pages group connectors by;
- its **capabilities**, what Harbinger does over its connections (`calendar`, `contacts`);
- the **owners** it supports, whose its connections may be (`member`, `workspace`, or both);
- the scopes it asks the provider for, and what it asks for in words, each with why.

Its Test follows from its capabilities: the steps every connection has, then each capability's own. The API lists the
registry (`GET .../connectors`) and the app's pages render from it, with nothing written for one connector. Another
provider is a `Provider` (one file speaking its protocol) and its entries. Another capability (mail, a scheduling-link
service, a code host) is its constant, what it does over a connection, and its Test's steps. Connecting one that
supports both owners names whose it's to be (`owner` on the connection request). Connectors are first-party apps in
all but the marketplace: when it lists them, an entry becomes an app's manifest and a connection gains the
installation it belongs to, added beside what's here.

| Owner       | Whose                                     | Where it's managed                                            | Today                                   |
| ----------- | ----------------------------------------- | ------------------------------------------------------------- | --------------------------------------- |
| `member`    | a member's own, linked in one workspace   | your settings, **Connected accounts** (a section a workspace) | Google Calendar, Microsoft 365 calendar |
| `workspace` | the workspace's, by its owners and admins | workspace settings, **Integrations**                          | Google Contacts, Microsoft 365 contacts |

The test connectors (Test calendar, Test contacts) are listed as their real kinds, labeled Test.

**A member's accounts are theirs alone.** A member links an account in each workspace on its own, so each workspace can
use a different account or calendar. Only they link, test, sync and remove it, and nobody else sees it, the
workspace's owners and admins included: they see the workspace's integrations, and their own accounts. A calendar is a
member's alone, since busy times are a person's. **Leaving a workspace removes the accounts linked there**: each is
asked about at its sync, every few minutes, through tenants' client (`auth.Workspaces`), and once its member is no
longer one it's forgotten and its grant revoked, as if they'd removed it.

A connector whose provider's OAuth app the install lacks is still listed, with `available: false` and `unavailable`
saying why ("Not set up on this Harbinger yet"), what its operator does, and the names of the settings that make it
available, never their values. The app shows that beside a disabled Link or Connect, the AI reads the same answer, and
asking to connect it anyway is a 422 saying the same. It fails closed for that feature, never for the install: the API
starts without any provider's app ([Connectors](/get-started/self-hosting/connectors)).

**Planned connectors** (`planned.go`) are the systems a business keeps beside Harbinger that it will connect to, listed
in their categories before they're built: payment processors, corporate card and bank feeds, accounting and payroll
systems, messaging, e-signature, file storage, hosted map tiles, code hosts and issue trackers, support desks,
storefronts and tax. Each is the workspace's, with provider `none`, `planned: true` and `available: false`, its
reason "Coming soon": the Integrations page shows it with a disabled Connect, and connecting it is a 422. Building one
gives it a provider, capabilities and what it asks for, and moves it out of the planned list. Integrations name the
systems they connect to; that's the one place the product names other products.

## A connection

A connection (`connectors.connections`) is the account it acts for (its ID at the provider and its address), the
scopes granted, its tokens, sealed, and how it stands: `health` is `working`, `failing` (its last error, in our words,
says why), `reconnect` (the provider no longer takes its access) or `disconnected` (a tombstone). It keeps when it last
worked, when it last synced, its last Test step by step, and its recent activity: its newest 50 entries from 30 days,
each what it did, how it ended, in a sentence, and how long it took. Nothing a provider sent is ever kept or shown: every
reason is ours (`reasonOf`).

### Connecting

OAuth 2.0 with PKCE (S256), the same for every provider:

1. The app asks for a connection request (`POST .../connection-requests`): the API makes a state (the workspace's ID,
   a dot, then random), a PKCE verifier (sealed), and a binding the browser keeps in a cookie scoped to the callback.
   Only hashes of the state and the binding are stored. It answers the provider's authorization URL.
2. The provider sends the person back to the app's `/connections/callback`, which posts the state, the code and the
   binding to `POST .../connection-callbacks`. The request is spent once, by the person who started it, in the browser
   that did, within 10 minutes.
3. The code is exchanged, the account read, and the scopes checked. The connection is made, or renewed if it's the
   same account (connecting again after `reconnect`), and its first sync is queued.

### Tokens

Access and refresh tokens are sealed with the install's keys ([Secrets at rest](secrets.md)), bound to the workspace,
the connection and their purpose, and re-sealed weekly under the current key, and by `harbinger reseal`. Access is
refreshed two minutes before it expires, under a row lock, so two machines never refresh at once. A refresh the
provider refuses (`invalid_grant`) marks the connection `reconnect`. Microsoft is asked for the granted scopes again on
a refresh, as its platform requires.

### Disconnecting

`DELETE` with `If-Match` tombstones the connection, forgets its tokens and busy times, stops its sync, and then revokes
the grant where the provider can (Google can; Microsoft can't revoke one app's grant, so the app asks the person to
remove it from their account). A test connection and a real one are separate connections: removing either leaves the
other.

## The offline API

Every record a client keeps a copy of follows [offline-ready writes](architecture.md#offline-ready-writes), so a
client works offline and catches up:

- **IDs the client chooses**: a calendar entry is `PUT` at a TypeID the client made, and repeating it is the same
  entry; a connection request may name the connection's ID.
- **Idempotency keys** on every write (`Idempotency-Key`), answered again, never done twice.
- **Versions**: every record has a `version`, bumped on each change, and its `ETag` is that version (`"3"`); a write
  with `If-Match` naming it is refused with 412 when it's moved.
- **Tombstones**: deleting sets `deleted_at`; the row stays, without its secrets, for the feed.
- **Changes feeds**: `.../connections/changes`, `.../busy-times/changes` and `.../calendar-entries/changes` answer every
  change after a cursor, oldest first, tombstones included, as a list whose `Link` names where to ask next, an empty
  page meaning caught up. A row's `changed_xid` is the transaction that last changed
  it (`pg_current_xact_id()`, stamped by a trigger), and the feed reads only below the oldest transaction still running
  (`pg_snapshot_xmin`), so a change committed late is never skipped behind the cursor.

## The sync engine

`services/connectors/syncengine` is the contract every sync is written against, ours and later third parties':

- **Cursors.** Each stream reads the other side's changes since its cursor: Google's sync token, Graph's delta link.
  A cursor the provider no longer takes (410 Gone) means reading the whole window again, then removing what wasn't
  seen. Ours are read the same way, from the changes feeds.
- **Links.** A link pairs one of our records with one of theirs on a connection's stream, with the version each side
  had when we last wrote it, and a digest of the fields as we wrote them.
- **Field mapping.** A calendar entry maps to an event's title, description, place and times. The digest is over the
  title, place and times as instants, so a provider rewriting a description or a time's format is no change.
- **The conflict rule**, per stream. Calendar entries are Harbinger's record (a booking), so ours wins: an event we
  wrote that someone changed is written back, and one they deleted is written again. Busy times are theirs, read only.
- **Loop prevention.** A change at the version we wrote, or with the fields we wrote, is our own write coming back:
  skipped. Events we write also carry a private marker naming the entry, so they're never read back as busy.

### Calendar sync

Each calendar connection is read every five minutes, and at once when connected or asked (`POST .../syncs`, the
assistant's "sync my calendar"): its main calendar's events from a day ago to 120 days ahead, incrementally after the
first read. An event that isn't free, declined or cancelled is a busy time for its member. Where the provider can tell
us a calendar changed, it's read then too, within seconds ([notifications](#notifications)).

An entry put on a member's calendar is written to each calendar they've connected, when it changes, and taken off a
calendar it no longer belongs on. A provider asking to slow down (429 or 503 with `Retry-After`) is waited for, as
long as it said; anything else failing is tried again with backoff, and said in the connection's activity.

### Notifications

A calendar connection asks its provider to notify the API whenever the calendar changes: a Google Calendar watch
channel on the main calendar's events, or a Microsoft Graph subscription to the member's events. Each is sent to
`POST /connection-notifications/{connectionId}` on the API's public address (`PUBLIC_URL`), which queues the
connection's sync, as `POST .../syncs` does; several notifications at once queue one.

- **Proven by a token, not a credential.** The address is public, for the provider to call. Each channel is made with
  a random token, which the provider sends with every notification (Google's `X-Goog-Channel-Token`, Graph's
  `clientState`); only its hash is kept. A notification whose channel ID and token aren't the connection's is 404,
  as is one for a connection that isn't there. Finding the connection's workspace takes a policy of its own: a
  transaction naming the connection (`app.notified_connection`) sees that one row and nothing else.
- **Microsoft's validation.** Before Graph makes a subscription it posts a `validationToken` to the address, which is
  sent back as plain text. Graph names it in camelCase, so the operation reads it itself rather than declaring it.
- **Renewed before it ends.** Google keeps a channel up to a week; Graph a subscription a little under three days.
  Each sync makes sure its connection has a channel ending more than a day out: a new one is made, then the old one
  ended. Disconnecting ends it.
- **Only faster, never needed.** Providers only send to HTTPS, so an API without an HTTPS `PUBLIC_URL` (local
  development) makes no channels. A channel the provider won't make is logged and left. Either way, every calendar is
  still read every five minutes. A connection says which in `notified_until`: when its channel ends, or null.

### Contacts import

One-shot, previewed first: `dry_run` reads the account's contacts, maps them to Contacts' fields, and answers how many
it would import, how many it skips and why, and the first 25, keeping none of them. The import hands them to Contacts
through its client (`ContactsImporter`), which matches people it already has by address. Where Contacts isn't
available, only the preview runs.

## Every connection can be tested

The Test action (`POST .../tests`) runs what the connection does, with its own access, step by step: the server has the
provider's app; the access works (refreshing it if it must); it's the account connected; it was granted what the
connector needs; reading works; and, for a calendar, writing works. Each step passes, fails with a plain reason and
what to fix, or is skipped once an earlier one failed. Its summary is a sentence the assistant can read aloud.

## Proving it without a real account

- **Contract tests** (`contract_test.go`) run every request our providers make through a recording transport and check
  it against the providers' published specs, pinned by date in `testdata/specs`: Google's Calendar and People
  discovery documents, and an extract of Microsoft Graph's OpenAPI description (the paths and schemas we use, trimmed
  by `microsoft-graph-trim.awk`). Every path, query parameter, body field and field we read must be in the spec.
  Sample answers shaped like the providers' documented examples go through our parsers.
- **The fake provider** (`services/connectors/fake`) speaks both protocols from one account store: OAuth with PKCE,
  codes spent once and bound to their challenge, refresh and revocation; sync tokens and delta links that answer 410
  after a reset; cancelled and `@removed` events; notification channels that only take HTTPS addresses, a Graph
  subscription made only once its address sends the validation token back, and notifications sent as each provider
  sends them; and injected 429s with `Retry-After` and 5xx. The integration tests
  run the whole cycle against it over HTTP, for each protocol, on real Postgres with two workspaces.
- **The test provider** is the same fake, in process, for people: `CONNECTORS_TEST_PROVIDERS`, on locally, on staging
  by its config, and refused in production.

What only a real account confirms: the providers' consent screens and verification, a real account's data (shared
calendars, recurring series, time zones beyond the samples), and their rate limits.
