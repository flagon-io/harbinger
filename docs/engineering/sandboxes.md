---
title: Sandboxes
description: >-
  How a workspace gets a sandbox: a workspace of its own, copied from production's configuration and optionally its
  data, anonymized; changes promoted back as reviewed sets of definitions; kept apart by Postgres; billed to its
  production workspace.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: nothing here is built yet. It's [sandboxes](../product/universal-capabilities.md#sandboxes) from
Universal capabilities, built in wave 5, and possible only because
[configuration is versioned data](../product/universal-capabilities.md#configuration-is-versioned-data). It keeps what
was decided there: a sandbox can be refreshed from production, and Harbinger Cloud's releases reach a preview channel
first, new behavior opt-in with stated notice. Every rule in [AGENTS.md](../../AGENTS.md) applies; this page says what a
sandbox is, what goes into it and what comes back out, and why.

It's designed now, years before it's built, because what it needs has to be true of everything stored from the first
definition on: definitions that export and import as a set, versions a change can be compared against, and a flag on
every field that holds personal data.

## The decisions

1. **A sandbox is a workspace,** a tenant of its own, linked to the production workspace it came from. Postgres keeps
   it apart exactly as it keeps any two workspaces apart; no rule is new ([isolation](#isolation)).
2. **It starts as a copy of production's configuration,** every service's definitions at their published versions,
   through the same export and import a configured app uses ([copying configuration](#copying-configuration)).
3. **Data is optional, and personal data is never copied as it is.** A sandbox takes none, a sample, or all of
   production's records; every field marked sensitive is replaced by a consistent fake, and free text and files stay
   behind unless a field is marked safe to copy ([copying data](#copying-data)).
4. **Nothing in a sandbox reaches the outside world by default.** No secret is copied; messages go only to the
   sandbox's members and a list of test addresses, the rest caught where members can read them; webhooks, connectors
   and payments start off ([what never leaves](#what-never-leaves-a-sandbox)).
5. **Changes go back as a change set,** a reviewed list of definition changes, each against the version it was made
   from, applied in production by someone allowed to change configuration there. A conflict is shown, never
   overwritten ([promoting](#promoting-changes)).
6. **Promotion is undone by promotion:** a change set's reverse, back to the versions before it, since every version is
   kept ([undoing a promotion](#undoing-a-promotion)).
7. **A sandbox bills to its production workspace,** its usage counted in the same month, against the same allowance,
   cap and spend cap. Free has one sandbox, pay as you go five; sandboxes are a capacity, never a feature held back
   ([billing and limits](#billing-and-limits)).

## What it waits on

| From                            | What this design needs                                                                                                                                                                                                                                                                                                           |
| ------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Objects and fields              | Configuration as versioned data, with every definition exportable and importable as a set, by key, with its version; the `sensitive` flag on every field and a type's own way to make a fake value (in `internal/fields`); references declared on fields, so a copy can re-point them; a "safe to copy" flag beside `sensitive`. |
| Permissions, filters and search | Roles and permission sets as definitions that travel in a change set; the permission to change configuration and to promote; the filter language, to choose a sample.                                                                                                                                                            |
| Workflows and notifications     | Workflows as definitions, pinned to versions, so a promoted workflow's runs already under way finish on the version they started; approvals, for a change set that needs one.                                                                                                                                                    |
| Time, place and money           | Nothing beyond the field types: money, dates and addresses each make their own fakes.                                                                                                                                                                                                                                            |
| The event spine                 | Change events for definitions (`definition.published`), so a sandbox can tell when production moved under it; tenants' `workspace.deleted`, which a sandbox follows when its production is deleted.                                                                                                                              |
| Compliance                      | The sandbox registered as a store in privacy requests and retention, even though it holds no personal data as it is, so a request reaches it and confirms; legal hold on production never copied into a sandbox.                                                                                                                 |

Where one of those designs settles something differently, this page changes to match it.

## What a sandbox is

A sandbox is a workspace with a **parent**: the production workspace it was made from. It has its own ID, its own
slug (production's, with a suffix the owner picks, `acme-testing`), its own members, its own records, and its own
portal at its own host, marked as a sandbox and never indexed. The app shows a sandbox with a band across the top in
a color no workspace's brand can take, naming it and its production, so nobody mistakes one for the other.

- **Who's in it.** Production's owners and admins may open every sandbox of it; anyone else is added to a sandbox from
  among production's members, with a role there. People who aren't production's members can't join: a sandbox isn't a
  way to bring someone into a workspace's configuration unseen.
- **What it can't do.** A sandbox can't have sandboxes, can't be the parent of anything, can't be published to the
  marketplace, and can't become a production workspace. When its production workspace is deleted, it's deleted with it.
- **Single-workspace installs** may have sandboxes too: they're tenants, not the install's one workspace, and the app
  lists them under it.

A **developer workspace**, for building an app against, isn't a sandbox: it's an ordinary workspace with no parent,
started from a bundle's sample data, and anyone can make one.

## Isolation

A sandbox is apart from its production by everything that keeps two workspaces apart
([tenancy](architecture.md#tenancy)): its own `tenant_id`, row-level security forced on every table, the edge making
it the tenant only through the caller's membership of it. Nothing reads across the two but the copy and the promotion,
which are jobs ([below](#how-copies-and-promotions-run)) that read one workspace and write the other through each
service's own operations, each in its own `database.InTenant`, never a query that sees both.

The link to production is one column on the sandbox's workspace in tenants, `parent_id`, and a row in
`tenants.sandboxes` with its baseline. It grants nothing: being a member of production doesn't make anyone a member
of a sandbox except production's owners and admins, as above.

## Copying configuration

Every service that keeps definitions answers two internal operations, a contract every definition owner keeps, as
every object's owner keeps bulk upsert and paged export:

- **Export:** every definition it keeps for a workspace, each with its key and published version, in the format a
  configured app's package uses (`manifest_version` 2, [installable apps](apps.md#installable-apps)).
- **Import:** a set in that format, applied in one transaction in the service, as new versions.

Making a sandbox exports production's set from every service and imports it into the sandbox, in the order
definitions depend on each other: objects and fields first, then pipelines, roles, views, templates, forms and
workflows. The set exported is the sandbox's **baseline**: for each definition, the production version it began
from. Apps installed in production are installed in the sandbox: first-party apps at the binary's version, as always;
third-party apps listed, but installed only when someone in the sandbox accepts them, since an install grants an
outside server access and that's never copied.

## Copying data

Whoever makes or refreshes a sandbox picks one:

| Choice     | What's copied                                                                                                      |
| ---------- | ------------------------------------------------------------------------------------------------------------------ |
| **None**   | Configuration only. The default.                                                                                   |
| **Sample** | Up to a number of records per object (1,000 by default), chosen by a filter or at random, and what they reference. |
| **All**    | Every record, where the sandbox's limits allow ([billing and limits](#billing-and-limits)).                        |

A sample follows references outward from the records it picks, so a sampled invoice brings its customer and its
lines, and every reference in the sandbox points at something there. A reference that would reach past the sample's
limit is cleared, and counted in the copy's report.

### Anonymized, always

Personal data never reaches a sandbox as it is. Every record is copied through its fields' types:

- **Fields marked sensitive** are replaced by a fake of the same type and shape: a name from a list, an email at a
  domain reserved for examples (`example.com`), a phone number from ranges set aside for fiction, a street address
  dropped to its city and region, a date of birth moved by a random number of days. The fake is **consistent**: a keyed
  hash of the value, with a key made for the copy and thrown away after it, chooses it, so the same address becomes the
  same fake everywhere it appears, duplicates stay duplicates, and nothing maps back.
- **Long text, rich text and files** stay behind, unless a field is marked safe to copy: notes and attachments are
  where personal data hides without a flag.
- **Restricted fields** are copied only as fakes, whatever their sensitive flag says.
- **External IDs** are cleared, so a sandbox's connector can never update the other system's real records.
- **IDs are new.** Each copied record gets a new ID, and every reference is re-pointed through a map the copy keeps
  for its run and then throws away. A sandbox's IDs never match production's, so nothing can mistake one for the other.
- **The security log, history and the timeline** aren't copied: a sandbox's history starts at its copy.

There's no option to copy personal data as it is. A sandbox with real personal data would need everything production
has (retention, legal hold, every privacy request reaching it, the same people allowed to see it), and would be a
second production nobody watches. A workspace that needs to test against real data does it in production, with
permissions.

### How copies and promotions run

A copy is a job in tenants' queue ([background jobs](architecture.md#background-jobs)), which calls each service's
export and import through its client, a page at a time, paced to the database, resumable after a restart from the
last page it finished. Its report lists, per object, what was copied, faked, cleared and left behind. A sandbox being
copied is read-only until the copy finishes.

### Refreshing

A sandbox can be refreshed from production, its configuration and data replaced by a new copy and its baseline moved
to production's versions now. Changes in the sandbox that haven't been promoted are kept first as a change set, so
refreshing never quietly throws work away, and can be applied again on the new baseline.

## What never leaves a sandbox

A sandbox is where people try things, so what it does mustn't reach anyone who isn't trying them:

- **No secret is copied.** Webhook signing secrets, single sign-on connections, a workspace's credentials to other
  systems, payment provider keys, verified domains, the issuer's keys: a sandbox has none until someone sets them up
  in it, with credentials meant for testing.
- **Messages are caught.** `messaging` sends from a sandbox only to its members' own addresses and a list of test
  addresses its admins keep; everything else is caught, kept a week, and readable by the sandbox's members, so a
  workflow's emails can be checked without being sent. Every message is marked as from a sandbox.
- **Webhooks, connectors and payments start off.** Endpoints are copied disabled; turning one on asks to confirm it
  isn't a production address. Payments run only on a provider's test keys.
- **Signing is marked.** Envelopes from a sandbox carry a mark on every page saying they aren't binding, go only to
  the addresses messages may, and aren't metered.
- **No sending as the workspace.** A sandbox can't use production's verified domains or sending domains.

## Promoting changes

### The change set

A **change set** is a list of definition changes, each naming its definition by key, the production version it was
made from (its base), and what changes: added, changed (to the content of the sandbox's version) or archived.
`tenants` works it out from the sandbox's definitions against its baseline, and a member can pick which changes go
into it, with what each depends on brought along (a view can't go without the field it shows).

A change set is also a file: exported in the configured-app package format, it can be kept beside a business's own
code, reviewed as a diff, and applied to another workspace whose versions match its bases, so a chain (one sandbox
to try, another to test, then production) works with the same file.

### Reviewing it

A change set is proposed in production, never applied from the sandbox: the sandbox has no right to change production.
Someone with the permission to change configuration in production reviews it there, change by change, with what each
one does to the definitions it touches, and applies it. Where a workspace's policy asks for it, applying waits on an
approval, through approvals, and on a fresh second factor (step-up).

### Applying it

Applying runs as a job, as the person who applied it, in the same dependency order the copy uses. Each service's import
checks every change's base against production's current version first:

- **The same:** applied, as a new version of the definition.
- **Different:** a **conflict.** Production changed the definition since the sandbox's baseline, and the change set
  stops before applying anything to that service, listing every conflict with both versions. It's resolved in the
  sandbox (refreshed, or changed again on top of production's version), never by overwriting production.

Each service applies its part in one transaction, so a service's definitions are never half changed. Across services,
the job records each step it finished, so a failure resumes where it stopped and the change set shows which services
have it. Changes that need data to move with them (a new required field needs a default, an archived field's values
stay as they are) follow the rule every definition change follows: expand, then contract, never a change that breaks
records already stored.

Runs already under way (a workflow halfway through) finish on the version they started; new runs take the new one.

### Undoing a promotion

Every version is kept, so a change set's reverse is another change set: each definition back to the version it had
before. It's proposed and applied the same way, and it conflicts, as any change set does, with whatever changed
production since.

## Releases and the preview channel

Harbinger Cloud ships one binary to every workspace. New behavior that changes what an existing workspace sees or
does ships switched off behind a flag named for it, with a date it's announced and a date the old behavior ends,
stated in the release notes. A sandbox can join the **preview channel**, which turns on every such flag early, so a
business can try a release's changes against its own configuration before they reach production. Production turns
each on when its owners choose, and on the stated date otherwise, never sooner; that date is never less than the
notice the release promised. A self-hosted install has the same flags and sets them itself.

## Billing and limits

A sandbox is billed to its production workspace:

- **One month, one bill.** Its usage is recorded in billing's ledger under the sandbox, and counted in production's
  month, against production's allowance, cap and spend cap ([the usage ledger](billing.md#the-usage-ledger)). Owners
  see it per sandbox. A sandbox never gets an allowance of its own, so sandboxes can't multiply the free allowance.
- **What it moves:** records and file storage, as any workspace does (a full copy counts its records); API requests
  made with tokens; automation runs; AI. Caught messages and marked envelopes aren't sent, so they aren't metered.
- **How many:** Free has one sandbox, configuration and a sample only; pay as you go has five, any copy, and more on
  request. That's capacity, as members and rate limits are, and it's in the plans' table on the pricing page when it
  ships ([where the plans differ](../product/pricing.md#where-the-plans-differ)).
- **Members:** a sandbox's members are production's, and never count again against Free's three.
- **Idle sandboxes:** a sandbox nobody has opened for 90 days is paused (read-only, its jobs stopped), and its owners
  are told; one paused for another 90 days is deleted, after its unpromoted changes are kept as a change set file on
  production.
- **At Free's ceiling,** production's pause applies to its sandboxes too: they share the month.

## The tables

| Table                       | Kept                                                                                                  |
| --------------------------- | ----------------------------------------------------------------------------------------------------- |
| `tenants.workspaces`        | Gains `parent_id`, null for every workspace that isn't a sandbox.                                     |
| `tenants.sandboxes`         | Each sandbox: its baseline (definition keys and versions), its data choice, when it was last copied.  |
| `tenants.change_sets`       | Each change set: its changes and their bases, its state, who proposed and applied it, each step done. |
| `tenants.sandbox_copies`    | Each copy's progress and its report.                                                                  |
| `messaging.caught_messages` | Messages a sandbox didn't send, kept a week.                                                          |

`tenants.change_sets` is tenant-owned by the production workspace it's applied to; the others by the sandbox.

## Proof

Every test against real Postgres, through the pooler in transaction mode, with a production workspace, its sandbox
and a second, unrelated workspace.

| Test                     | Shows                                                                                                                                        |
| ------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------- |
| Isolation                | A sandbox's member can't read production, nor production's member the sandbox (owners and admins aside), nor either the unrelated workspace. |
| A copy is faithful       | Every definition in production is in the sandbox at its version; every reference in a sample points at a record in the sandbox.              |
| Nothing personal crosses | After a full copy, no value of a sensitive field, long text or file from production is anywhere in the sandbox's schemas.                    |
| Fakes are consistent     | The same value in production maps to the same fake across records and objects, and two copies use unrelated fakes.                           |
| Nothing leaves           | A workflow in a sandbox emailing an outside address is caught; a copied webhook doesn't fire; no secret exists in the sandbox's tables.      |
| Promotion                | A change set applies exactly its changes; one whose base production has since changed stops before that service, naming the conflict.        |
| Resuming                 | A copy or a promotion killed at any step resumes and finishes with the same result as one that wasn't.                                       |
| Undo                     | A change set's reverse returns every definition to its version before.                                                                       |
| Billing                  | A sandbox's usage appears in production's month, against production's allowance, and a sandbox can't be given one of its own.                |

## Delivery plan

Each is one pull request, with its tests. What's needed early ships with the definitions it concerns, years ahead of
the sandboxes themselves: the export and import contract with the first definitions in wave 0, as configured apps need
it in wave 1; the safe-to-copy flag and each type's fake with `internal/fields`.

1. `docs(engineering): design sandboxes`: this page.
2. `feat(fields)`: each type's fake and the safe-to-copy flag, with the first field types.
3. `feat(definitions)`: the export and import contract every definition owner keeps, with the first definitions.
4. `feat(tenants)`: sandboxes: `parent_id`, making one from configuration, membership from production, the app's band.
5. `feat(messaging)`: sandboxes' sending rules and caught messages; webhooks, connectors and payments off in sandboxes.
6. `feat(tenants)`: copying data: samples and full copies, anonymized, with the copy's report; refreshing.
7. `feat(tenants)`: change sets: working them out, proposing, reviewing, applying with conflicts, undoing, and as files.
8. `feat(tenants)`: billing sandboxes to production, their limits by plan, and pausing idle ones.
9. `feat(server)`: release flags and the preview channel.

## Decided, and when to revisit

| Question                   | Decision                                                                                 | Revisit when                                                                                       |
| -------------------------- | ---------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| What a sandbox is          | A workspace with a parent, apart by Postgres like any other.                             | A business needs a sandbox in another region or database than production.                          |
| Personal data in a sandbox | Never as it is: sensitive fields faked consistently, free text and files left behind.    | Businesses needing real data to test, with a way to give the sandbox all of production's controls. |
| Who may join a sandbox     | Production's members only.                                                               | Outside builders needing a sandbox of a workspace they're not in: then a developer workspace.      |
| How changes go back        | A change set against base versions, reviewed and applied in production, conflicts shown. | Never cheaply: overwriting production is what a sandbox exists to avoid.                           |
| Secrets in a sandbox       | None copied.                                                                             | Never.                                                                                             |
| Messages from a sandbox    | Only to members and test addresses; the rest caught.                                     | Testing that needs real delivery to outsiders: then a list a production admin approves.            |
| Who pays                   | Production: one month, one allowance, one cap.                                           | Sandboxes' cost measurably outgrowing what their usage meters cover.                               |
| How many                   | One on Free, five on pay as you go, more on request.                                     | Workspaces regularly asking for more.                                                              |
| New behavior from releases | Behind flags, on in the preview channel first, in production by choice or a stated date. | Never cheaply: it's the promise to businesses that test before they change.                        |

## What we follow

From the playbook, read on 2026-12-10: test environments drift from production unless they're made from it again, so
a sandbox is refreshed, never patched by hand; test environments get their own credentials, never production's; and
parity comes from running the same build and the same configuration, with the data's differences deliberate.
