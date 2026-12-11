# automation

Workflows: when this happens, do that, without code. A workflow is a trigger (an event, or a date an event carries),
conditions on the event, and actions taken in order; a run is one firing of it, each action's attempts recorded. In
the core ([the design](../../docs/engineering/workflows.md#whats-built)). Hosted by the API (`cmd/harbinger`).

| What                                        | Where                                                                                                         |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| The service, its jobs and its retention     | [`automation.go`](automation.go)                                                                              |
| A definition: trigger, conditions, actions  | [`definition.go`](definition.go)                                                                              |
| Workflows' operations                       | [`api.go`](api.go)                                                                                            |
| Runs' operations, and retrying one          | [`runs.go`](runs.go)                                                                                          |
| What a form can offer: triggers and actions | [`catalog.go`](catalog.go)                                                                                    |
| Following producers' logs; date timers      | [`follow.go`](follow.go)                                                                                      |
| Taking a run's actions, retries and backoff | [`run.go`](run.go)                                                                                            |
| The actions                                 | [`actions.go`](actions.go) (a URL), [`records.go`](records.go) (tasks and tags), [`messages.go`](messages.go) |
| Tables, under forced row-level security     | [`migrations/20261211042333_automation.sql`](migrations/20261211042333_automation.sql)                        |

## The API

Under `/workspaces/{workspaceId}`: every member reads (`automation:read`); owners and admins make, change, pause and
delete workflows, and retry runs (`automation:write`).

| Operation                                         | Does                                                                           |
| ------------------------------------------------- | ------------------------------------------------------------------------------ |
| `GET /workflows`, `POST /workflows`               | Lists them (`status`); makes one, under the caller's ID if sent.               |
| `GET`, `PATCH`, `DELETE /workflows/{workflowId}`  | Reads one; changes or pauses it (`If-Match`); deletes it, leaving a tombstone. |
| `GET /workflows/changes`                          | What changed since a cursor, tombstones included.                              |
| `GET /workflow-runs`                              | Runs, newest first (`workflow_id`, `status`).                                  |
| `GET /workflow-runs/{workflowRunId}`              | One run: the event that started it, and each action's input, output and error. |
| `POST /workflow-runs/{workflowRunId}/retries`     | Runs a failed run again, from the action that failed.                          |
| `GET /automation-triggers`, `/automation-actions` | The event types a trigger can name, and the actions this install can take.     |

## How it runs

- **Triggers.** The service follows tenants', tasks' and messaging's logs through their clients (`WithProducers`), one
  subscription each, and starts a run in the transaction that moves its cursor, keyed by the event: a redelivered
  event starts nothing more. A date trigger keeps one timer per record, moved by each event carrying the date and fired
  as a job; its run is keyed by the record and the moment.
- **Conditions** compare the event's fields, by path (`data.title`), all of which must hold.
- **Actions** are taken in order, one job per run, outside any transaction, each under a key that's the run's and the
  step's, never the attempt's. `create_task` makes its task under an ID derived from that key, `add_tag` and
  `remove_tag` are idempotent, `send_message` gives messaging the key as the message's, and `call_webhook` sends it as
  `Idempotency-Key`. Tasks, tags and messages go through `services/tasks/client`, `services/records/client` and
  `services/messaging/client`, as the workspace itself, so messaging's consent and quiet hours still apply.
- **Retries**: a failure that may pass is tried again after 10s, 1m, 5m, 15m, 30m, 1h and 2h, ±20%; one that won't
  fails the run at once. A workflow runs at most 10 times for one record in 10 minutes, so a loop stops. Runs are kept
  30 days.

## What we follow

From the playbook: [automation rules](https://www.syntaqx.com/books/workplace-and-collaboration/automation-rules)
(trigger, conditions, actions; loop guards; run history; disable rather than delete),
[workflows](https://www.syntaqx.com/docs/building-blocks/workflows) (idempotent steps keyed by instance and step,
never the attempt; retries with backoff and a budget; deadlines stored and fired by a job), and
[rules as data](https://www.syntaqx.com/docs/building-blocks/rules-as-data) (rules versioned, runs recording the version
that decided).

Where it falls short of them: the playbook's default is a workflow acting as a bot of its own with a human owner, and
not reacting to its own changes; here actions act as the workspace, and only the per-record rate stops a loop, as
events don't yet say a workflow caused them.
