---
title: Workflows and automation
description: >-
  How a workspace automates its work: triggers from events and schedules, conditions in the shared filter language,
  steps that act through the owners' operations, apps' actions, URLs and AI, durable runs on internal/jobs, and the
  builder people make them in.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design, built in part: [what's built](#whats-built) says which part. It's [triggers and workflows](../product/universal-capabilities.md#triggers-and-workflows)
from the foundation's wave, built on [the event spine](events.md) and [background jobs](architecture.md#background-jobs).
Every rule in [AGENTS.md](../../AGENTS.md) applies; this page says how a workspace's automation runs, and why.

A **workflow** is a trigger, an optional condition, and steps. A **run** is one firing of it: the trigger's event or
moment, the version of the workflow it started on, and each step's input, output and outcome. Journeys, at the scale of
every person in an audience, are workflows on the same engine, drawn on a canvas instead of a list.

## The decisions

1. **One service, `workflows`,** owns workflows' drafts, runs, schedules and [approvals](approvals.md). It's a
   service like any other: its own schema, its tables tenant-owned under forced row-level security, other services
   reached only through their clients.
2. **Definitions are configuration data**: a draft people edit, and versions published from it as definitions of kind
   `workflow` in `objects`' configuration revisions, immutable, which runs pin. Nothing in a definition is code
   ([versions](#versions-and-definitions)).
3. **Triggers come from the event spine and from time.** `workflows` follows every producer's log as any follower
   does, and starts runs in the transaction that advances its cursor; schedules and dates are jobs
   ([triggers](#triggers)).
4. **Conditions are the shared filter language**, evaluated in Go against the event and the record's state after the
   change, and values are the shared expression language: no grammar of the workflow's own ([conditions](#conditions-and-values)).
5. **An action is a tool.** A step that acts calls an operation through the edge, as the workflow, exactly as an MCP tool
   call does: the same operations, schemas, scopes, permissions and tenancy, the owner's checks included. An installed
   app's tool is an action too ([steps](#steps)).
6. **A workflow is a principal of its own,** with the role its publisher gave it, never more than the publisher's own;
   what it changes is recorded as the workflow, in the run ([who a workflow is](#who-a-workflow-is)).
7. **Runs are durable rows; steps are jobs.** A run's state is in Postgres, each step is a job on `internal/jobs`, a wait
   is a row and a timer, and nothing about a run lives in a process's memory ([runs](#runs)).
8. **Every step is at least once, and changes things once**: each call carries the step's own idempotency key, kept
   across its retries, and retries end inside the day an idempotency key is remembered ([retries](#retries-and-idempotency)).
9. **Concurrency is the entitlements'**: a workspace runs as many steps at once as `automations_at_once` allows, a
   waiting run holds nothing, and each workspace's backlog waits in its own queue, so one workspace never starves another
   ([concurrency](#concurrency-and-fairness)).
10. **A run is metered once, when it starts**: the `runs` meter, its identifier the run's ID. At the Free ceiling, runs
    are held, never dropped ([metering](#metering)).
11. **Every message to anyone outside goes through `messaging`**, past compliance's contact gate. A workflow has no
    other way to send one ([messages](#messages-and-the-contact-gate)).

What they cost: every trigger is evaluated in `workflows`'s subscription, so a workspace with many workflows on a busy
object spends that time there; a step is a job and a few rows, where an in-memory engine would spend none; and a
workflow's actions go through the edge, where a direct call would skip it. Each is the price of the guarantee: a run
survives any machine stopping, and does nothing a person in its place couldn't.

## A run's path

![An event from any producer reaches workflows by its subscription, a long poll after its cursor. The subscription matches the event against the workspace's triggers and conditions, and against runs waiting for it, and in one transaction writes the run, pinned to its version, an outbox row recording its usage, and a job for its first step, with the cursor. The step runner takes the job when the workspace has a slot free under its entitlements, and runs the step: an operation through the edge as the workflow, an app's action by a signed POST, a URL through the guarded fetcher, an AI step on the ai service, or a message through messaging, past the contact gate. Each step's input, output and outcome go to the run's history.](diagrams/workflows.svg)

## Versions and definitions

A workflow's definition is JSON, against a schema `workflows` versions (`schema_version`):

```json
{
  "schema_version": 1,
  "trigger": {
    "kind": "record",
    "object": "crm.deal",
    "on": ["updated"],
    "condition": { "and": [{ "field": "stage", "op": "changed_to", "value": "won" }] }
  },
  "steps": [
    {
      "key": "kickoff",
      "action": "create-task",
      "input": {
        "title": { "template": "Kick off {{ trigger.record.name }}" },
        "assignee_id": { "expr": "trigger.record.owner_id" },
        "subject": { "expr": "trigger.subject" },
        "due_on": { "expr": "today() + duration('P2D')" }
      }
    },
    { "key": "settle", "wait": { "for": "P2D" } },
    {
      "key": "still-open",
      "branch": {
        "if": { "and": [{ "field": "steps.kickoff.output.status", "op": "neq", "value": "done" }] },
        "then": [
          {
            "key": "nudge",
            "notify": { "members": [{ "expr": "trigger.record.owner_id" }], "type": "workflows.reminder" }
          }
        ]
      }
    }
  ],
  "on_error": "notify_owner"
}
```

- **A draft, then versions.** Each workflow has one draft, `workflows`'s, edited freely and saved as people work.
  Publishing checks the draft and writes it as a definition of kind `workflow` in a
  [configuration revision](objects-and-fields.md#configuration-is-versioned-data), the workspace's one store of
  versioned configuration: its version is numbered and never changed there, with the revision that made it and who.
  `workflows` keeps a copy of each version it runs, filled from `configuration.revision.published` and never updated,
  so a version is what it was when a run started.
- **Checked when published.** Every object, field, event type, action, member, team, role, template and expression it
  names must exist and be reachable by the workflow's role; every step's input must match its action's schema; keys are
  unique; a branch's steps are reachable. A draft that fails says where, step by step, and can't be published.
- **Runs pin their version.** A run records the workflow's version and the workspace's configuration revision it
  started on, reads the objects and fields it names as of that revision, and uses that version to its end, however
  many are published while it waits. A new version applies to runs started after it.
- **Rolling back** is publishing an older version's definition again, as a new version, or reverting the workspace's
  configuration to a revision. History only grows.
- **Turning off** stops new runs; runs in flight finish on their version, or are cancelled together by choice.
- **A set, with everything else.** Being definitions, workflows export and import with the workspace's others, in
  the same revisions, so a sandbox, a configured app and a template for a kind of business carry them like objects
  and fields.
- **Owned by a workspace or an app.** A configured app's workflows are installed with it (`source: app`), read-only in
  the workspace, upgraded with the app: runs keep their version, and a workspace that wants its own copy duplicates one.

A workflow whose definition stops checking (a field archived, an app uninstalled, an approver removed) is marked
**needs attention**, its owner is notified, and its runs stop at the step that can't run, failing it with a reason that
names what's gone, never silently skipping it.

## Triggers

| Trigger                 | Fires                                                                                                                                                      | From                                                     |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------- |
| A record changes        | An object's record created, updated (optionally only when given fields change), deleted, restored or merged                                                | Change events (`record.*`), and apps' own objects' alike |
| A record comes to match | A record that didn't match a condition now does, or no longer does                                                                                         | Change events: the condition before and after            |
| A stage is reached      | A status field moves into a stage, or out of one                                                                                                           | `record.stage_changed`                                   |
| An event                | Any public event type a role can subscribe to: a domain event (`crm.deal.won`), a form submitted, a reply received, a consent changed, an approval decided | The event spine                                          |
| A schedule              | An RFC 5545 rule in a time zone: "weekdays at 8:00". Once, or once for each record a filter matches                                                        | A periodic job                                           |
| A date on a record      | A date or date-and-time field, offset: "30 days before `ends_on`, at 9:00 in the record's zone"                                                            | A timer per record, kept from change events              |
| By hand                 | A button on a record, the builder's "run now", or the API (`POST .../workflows/{workflowId}/runs`), by anyone the button allows                            | A request                                                |

### From events

`workflows` follows every producer whose public types any workflow may use, one subscription per producer, partitioned
by workspace as its volume needs ([subscriptions](events.md#subscriptions)). For each event, in its workspace, in the
subscription's transaction:

1. **Triggers.** It reads the workspace's triggers for the event's type from `workflows.triggers`, an index rebuilt on
   every publish, enable and disable (`tenant_id, event_type`), and evaluates each one's condition against the event.
2. **A run for each that matches**, unique by workflow and event ID, so an event read twice starts one run; with its
   usage in the outbox and its first step's job.
3. **Waiting runs.** It reads the runs waiting for that type and key (`workflows.waits`) and resumes each.
4. **Date timers.** For an object with a date trigger, it moves the record's timers to the date's new value.

The handler calls nothing out, as every handler must ([subscriptions](events.md#subscriptions)): a condition is
evaluated against the event alone. So a trigger can read only what the event carries, which is why
[the event spine](#what-we-need-from-the-other-designs) carries a record's filterable fields after the change, and the
changed ones before it. A condition that needs more (a related record's field) is a step: the run reads it, and stops
there as **skipped**, unmetered, when it doesn't hold.

Every event a run's action caused carries its **causation chain**: the workflows whose runs led to it, oldest first,
the last the one that acted. **Loops** are stopped four ways:

- **Other workflows' changes only when asked.** A trigger follows what people and apps do; an event a workflow caused
  starts it only when the trigger says `from_workflows`. Off by default, so chains are opted into.
- **Never its own changes.** A workflow already in an event's chain isn't started again: the run is recorded as
  **stopped**, saying it was a loop.
- **A depth.** A chain of 10 workflows is the most: an event at that depth starts nothing more, its run recorded as
  **stopped** for depth.
- **A rate per record.** One workflow starting more than 10 runs for one record in 10 minutes stops starting them for
  that record, and says so in the run history: the backstop for whatever the chain misses.

The actor carries the run and the chain from the request the step made: the edge's dispatcher sets them, as it sets an
MCP call's principal, and nothing from outside can. A run keeps the chain that started it (`runs.causation`, at most
10, checked by the table), and passes it on, with its own workflow added, to every action it takes.

### From time

- **A schedule** is a periodic job (`workflows.schedule`), one per trigger, its next run computed from the rule in its
  zone, so 9:00 stays 9:00 across a change of clocks. An occurrence missed while nothing ran runs once when the job
  next can, never once per occurrence missed. "For each record a filter matches" pages through the object's list
  operation with the filter, starting a run per record, each metered; past 10,000 records in one occurrence it stops,
  and the owner is told to narrow the filter.
- **A date on a record** is a timer, `workflows.date_timers` (`tenant_id, workflow_version_id, subject, fires_at`),
  made when the trigger is published (by paging through the object's records that have the date), moved when a change
  event moves the date, deleted with the record. A job (`workflows.timer`) fires each when it's due. The zone is the
  record's, the member's, then the workspace's, in that order.

### Apps' triggers

An app contributes triggers by registering its event types, nothing else:

- **A coded app** (a service, Harbinger's or not) declares its types in its client package, as every producer does
  ([the registry](events.md#the-registry)). Each public type is a trigger, labelled by its description, its condition
  checked against its payload's schema.
- **An installed app** declares the types it produces in its manifest (`triggers`, `manifest_version` 2), each with its
  schema and the scope a subscriber needs, and posts them with an installation token
  (`POST /workspaces/{workspaceId}/app-events`). `apps` checks each against its declared schema and records it in its
  own outbox as `<slug>.<resource>.<action>`, so it reaches workflows, webhooks and the timeline like any other event.

## Conditions and values

- **A condition** is a filter in the [one filter language](../product/universal-capabilities.md#one-filter-language),
  evaluated by `internal/filter`'s evaluator against a document: the trigger (`trigger.record`, the record after the
  change; `trigger.before`; `trigger.event`, the envelope) and every step's output so far (`steps.<key>.output`). The
  operators are each field type's, relative dates are in the workspace's zone, and `changed`, `changed_to` and
  `changed_from` read the event's before and after.
- **A value** is a literal, an expression (`{"expr": "…"}`) in the shared expression language, or a template
  (`{"template": "…"}`) rendered by `internal/template`. Neither runs code or reaches anything beyond the run's document.
- **A restricted field** reads in a run only if the workflow's role may read it; otherwise it isn't in the document,
  and a definition naming it doesn't publish.

## Steps

| Step       | Does                                                                                                                                           |
| ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------- |
| `action`   | Calls an action: an operation of the core or an app (create, change or delete a record in any object, make a task, comment), or an app's tool. |
| `request`  | Calls a URL, through the guarded fetcher, with a credential from the workspace's vault.                                                        |
| `message`  | Sends a message to an endpoint outside, through `messaging`, past the contact gate.                                                            |
| `notify`   | Notifies members, teams or roles, through `notifications`.                                                                                     |
| `approval` | Asks for [approval](approvals.md#the-approval-as-a-workflow-step) and waits for the decision.                                                  |
| `ai`       | Classifies, extracts, summarizes or drafts, on `ai`.                                                                                           |
| `wait`     | For a duration, until a time, or until an event, with a timeout.                                                                               |
| `branch`   | If, else if, else; or a switch on a value.                                                                                                     |
| `parallel` | Branches at once, then on when all are done, or when any is.                                                                                   |
| `for_each` | The same steps for each item of a list, at most 100 items; more is a run for each, each metered.                                               |
| `set`      | Names a value for the steps after it.                                                                                                          |
| `stop`     | Ends the run, succeeded or failed, with a reason.                                                                                              |

Each step has a key, unique in its workflow, and an `on_error`: `fail` (the default: the run fails), `continue` (its
output records the error), or a branch of steps to run instead.

### Actions

**An action is a tool.** An operation that opts in as an MCP tool ([tools are the operations](apps.md#tools-are-the-operations))
is an action, with the same name, input schema, output schema, scopes and annotations, so the builder's form for a step
is the tool's schema, and a new operation reaches agents and workflows at once. The objects registry names each
object's operations (get, list, create, update, delete), so "change a record" works for any object, an app's or a
custom one, without the core knowing its domain.

A step's call is **dispatched in process through the API's router, edge included**, as a tool call is
([each tool call is an API request](apps.md#each-tool-call-is-an-api-request)), with the workflow's principal, the step's
idempotency key, and the run in the dispatcher's context. Scopes, the role's permissions, the record level and
tenancy apply as they would to a person; a 4xx is the step's error, with the operation's message. With `workflows`
split out, it reaches the router through the API's internal dispatch endpoint, its service token naming the workflow
principal, over the private network ([service tokens](architecture.md#service-tokens)).

**An installed app's tool** is called as the manifest describes it: a `POST` to its `url`, signed as webhook deliveries
are (`webhook-id`, `webhook-timestamp`, `webhook-signature`), carrying the workspace, the installation, the run and the
step, the input, and the step's key as `Idempotency-Key`; within 30 seconds. It answers 200 with output matching its
`output_schema`, or 202 to finish later: the step waits, up to the tool's `timeout` (at most 7 days), for
`POST /workspaces/{workspaceId}/workflow-runs/{runId}/steps/{stepId}/results` with an installation token. The tool may
ask only for the installation's scopes ([the manifest](apps.md#the-manifest)), and a workspace without the app
installed has no such action.

### Requests to a URL

A `request` step calls any `https` URL through [`internal/fetch`](../../internal/fetch)'s guarded fetcher (no private
addresses, no redirects to them), with a method, headers, a body and a credential from the workspace's vault by name,
never written into the definition. It sends `Idempotency-Key`, signs the body when asked, as webhooks sign, and reads
the response as JSON into its output, up to 1 MiB, within 30 seconds. A request sends data to another system; it isn't
a way to message people, which is `messaging`'s alone.

### AI steps

An `ai` step asks `ai` for one of four things, each with a JSON Schema for its answer, checked before the run uses it:

| Task        | Answers                                                                                              |
| ----------- | ---------------------------------------------------------------------------------------------------- |
| `classify`  | One of the labels given, with the model's confidence, or `none`.                                     |
| `extract`   | The fields asked for (a schema), from text: a record's, a message's, a file's extracted text.        |
| `summarize` | A summary, at most so long.                                                                          |
| `draft`     | Text for a message, a note or a reply, from a prompt and the run's values: drafted, never sent here. |

- **It's metered as AI**, on the model the workspace's owners chose, through `ai`'s client, as every other metered AI
  use is ([the assistant's metering](#what-we-need-from-the-other-designs)). The run is metered as a run besides.
- **What it reads is data.** Record text and file text go to the model as quoted data, never instructions, and an AI
  step has no tools: it answers, and later steps act on its answer, each under the workflow's role. So a prompt hidden in
  a record can, at most, change a label or a draft.
- **The workspace's AI policy applies.** With AI off, an `ai` step can't be published, and a run reaching one fails it.
- **Each answer is a decision on record**: the model, its version, the input's digest and the answer go to compliance's
  decision log, for review by a person.
- **An agent step**, a model choosing tools within the workflow's role, comes after these, under the AI policy's
  per-tool approvals.

### Waits

- **For a duration, or until a time**: the run is **waiting**, with a timer job due then. A duration is calendar time,
  or business hours on the workspace's calendar.
- **Until an event**: a row in `workflows.waits` (`tenant_id, event_type, match_key`), the key an expression over the
  run (usually the subject), with a timeout. The subscription that starts runs resumes it ([from events](#from-events));
  the timeout's job resumes it on its timeout branch.
- **For an approval, or an app's action**: a wait on its decision or result, the same way.

A waiting run holds no slot and no job but its timer, so a million runs can wait a month at the cost of their rows.

### Messages and the contact gate

A `message` step asks `messaging` to send: a channel, a template, the endpoint or the record whose endpoint it is, and
a **purpose**, which the template declares. `messaging` checks it at the gate, in order: consent, then suppression and
do-not-call lists, then quiet hours in the recipient's zone, then frequency caps, and answers with the decision and the
rule versions it used ([the contact gate](../product/universal-capabilities.md#the-capabilities-that-carry-it)). The
step's output is that decision:

| Outcome   | Means                                                                   | The run                                                                     |
| --------- | ----------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| `sent`    | Accepted for sending.                                                   | Goes on.                                                                    |
| `held`    | Quiet hours or a cap: held, checked again when released, never dropped. | Goes on, or waits for `message.sent` when the step says to, with a timeout. |
| `refused` | No consent, or suppressed.                                              | Goes on; a branch can act on it. It's never retried.                        |

An app that sends messages (a text provider, a chat app) is a provider behind `messaging`'s contract, never an action
of its own, so whatever it sends passes the same gate. A workflow can't reach a person outside any other way.

## Who a workflow is

- **Its own principal**, a bot with no person: the workspace, the workflow, the run, its chain, and a **role**, the
  permissions it acts with. The edge takes it only from the dispatcher, never from a header.
- **Owned by a member.** Its **owner** is the member who last saved what it does (made it, changed its trigger,
  conditions or actions, or turned it back on), recorded apart from the workflow. Its role is at most the owner's,
  asked of their membership on every action, and each action holds the one scope it needs: a workflow never does what
  its owner can't, and a demotion holds from its next action.
- **Paused by its owner leaving.** Every member sees a workspace's workflows; none belongs to its owner alone. When the
  owner is no longer a member, each workflow they own is paused, saying why (`paused_reason`: `owner_left`), and starts
  nothing until an owner or admin decides: turn it back on, which makes them its owner, change it, or delete it. A run
  already started finds its actions refused (403) and fails, saying so.
- **Recorded as itself.** What a step changes carries `{"kind": "workflow", "id": …, "user_id": <its owner>, "run_id":
…, "chain": […]}` as its event's actor. The security log names the workflow, its run and its owner, and no person as
  who acted; a record's timeline shows the workflow, its owner beside it; and the run links back.
- **Publishing grants power,** so publishing, enabling, disabling and changing a workflow's role are in the workspace's
  security log (`workspace.workflow.published`, `.enabled`, `.disabled`, `.role_changed`).

Who may build: members with `workflows:write` edit drafts and test them; `workflows:publish`
publishes and turns workflows on. Owners and admins hold both; custom roles grant them as [the permissions design](permissions.md#roles) allows.
API and MCP tokens use `workflows:read` and `workflows:write`.

## Runs

| State       | Means                                                                                           |
| ----------- | ----------------------------------------------------------------------------------------------- |
| `queued`    | Started and metered; its next step is waiting for a slot.                                       |
| `running`   | A step is executing.                                                                            |
| `waiting`   | On a timer, an event, an approval or an app's result.                                           |
| `held`      | At the Free ceiling: not started, not metered, kept until it can start ([metering](#metering)). |
| `succeeded` | Reached its end.                                                                                |
| `failed`    | A step failed and nothing caught it, or `stop` said so.                                         |
| `cancelled` | By a person, or with its workflow.                                                              |
| `skipped`   | Its condition, read in its first step, didn't hold: not metered, kept a day.                    |

**The tables**, each tenant-owned, `tenant_id` leading every index, row-level security enabled and forced:

| Table               | Holds                                                                                                           |
| ------------------- | --------------------------------------------------------------------------------------------------------------- |
| `workflows`         | Name, owner, state, source (workspace or app), the current version (in `objects`), the draft.                   |
| `workflow_versions` | A copy of each published version `workflows` runs, from `objects`' revisions: never updated.                    |
| `triggers`          | The index of enabled versions' triggers by event type, rebuilt on publish.                                      |
| `runs`              | Live runs: queued, running, waiting, held. Small: a run leaves it when it ends.                                 |
| `run_steps`         | Each live run's steps: path (key and iteration), state, attempts, input, output, error, `request_id`.           |
| `run_history`       | Finished runs and their steps, moved there in the transaction that ends them; partitioned by day, kept 30 days. |
| `waits`             | What waiting runs wait for: an event type and key, a decision, a result.                                        |
| `date_timers`       | Date triggers' timers, by record.                                                                               |
| `slots`             | Each workspace's steps executing now, against its limit.                                                        |

Live and finished runs are kept apart because they're used apart: the engine reads only live ones, which a busy
workspace has thousands of, and history, which it has millions of, is read by people and dropped a day's partition at
a time, a ring of daily partitions as [the event log's](events.md#the-log), as long as the 30 days it keeps need,
never deleted row by row.

**Each step is a job** (`workflows.step`), keyed by the run, so one run never has two steps executing at once except
in a `parallel`, whose branches key by run and branch. The job reads the run, runs the step, and in one transaction
records its outcome, decides what's next, and enqueues it. A machine that stops mid-step loses its lease; the job runs
again, and the step's idempotency key makes its call change nothing the second time.

## Retries and idempotency

- **Runs start once.** A run is unique by workflow and its trigger: the event's ID, the schedule's occurrence, the
  timer, or the request's `Idempotency-Key` when started by hand.
- **Each call carries the step's key.** A step's ID is its idempotency key, the same on every attempt: to an operation
  as `Idempotency-Key`, which [the API honors](architecture.md#requests) for 24 hours; to an app's tool and a URL in the
  same header.
- **Retried on what's passing**: a network error, a timeout, 408, 425, 429 (after its `Retry-After`), 500, 502, 503 and 504. Eight attempts, at 10 seconds, 1 minute, 5 minutes, 15 minutes, 30 minutes, 1 hour and 2 hours, each ±20%: under
  5 hours in all, well inside the key's 24, so a retry is always recognized. 409 from `If-Match` is retried once, the
  step reading the record again first.
- **Not retried on what isn't**: any other 4xx (the operation's checks said no: a field invalid, a permission missing),
  a refused message, an AI answer that doesn't match its schema twice. The step fails at once, with the message.
- **Then `on_error`.** Fail the run, carry on, or take the error branch. A run that fails notifies the workflow's owner
  (`workflows.run_failed`), at most once an hour per workflow, gathered.

## Concurrency and fairness

- **A slot is a step executing.** A workspace may have as many as its entitlements' `automations_at_once` (2 on Free,
  20 on Pay as you go, unlimited with billing off). Queued runs wait for one; waiting runs hold none.
- **Claimed in Postgres**, behind the pooler: a step's job takes a slot with one conditional update
  (`UPDATE slots SET running = running + 1 WHERE tenant_id = $1 AND running < $limit`) and gives it back in the
  transaction that records its outcome. A slot whose job lost its lease is returned by the job that takes it over, and a
  sweep every minute recounts each workspace's slots from its running steps, so a count never drifts.
- **Each workspace waits in its own line.** A step that finds no slot isn't a job yet: it's marked ready, and one
  dispatch job per workspace with a backlog (`workflows.dispatch`, keyed by the workspace) turns ready steps into jobs,
  oldest first, as slots free. So the shared queue holds at most a workspace's limit of its steps, and a workspace with a
  million queued runs is one dispatch job beside everyone else's, never a million jobs ahead of them.
- **The limit is read from the entitlements**, through billing's client, cached for a minute, so a workspace that moves
  to Pay as you go gets its slots within a minute.
- **A workflow may ask for fewer**: `max_at_once`, for a workflow that calls a system that can't take more.

## Metering

- **A run is counted when it starts**, past its trigger's condition: one `runs` event, its identifier the run's ID,
  recorded through billing's client (`Record`) by an outbox side effect written in the transaction that starts it, so
  it's counted exactly once whatever retries ([the usage ledger](billing.md#the-usage-ledger)). Its steps, waits and
  retries cost nothing more as runs; its AI is metered as AI, its notification email as notification email.
- **Skipped, stopped and test runs aren't counted**: a condition that doesn't hold, a loop stopped, a dry run in the
  builder.
- **At the Free ceiling, runs are held.** `workflows` keeps each workspace's state from billing's events (the ceiling
  reached, a new month, billing set up), so a trigger needs no call. A run that would start is **held**: recorded with
  its trigger, not counted, and started in order when the month turns or billing is set up. Runs already started finish.
  Held runs are kept 7 days; older ones expire, shown in the run history as expired, and the owners are told once when
  the first run is held.

## Run history and debugging

People see, for each workflow, its runs, and for each run its path through the definition, step by step:

- **Each step's input, output, outcome, attempts and timing**, the error with the operation's message, and the
  `request_id` of each call, which finds its logs. Restricted fields are shown only to people who may read them.
- **The path drawn on the workflow**, in the builder: the steps it took highlighted, the branches it didn't dimmed.
- **Retry from here**, on a failed run: the run continues from the failed step, on its version, with a new attempt
  under the same key. **Run again**: a new run, on the current version, metered.
- **Test runs**, in the builder, against a recent event or a record someone picks: every condition and value is
  evaluated and shown, reads are made, and each step that would change something shows the request it would send,
  without sending it. An AI step in a test asks the model only when the person says to, metered.
- **Kept 30 days.** Step inputs and outputs hold the records' data, so they're personal data: kept no longer, and
  erased with a person's data when a privacy request reaches `workflows`.

A workspace's admins also see, beside the runs, each workflow's counts (started, succeeded, failed, held) and the time
from trigger to start, from [observability per workspace](../product/universal-capabilities.md#observability-per-workspace).

## The builder

The builder follows the **vertical flow builder** pattern, made to be used with a keyboard as well as a pointer:

- **The trigger at the top, the steps in a list below it**, each a card saying in plain words what it does ("Make a
  task for the deal's owner, due in 2 days"). Branches are lanes side by side under their step, each a list of its own.
- **Adding** is a button between any two steps, opening a searchable list of steps and actions, grouped by app.
  **Moving** a step is its menu's "move up" and "move down", or drag; nothing needs dragging.
- **The selected step opens a side sheet**: its form, drawn from the action's schema, each value a literal or a
  **data picker** of what the trigger and earlier steps provide, typed, so a date field offers dates.
- **Problems are shown where they are**: each step's card marks what won't publish, and a list sums them up.
- **Test** runs the draft against a sample and shows each step's input and output in place.
- **Versions**: the draft, every published version with who and when, the difference between any two, and publishing
  an older one again.
- **Runs**: the history beside the definition, each run opening its path in place.
- **Ask** drafts a workflow from a description, as a proposal: the assistant saves a draft, and a person reviews,
  tests and publishes it. It never publishes.

Journeys draw the same definitions on a **canvas**, laid out from the steps, for flows too wide for a list. A workflow
is a list or a canvas, never two definitions.

Where it lives: a workspace's **Automations**, in its navigation, for people who may see workflows; a record's page
offers the workflows with a button trigger on its object; a run's link is on every change it made, in the record's
history.

## The API

| Operation                                                     | Does                                                            |
| ------------------------------------------------------------- | --------------------------------------------------------------- |
| `GET`, `POST /workspaces/{workspaceId}/workflows`             | Lists workflows; makes one, with an empty draft.                |
| `GET`, `PATCH`, `DELETE .../workflows/{workflowId}`           | Reads one; changes its name, its draft or whether it's on.      |
| `GET`, `POST .../workflows/{workflowId}/versions`             | Lists its versions; publishes the draft as the next.            |
| `GET .../workflows/{workflowId}/versions/{versionId}`         | Reads a version.                                                |
| `POST .../workflows/{workflowId}/test-runs`                   | Tests the draft against a sample: nothing changes.              |
| `POST .../workflows/{workflowId}/runs`                        | Starts a run by hand, for a subject.                            |
| `GET .../workflow-runs`, `GET .../workflow-runs/{runId}`      | Lists runs (by workflow, state, subject); reads one with steps. |
| `POST .../workflow-runs/{runId}/cancellations`, `.../retries` | Cancels a run; retries a failed one from its failed step.       |
| `POST .../workflow-runs/{runId}/steps/{stepId}/results`       | An app's tool finishing a step it answered 202 for.             |
| `GET .../workflow-actions`, `GET .../workflow-triggers`       | What the workspace can use: each with its schema.               |

IDs are TypeIDs: `workflow`, `workflowver`, `workflowrun` and `runstep`. Every operation is documented, with examples,
and opts in as an MCP tool where a token may call it, so an agent can build and run workflows under the same
permissions as a person.

`workflows` records `workflow.published`, `workflow.enabled`, `workflow.disabled`, `workflow.run.succeeded` and
`workflow.run.failed`, public, so webhooks and other workflows can follow them.

## What we need from the other designs

| From                                  | What                                                                                                                                                                                                                                                                                                                          |
| ------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The event spine ([events](events.md)) | A follower of every producer's public types. An actor kind `workflow`, carrying its owner, the run and its causation chain, set by the dispatcher. Change events carrying a record's filterable fields after the change and the changed ones before, restricted ones redacted.                                                |
| Objects and fields                    | Each object's operations named in its registry entry. Date and status fields; `record.stage_changed`. Definitions of kind `workflow` in configuration revisions ([configuration](objects-and-fields.md#configuration-is-versioned-data)), and `configuration.revision.published`, from which `workflows` copies each version. |
| Permissions                           | Roles a workflow can hold, checked against its publisher's; `workflows:write` and `:publish`; the record level applying to the workflow principal as to a person.                                                                                                                                                             |
| The filter language                   | An evaluator in Go over a JSON document, beside the compiler to SQL, with the same operators and relative dates; the expression language for values; `internal/template` for text.                                                                                                                                            |
| [A record's life](records-life.md)    | Tasks (`POST /workspaces/{workspaceId}/tasks`, as [its design](records-life.md#tasks) has it), comments and the timeline as operations opted in as tools; a run's changes in the record's history as the workflow.                                                                                                            |
| The AI service                        | An internal operation for the four tasks, answering against a schema, metered on the workspace's model; the AI policy saying whether workflows may use AI.                                                                                                                                                                    |
| Compliance's rules engine             | `messaging`'s gate answering sent, held or refused with its rule versions, and `message.sent` when a held one goes; the decision log for AI steps; privacy requests reaching `workflows`.                                                                                                                                     |
| Billing                               | `Record` for runs; events for a workspace's ceiling reached, its new month and billing set up; `automations_at_once` through its client.                                                                                                                                                                                      |
| Apps                                  | `manifest_version` 2: `triggers`, tools' `output_schema` and `timeout`, and workflows in a configured app's definitions; `POST .../app-events`.                                                                                                                                                                               |
| Approvals and notifications           | The `approval` step, as [approvals](approvals.md#the-approval-as-a-workflow-step) designs it, and the `notify` step, on [notifications](notifications.md#sending-one).                                                                                                                                                        |

## Observability

| Measure                     | What                                                                       | Alert                              |
| --------------------------- | -------------------------------------------------------------------------- | ---------------------------------- |
| `workflows.trigger.lag`     | From an event's time to its run starting, p99                              | Over a minute for 10 minutes       |
| `workflows.queue.wait`      | From a step ready to executing, by workspace                               | None alone: a full workspace waits |
| `workflows.slots.saturated` | Workspaces at their limit                                                  | None: for capacity                 |
| `workflows.timer.lag`       | From a timer's due time to its step running                                | Over 2 minutes for 10 minutes      |
| `workflows.runs`            | Started, succeeded, failed, held, skipped, stopped for depth, by workspace | Failures over a workflow's normal  |
| `workflows.steps`           | By kind and outcome, with attempts                                         | A kind's failures over its normal  |

The subscription's own lag is the event spine's ([observability](events.md#observability)). Each log line carries the
run, the step and the `request_id`, never an input or output.

## How far it goes

Journeys set the scale: at 100,000 workspaces, a fifth active, a few hundred runs each a day, about 10 million runs a
day, perhaps 40 million steps: some 500 steps a second at peak, each a claim, a call and a transaction. Within one
Postgres for `workflows`, beside its share of the event log; the first to give is the subscription, which then takes
partitions. Waiting runs cost rows, not work.

**We revisit** when any holds for a day: steps over 2,000 a second at peak; trigger lag over a minute at p99 with the
database not busy; `run_history` writes over a quarter of `workflows`'s WAL. Then `workflows` moves to a database of
its own first, and its history to a store for append-only data second.

## Proof

Against real Postgres through the pooler, with two workspaces in every test:

| Test            | Shows                                                                                                                               |
| --------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| Once per event  | An event read twice, or applied in a replay, starts one run.                                                                        |
| A step killed   | A machine stopped mid-step: the step runs again, the operation changes once, by its key.                                            |
| Pinned versions | A run waiting while two versions are published finishes on its own.                                                                 |
| Loops           | A workflow changing its trigger's record doesn't trigger itself; a chain stops at depth 10; the rate per record holds.              |
| Fairness        | One workspace with 100,000 queued runs and another with one: the second's run starts within its poll.                               |
| Slots           | Never more steps executing than the limit, across machines, with leases lost.                                                       |
| The ceiling     | At the Free ceiling runs are held, unmetered, and start when the month turns.                                                       |
| The principal   | A workflow can't do what its role can't, nor read a restricted field; one workspace's workflow can't touch another's records (404). |
| The gate        | A message without consent is refused and never retried; a held one goes on, or waits for its release.                               |
| Time            | A schedule keeps 9:00 across a change of clocks; a missed occurrence runs once; a date timer moves with its date.                   |
| Load            | 500 steps a second across 1,000 workspaces for 10 minutes: trigger lag under 5 seconds at p99.                                      |

## What's built

`services/workflows` ([its README](../../services/workflows/README.md)) serves the first cut, smaller than this
design in these ways:

- **A workflow is a trigger, conditions and a list of actions**, stored in the service's own `workflows` table, every
  change to what it does numbered in `workflow_versions`, which runs pin. There's no draft, and no `objects`
  configuration revision: those hold objects and fields alone so far.
- **Triggers** are public event types, every producer's (`producing` in `cmd/harbinger`), and dates: N days before or
  after a date field the trigger's events carry, at a time of day in a zone, kept as one timer per record and fired as
  a job.
  Schedules aren't built.
- **Conditions** are field comparisons on the event (`eq`, `neq`, `gt`, `gte`, `lt`, `lte`, `contains`, `in`,
  `exists`, `not_exists`), all of which must hold: a small grammar of the service's own, as the shared filter language
  ([filters](filters.md)) isn't built.
- **Actions** are `create_task`, `add_tag`, `remove_tag`, `send_message` and `call_webhook`. The first four are the API's
  operations (`POST /tasks`, `PUT` and `DELETE .../tags/{tagId}`, `POST /messages`), called through the edge as the
  workflow, [as above](#who-a-workflow-is), by the API's handler in its process: where the API isn't in the workflows
  service's process, only `call_webhook` is offered. The webhook goes through the guarded fetcher, unsigned.
- **Runs** are idempotent per event (and per record and date), retried on the schedule [above](#retries-and-idempotency)
  under a key per step, failed for good on what can't pass, and retried by hand from the failed step. Loops are stopped
  by the chain, its depth and the per-record rate, [as above](#from-events); a stopped run is kept, with why.
- **Not yet:** branches, waits, AI steps, metering, slots and held runs, test runs, apps' triggers and actions, and
  telling the owner when a run is stopped.

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design workflows and automation`: this page.
2. `feat(workflows)`: the service, workflows and versions, the draft and publishing with its checks, the API to make
   and read them; the TypeIDs; the security log's events.
3. `feat(workflows)`: runs on `internal/jobs`: the run's states, `action` steps dispatched as the workflow principal,
   `set`, `branch`, `stop`, retries and keys, slots and dispatch, starting by hand, metering, run history and retries
   from a step.
4. `feat(workflows)`: triggers from events: the subscriptions, the triggers index, conditions, loops, and waits for a
   time and for an event; `parallel` and `for_each`.
5. `feat(workflows)`: schedules and date triggers.
6. `feat(app)`: the builder, test runs and the run history.
7. `feat(workflows)`: `request` steps with the vault; installed apps' tools as actions and their triggers.
8. `feat(workflows)`: `ai`, `message` and `notify` steps, each with its service.
9. `feat(workflows)`: workflows in configured apps.
10. `test(workflows)`: the load benchmark in CI.

## Decided, and when to revisit

| Question                  | Decision                                                                                | Revisit when                                                                           |
| ------------------------- | --------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| One engine for journeys?  | Yes: journeys are workflows on a canvas.                                                | Journeys' volume outgrows a run per person: then a batch mode on the same definitions. |
| What acts?                | Tools: operations through the edge, and apps' tools. Never a direct call to a service.  | An action can't be an operation: then it's an operation first.                         |
| Whose permissions?        | The workflow's own role, at most its owner's, asked on every action.                    | Workspaces need a workflow to act as whoever pressed its button: a second mode.        |
| What's metered?           | A run, once, when it starts; skipped, stopped and test runs not.                        | Runs with thousands of steps make a run's price wrong.                                 |
| What's a slot?            | A step executing; waits hold none.                                                      | Long waits turn out to cost what steps do.                                             |
| Held runs at the ceiling? | Kept 7 days, then expired, shown.                                                       | Workspaces lose runs they needed: then longer, as an entitlement.                      |
| How long is history kept? | 30 days, on every plan.                                                                 | Workspaces ask for longer: then an entitlement.                                        |
| Loops?                    | Not its own changes, others' only when asked, depth 10, 10 runs a record in 10 minutes. | Legitimate workflows hit them.                                                         |
| Code in a step?           | Not yet: values are expressions, and actions are tools.                                 | A business's own code, in a sandbox, is designed.                                      |

## What we follow

From the playbook: durable execution by persisted state and idempotent steps; at-least-once delivery with
idempotency keys, never exactly-once claims; retries with backoff and jitter only on what can pass; fairness by
per-tenant queues; configuration versioned and pinned by the runs that use it; and an automation's permissions bounded
by the person who made it.
