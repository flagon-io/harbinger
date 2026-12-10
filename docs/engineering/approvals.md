---
title: Approvals
description: >-
  How someone signs off before a change goes through or a record moves on: requests on any record or action, policies
  that say when and who, approvers by member, role, team or rule, in sequence or together, delegation, deadlines, the
  approval as a workflow step, and the trail it leaves.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design: nothing here is built yet. It's [approvals](../product/universal-capabilities.md#approvals) from the
foundation's wave, owned by `automation` beside [workflows](workflows.md). Every plan includes it
([Pricing](../product/pricing.md)). Every rule in [AGENTS.md](../../AGENTS.md) applies; this page says how a request
for approval is made, decided and remembered, and why.

An **approval request** asks for a decision on one thing: a record moving into a stage, an action someone tried, or a
question a workflow asks. An **approval policy** says when a request is needed and who decides it, in **steps**: each
step's approvers decide together or any one for all, and the steps follow one another. A **decision** is an approver's
answer, approve or reject, with a comment.

## The decisions

1. **One kind of request for everything that waits on someone**: a stage, an action, a workflow's step, or a request
   made by hand. Each names its **subject** (a record, by object and ID) and what exactly would happen when approved.
2. **What's approved is pinned.** A request carries a digest of the exact change, as an operator's confirmation does
   ([operators](operators.md)), and a snapshot of what an approver saw. A change to the subject that touches what the
   policy watches makes a pending request **stale**: it's withdrawn and asked again, so nobody approves something other
   than what they read.
3. **The owner of the change applies it.** An approved request never changes a record itself: the service that owns the
   record does, following `approval.decided` in its own transaction, or the action runs again as its requester with
   the approval attached. Permissions, validation and tenancy are checked at that moment, as always.
4. **Policies are configuration data**, definitions of kind `approval_policy` in `objects`' [configuration revisions](objects-and-fields.md#configuration-is-versioned-data), as workflows are,
   and a request keeps the version it started on.
5. **Approvers are resolved when a step starts**: members, roles, teams, or a rule over the subject (its owner, the
   member in a field). Who they are is fixed for that step, so a role change mid-step changes nothing silently; a
   reassignment is explicit and recorded.
6. **Nobody approves their own request**, by default, and a policy can only make that stricter. The hooks for
   segregation of duties are kept: an approver whose permissions conflict with the requester's can be refused later
   without a new model.
7. **Decisions are made signed in**, in the product, on the web or a phone. Email and push carry a link to the request,
   never a decision by a bare link.
8. **Every request keeps an append-only trail**: asked, assigned, reminded, delegated, decided, stale, expired,
   cancelled, applied. It's events for others, the subject's timeline for people, and the security log where the action
   approved is a security one.

## Where requests come from

| Source            | When                                                                                                                                                | Approved means                                                                        |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| A stage           | A status field's transition declares a policy: "Won needs approval when the discount is over 20%".                                                  | The owner moves the record into the stage, from `approval.decided`.                   |
| An action         | An operation declares a policy for its calls (`crm.deals:approve-discount`), or the workspace's AI policy asks for one before an agent's tool call. | The call runs again as its requester, with the approval, and does what it would have. |
| A workflow's step | An `approval` step ([steps](workflows.md#steps)).                                                                                                   | The run takes its approved branch.                                                    |
| By hand           | Someone asks for sign-off on a record, under a policy that allows asking.                                                                           | The record's timeline says so; a workflow may follow `approval.decided`.              |

### A stage

The `status` field type guards each move before its owner writes it
([statuses](records-life.md#tags-owners-and-statuses)), and approvals fill that guard: a transition declares the policy
it needs. The owner's write of that transition, when the policy's condition holds:

1. leaves the record in its stage, and sets its **pending transition** (the stage asked for, and the request's ID), in
   the same transaction;
2. records `record.approval_requested`, and enqueues the request to `automation` as a side effect, keyed by the
   record and the transition, so a retry asks once;
3. answers 202, with the pending transition in the record.

While it's pending, the record can still change; another move to a stage replaces the pending one, withdrawing its
request. When `approval.decided` arrives, the owner applies the move if the request is still the pending one and the
record's version is the one approved or the change since didn't touch what the policy watches; otherwise it's stale.
Rejected clears the pending transition.

### An action

An operation that can need approval says so in its registration (`approval: "<policy key>"`). A call whose policy's
condition holds isn't carried out: it answers **202** with the request, and the request keeps the call itself (method,
path, the body, the requester's principal) and its digest, the way `Harbinger-Confirmation` binds an operator's action
to its parameters. Approved, `automation` dispatches the call through the edge again, as the requester, with the
approval in the dispatcher's context: the operation checks it covers this call's digest and wasn't used, and runs.
Permissions are the requester's at that moment: approval adds no permission, it only lets a permitted call through.

The [assistant's](#what-we-need-from-the-other-designs) proposals stay what they are, the person confirming their own
action. An approval is someone else's sign-off; an agent's tool call that the AI policy says needs one is an action
request like any other, its requester the agent acting for its person.

## Policies

```json
{
  "schema_version": 1,
  "key": "large-discount",
  "applies_to": { "object": "crm.deal", "transition": { "to": "won" } },
  "condition": { "and": [{ "field": "discount_percent", "op": "gt", "value": 20 }] },
  "watch": ["amount", "discount_percent", "line_items"],
  "steps": [
    { "approvers": [{ "rule": "subject.owner.manager" }, { "team": "team_01kc…" }], "decide": "any", "due": "P1D" },
    { "approvers": [{ "role": "finance-approver" }], "decide": "all", "due": "P2D", "on_expiry": "reject" }
  ],
  "self_approval": "never",
  "requires_recent_second_factor": false
}
```

- **When**: what it applies to (a transition, an action, a workflow's step, or asking by hand) and a condition in the
  [filter language](../product/universal-capabilities.md#one-filter-language). Several policies may apply: their steps
  run one policy after another, in the order the workspace sets.
- **Watch**: the fields whose change makes a pending request stale. Empty means any change.
- **Steps**, one after another. Within a step, `decide` is `any` (the first approval decides it), `all` (every
  approver), or a number (so many of them). One rejection rejects the request, at any step.
- **Approvers**: a member; a role (everyone holding it); a team (its members); or a rule, an expression over the
  subject and the requester naming members (`subject.owner_id`, a member field, later `requester.manager` through
  [the organization](../product/universal-capabilities.md#the-organization)). A step whose approvers come to nobody
  goes to the policy's fallback, or the workspace's owners, and says so in the trail.
- **Self-approval**: `never` (the default) leaves the requester out of every step; a step with no one else goes to the
  fallback.
- **A recent second factor**, when the policy asks, before a decision counts, once step-up is built
  ([passkeys and step-up](open-work.md#passkeys-and-step-up)).
- **Versioned** as workflows are: a draft here, each published version a definition of kind `approval_policy` in a configuration revision, requests pinned to theirs.

Who manages policies: `automation.approval_policies:write`, owners and admins by default. Publishing one is in the
security log, since it decides what may go through.

## Requests and decisions

| State       | Means                                                                                |
| ----------- | ------------------------------------------------------------------------------------ |
| `pending`   | Waiting on its current step.                                                         |
| `approved`  | Every step approved. The owner, the action's dispatch or the run takes it from here. |
| `rejected`  | An approver rejected it, with a reason.                                              |
| `expired`   | A step's deadline passed and its policy said to reject or stop.                      |
| `stale`     | What it would approve changed: withdrawn, and asked again under the same policy.     |
| `cancelled` | Withdrawn by its requester, or by the change that replaced it.                       |
| `applied`   | Approved and done: the owner or the dispatch confirmed it.                           |

- **One decision per approver per step**, under the request's row lock, so two approvals at once can't both be the
  "first", and a decision on a request that moved on is 409.
- **A comment** comes with every rejection, and may with an approval.
- **Approved isn't done.** A request is `applied` when its owner records that it applied it, so a request approved and
  never applied (the record deleted meanwhile) is visible, never mistaken for done.

## Delegation and reassignment

- **Delegating**: a member names another to decide for them, from a time to a time (away, on leave). Requests that
  reach them in that window go to the delegate as well; either may decide, and a delegate's decision records both
  ("decided by Ada, for Grace"). A delegate must be able to see the subject; one who can't isn't offered it.
- **Scoped later**: a delegation names the policies it covers, or all. The column is there from the start; the
  choice in the product comes with wave 5's approvals that grow
  ([Core and apps](../product/core-and-apps.md#not-now-never-precluded)).
- **Reassigning**: an approver hands a request on to another member who could decide it, or an owner or admin
  reassigns a stuck one, with a reason. Both are in the trail.
- **Chains** don't chain: a delegate's own delegation isn't followed, so a request always lands with someone named.

## Deadlines

- **Each step has a due time**, a duration in calendar time or the workspace's business hours, and reminders before
  it: by default, halfway and an hour before, to approvers who haven't decided.
- **At the deadline, the policy says** (`on_expiry`): `remind` (keep waiting, remind daily: the default), `reject`,
  `fallback` (add the fallback approvers), or `escalate` (wave 5: the approver's manager, through the organization). A
  policy can't approve on expiry: silence never says yes.
- **Timers are jobs** (`automation.approval_deadline`), one per pending step, moved when a step starts and dropped when
  it ends.

## The approval as a workflow step

An `approval` step makes a request about the run's subject under a policy the step names, or approvers it lists
itself (the same shape as a policy's steps), then waits ([waits](workflows.md#waits)):

```json
{
  "key": "sign-off",
  "approval": {
    "policy": "large-discount",
    "on": {
      "approved": [],
      "rejected": [
        {
          "key": "tell",
          "notify": { "members": [{ "expr": "trigger.record.owner_id" }], "type": "automation.approval_rejected" }
        }
      ],
      "expired": []
    }
  }
}
```

The run waits on `approval.decided` for its request, holding no slot. Its output is the outcome, the decisions and
their comments. A run cancelled cancels its request; a request cancelled by hand ends the step as `cancelled`. Being
part of a run, the approval costs nothing more than the run.

## Notifying approvers

Through [notifications](notifications.md), with their own types, each in the approvals category:

| Type                            | To                                                  | Default              |
| ------------------------------- | --------------------------------------------------- | -------------------- |
| `automation.approval_requested` | Each approver of a step as it starts, and delegates | In the app and email |
| `automation.approval_reminder`  | Approvers who haven't decided                       | In the app and email |
| `automation.approval_decided`   | The requester, and earlier steps' approvers         | In the app           |
| `automation.approval_stale`     | Approvers who'd already decided                     | In the app           |

The email links to the request in the product, which shows the snapshot, what changed since if anything, the policy
and its steps, who's decided, and Approve and Reject; on a phone, the same page, and later a push notification whose
buttons open it.

## The trail

- **`approval_events`**, append-only: every request's asked, assigned (with the approvers resolved and how), viewed,
  reminded, delegated, reassigned, decided, stale, expired, cancelled and applied, each with who, when, as whom, and
  the policy's version. The database refuses an update or delete, except a workspace's purge.
- **Events**, public: `approval.requested`, `approval.decided`, `approval.expired`, `approval.cancelled`, so owners,
  workflows, webhooks and the timeline follow them. Each names its subject in `subjects`.
- **The subject's timeline** shows the request and its outcome, from those events, to whoever may see the subject.
- **The security log** records decisions on actions an operation marks as security ones (an access token made under
  a policy, a role granted).
- **Kept** as long as its subject's history is: what was approved stays explainable as long as the record is.

## The tables

Each tenant-owned, `tenant_id` leading its indexes, row-level security enabled and forced:

| Table                      | Holds                                                                                           |
| -------------------------- | ----------------------------------------------------------------------------------------------- |
| `approval_policies`        | Each policy, its draft and current version.                                                     |
| `approval_policy_versions` | A copy of each published version, from `objects`, never updated.                                |
| `approval_requests`        | The request: subject, source, digest, snapshot, requester, policy version, state, current step. |
| `approval_assignments`     | Each step's resolved approvers, delegates included, and their decisions.                        |
| `approval_events`          | The trail.                                                                                      |
| `approval_delegations`     | Who decides for whom, from when to when, for which policies.                                    |

A snapshot holds what the approver is shown: the watched fields and the call's body, restricted fields only for the
approvers who may read them. It's personal data as the record is, erased with it.

## The API

| Operation                                                                        | Does                                                                  |
| -------------------------------------------------------------------------------- | --------------------------------------------------------------------- |
| `GET`, `POST /workspaces/{workspaceId}/approval-policies`, and by ID             | Policies, their drafts and versions, as workflows have.               |
| `GET /workspaces/{workspaceId}/approval-requests`                                | Requests, filtered: mine to decide, mine asked, by subject, by state. |
| `POST /workspaces/{workspaceId}/approval-requests`                               | Asks by hand, for a subject, under a policy.                          |
| `GET .../approval-requests/{requestId}`                                          | One request: its snapshot, steps, decisions and trail.                |
| `POST .../approval-requests/{requestId}/decisions`                               | Approves or rejects, as the signed-in approver or their delegate.     |
| `POST .../approval-requests/{requestId}/reassignments`, `.../cancellations`      | Hands it on; withdraws it.                                            |
| `GET`, `PUT`, `DELETE /workspaces/{workspaceId}/approval-delegations/{memberId}` | A member's delegation: their own, or any, for owners and admins.      |

IDs are TypeIDs: `approval`, `approvalpolicy` and `delegation`. Deciding takes a person: a session or a person's token,
never a workspace token or an installation's, so no bot approves anything. An agent may ask; it can't decide.

## What we need from the other designs

| From                          | What                                                                                                                                                                                                                                                               |
| ----------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Objects and fields            | A status field's transitions declaring a policy; a record's pending transition, set by its owner; `record.approval_requested`; the owner following `approval.decided`. A definition kind, `approval_policy`, in configuration revisions.                           |
| [Permissions](permissions.md) | Roles and teams resolved to members; the [readable check](permissions.md#the-record-level), asked of the subject's owner for approvers and delegates; permissions [declared as conflicting](permissions.md#whats-kept-for-later), for segregation of duties later. |
| The event spine               | Public `approval.*` types; the owner's follower; actor kinds for agents and workflows.                                                                                                                                                                             |
| The AI service                | The AI policy naming the tools that need approval, and calling them as actions that answer 202.                                                                                                                                                                    |
| Notifications                 | The four types above, and the approvals category.                                                                                                                                                                                                                  |
| Tenants                       | Business hours on the workspace, for deadlines; later, the organization's reporting lines for `manager` rules and escalation.                                                                                                                                      |
| Identity                      | Step-up, for policies that ask for a recent second factor.                                                                                                                                                                                                         |

## Proof

Against real Postgres through the pooler, two workspaces in each:

| Test              | Shows                                                                                                                          |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Pinned            | A watched field changed after the request makes it stale; one that isn't watched doesn't.                                      |
| The digest        | An approval for one call can't run another, nor run twice.                                                                     |
| Self-approval     | A requester is never an approver; a step left with no one goes to the fallback.                                                |
| Racing decisions  | Two approvers at once on an `any` step: one decides it, the other is 409.                                                      |
| Delegation        | A delegate decides inside the window and not outside it; the trail names both.                                                 |
| Deadlines         | A deadline rejects, falls back or reminds as its policy says; it never approves.                                               |
| The owner applies | An approved stage move is applied once, from a replayed event too; a deleted subject leaves the request approved, not applied. |
| Tenancy           | Another workspace's request is 404; an approver in one workspace sees nothing of another's.                                    |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design approvals`: this page.
2. `feat(automation)`: policies and their versions, requests by hand, steps and approvers by member, role and team,
   decisions, the trail and its events, the API.
3. `feat(automation)`: the `approval` step in workflows.
4. `feat(automation)`: deadlines, reminders, delegation and reassignment, with notifications.
5. `feat(objects)`: stages that need approval, with the owners' side, alongside the first status field.
6. `feat(server)`: actions that need approval: the 202, the stored call, dispatch with the approval, and the AI
   policy's tools.
7. `feat(app)`: the approvals inbox, the request's page, policies in settings.

## Decided, and when to revisit

| Question                        | Decision                                                                   | Revisit when                                                                 |
| ------------------------------- | -------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| Who applies an approved change? | The owner, or the action dispatched again as its requester.                | Never cheaply: a request that changes records itself bypasses the owner.     |
| Stale approvals?                | Withdrawn when a watched field changes.                                    | Policies need "approved stays approved" for some fields: then per field.     |
| Approving from email?           | No: a link to the product, signed in.                                      | A signed, single-use approval link proves as safe as a session.              |
| Silence?                        | Never approves.                                                            | Never.                                                                       |
| Self-approval?                  | Never, by default; only stricter.                                          | Small workspaces with one owner need it: then an owner may allow it, logged. |
| Delegation scoped?              | One window, all approvals now; scoped with wave 5.                         | Wave 5's approvals that grow.                                                |
| Metered?                        | No: approvals are on every plan; a workflow's approval is part of its run. | Never, for approvals alone.                                                  |
