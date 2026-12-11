# workflows

Workflows: when this happens, do that, without code. A workflow is a trigger (an event, or a date an event carries),
conditions on the event, and actions taken in order; a run is one firing of it, each action's attempts recorded. In
the core ([the design](../../docs/engineering/workflows.md#whats-built)). Hosted by the API (`cmd/harbinger`).

| What                                        | Where                                                                                                         |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| The service, its jobs and its retention     | [`workflows.go`](workflows.go)                                                                                |
| A definition: trigger, conditions, actions  | [`definition.go`](definition.go)                                                                              |
| Workflows' operations                       | [`api.go`](api.go)                                                                                            |
| Runs' operations, and retrying one          | [`runs.go`](runs.go)                                                                                          |
| What a form can offer: triggers and actions | [`catalog.go`](catalog.go)                                                                                    |
| Following producers' logs; chains; timers   | [`follow.go`](follow.go)                                                                                      |
| Pausing what a member who left owns         | [`owners.go`](owners.go)                                                                                      |
| Taking a run's actions, retries and backoff | [`run.go`](run.go)                                                                                            |
| The actions                                 | [`actions.go`](actions.go) (a URL), [`records.go`](records.go) (tasks and tags), [`messages.go`](messages.go) |
| Tables, under forced row-level security     | [`migrations/20261211042333_workflows.sql`](migrations/20261211042333_workflows.sql)                          |

## The API

Under `/workspaces/{workspaceId}`: every member reads (`workflows:read`); owners and admins make, change, pause and
delete workflows, and retry runs (`workflows:write`). A workflow's owner is the person who last saved what it does.

| Operation                                        | Does                                                                           |
| ------------------------------------------------ | ------------------------------------------------------------------------------ |
| `GET /workflows`, `POST /workflows`              | Lists them (`status`); makes one, under the caller's ID if sent.               |
| `GET`, `PATCH`, `DELETE /workflows/{workflowId}` | Reads one; changes or pauses it (`If-Match`); deletes it, leaving a tombstone. |
| `GET /workflows/changes`                         | What changed since a cursor, tombstones included.                              |
| `GET /workflow-runs`                             | Runs, newest first (`workflow_id`, `status`).                                  |
| `GET /workflow-runs/{workflowRunId}`             | One run: the event that started it, and each action's input, output and error. |
| `POST /workflow-runs/{workflowRunId}/retries`    | Runs a failed run again, from the action that failed.                          |
| `GET /workflow-triggers`, `/workflow-actions`    | The event types a trigger can name, and the actions this install can take.     |

## How it runs

- **Who acts.** A workflow acts as itself, a principal with no person, owned by a member (`owner_id`): each action is
  one of the API's operations, served by the API's handler through its edge (`WithDispatcher`), with the one scope it
  needs and a role no more than its owner's, asked on every call. Its owner gone (tenants' `workspace.member.removed`),
  it's paused, `paused_reason` `owner_left`, until an owner or admin turns it back on and owns it; a run already started
  finds its actions refused. What it changes is the workflow's: events, the security log and record timelines name the
  workflow, its run and its owner. Where the API isn't in this process, only `call_webhook` is offered.
- **Triggers.** The service follows every producer's log through its client (`WithProducers`; the API hands it all of
  them, `producing` in `cmd/harbinger`, so a service's new public event is a trigger the day it ships), one
  subscription each, and starts a run in the transaction that moves its cursor, keyed by the event: a redelivered
  event starts nothing more. A date trigger keeps one timer per record, moved by each event carrying the date and fired
  as a job; its run is keyed by the record and the moment.
- **Chains.** An event a workflow's action caused carries the chain of workflows behind it. A trigger follows such an
  event only with `from_workflows`; a workflow already in the chain, or a chain of `MaxDepth` (10), starts a run kept
  as `stopped`, saying why. A workflow runs at most 10 times for one record in 10 minutes, whatever the chain says.
- **Conditions** compare the event's fields, by path (`data.title`), all of which must hold.
- **Actions** are taken in order, one job per run, outside any transaction, each under a key that's the run's and the
  step's, never the attempt's, sent as `Idempotency-Key`. `create_task` makes its task under the step's ID, `add_tag`
  and `remove_tag` are idempotent, and `send_message` gives messaging the key as the message's, so messaging's consent
  and quiet hours still apply.
- **Retries**: a failure that may pass is tried again after 10s, 1m, 5m, 15m, 30m, 1h and 2h, ±20%; one that won't
  fails the run at once. Runs are kept 30 days.

## What we follow

From the playbook: [automation rules](https://www.syntaqx.com/books/workplace-and-collaboration/automation-rules)
(a bot identity with a human owner, permissions no more than the owner's; a causation chain refusing a rule already in
it, capped at a depth of 10; chaining opted into; a rate per rule as the backstop; run history; disable rather than
delete), [workflows](https://www.syntaqx.com/docs/building-blocks/workflows) (idempotent steps keyed by instance and
step, never the attempt; retries with backoff and a budget; deadlines stored and fired by a job), and
[rules as data](https://www.syntaqx.com/docs/building-blocks/rules-as-data) (rules versioned in `workflow_versions`,
runs recording the version that decided).

Where it falls short of them: conditions are a small grammar of the service's own, as the shared filter language isn't
built; and a stopped run is recorded, but its owner isn't told yet.
