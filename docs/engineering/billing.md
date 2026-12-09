---
title: Billing and entitlements
description: >-
  How an install bills its workspaces, or doesn't: the two modes, their settings, entitlements, the payment provider
  and its webhook, the operator's override, how an invoice comes to max($25, usage), and what's left to build.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Billing is configuration. An install bills its workspaces only when it's set up to, and nothing in the code checks a
plan: every check asks a workspace's **entitlements**, which come from one catalog. Where the install doesn't bill,
every workspace is entitled to everything, and nothing says a word about plans. The public terms are in
[Pricing](../product/pricing.md); this page is how they're built.

## The two modes

| `BILLING_PROVIDER` | What it means                                                                                                                                         |
| ------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| `none`             | No billing. No plans, no caps, no allowances: every workspace is unlimited. The API lists no plans (`GET /plans` is `[]`), and workspaces carry none. |
| `stripe`           | Billing through Stripe. Every workspace is on Free or Pay as you go, and Free's caps apply. Needs `STRIPE_SECRET_KEY` and `STRIPE_WEBHOOK_SECRET`.    |

It fails closed, as every setting does: outside `APP_ENV=local`, `BILLING_PROVIDER` must be set, `none` included, so
billing is never on or off because nobody said. With `stripe`, both keys are required; they're checked only for being
set, never printed. Locally, unset is `none`. A self-hosted install sets `none` and never thinks about it again.

| Setting                 | What it takes                                                                                                  |
| ----------------------- | -------------------------------------------------------------------------------------------------------------- |
| `BILLING_PROVIDER`      | `none` or `stripe`. Required outside local.                                                                    |
| `STRIPE_SECRET_KEY`     | The account's secret key (`sk_live_…`, `sk_test_…` on staging). A secret. Required with `stripe`.              |
| `STRIPE_WEBHOOK_SECRET` | The webhook endpoint's signing secret (`whsec_…`). A secret. Required with `stripe`.                           |
| `STRIPE_API_URL`        | Where Stripe's API is called, for stripe-mock in tests and locally (`make up` runs it). Unset everywhere else. |

The app learns which mode it's in from the API, never from a setting of its own: `GET /plans` lists the plans the
caller may choose for a new workspace, and lists none where the install doesn't bill; each workspace carries `plan`
only where it does. Both are in the API's reference.

**Moving between modes is safe.** Nothing is deleted either way. Turned on, every existing workspace is on Free (the
migration's default), and someone who already owns several keeps them: the one-Free rule is checked only when a
workspace is made, moves to Free, or gains an owner. A workspace over a cap keeps everything and everyone, and only
can't add more until it's under the cap or on Pay as you go. Turned off, every workspace is unlimited again, and its
plan waits, unread, for billing to come back.

## Entitlements

[`internal/entitlements`](../../internal/entitlements) is the one source of truth: the **catalog**
(`catalog.go`) holds the plans, the limits each sets, the meters with their allowances and graduated rates, and the
markups. It grows by data: a new limit or meter is a row there, and nothing else changes shape.
`go generate ./internal/entitlements` (in `make generate`) writes the web apps' copy, `web/config/pricing.json`, which
a test keeps current; the pricing page, its estimator and the app's plan choice read their numbers from it
(`@harbinger/config/pricing`), so what's printed is what's charged.

`entitlements.For` decides what a workspace may do, in this order:

1. Billing off, or a complimentary `unlimited` grant: **unlimited**, nothing capped.
2. A complimentary `pay_as_you_go` grant: Pay as you go's limits, with nothing billed past the allowance.
3. Pay as you go, active: Pay as you go's limits; usage past the allowance is billed.
4. Pay as you go **pending**, waiting for its card: just enough to add one (`entitlements.Waiting`). Its owner alone,
   no automations, no allowance of any meter, so nothing metered runs and nothing is billed, and Free's rate limit.
5. Anything else, Free and a plan it doesn't know: Free's limits; usage past the allowance pauses.

Every check asks the entitlements, never the plan: `Allows("members", n)`. Today that's the member cap, checked as
someone is invited (members and open invitations counted, under a lock on the workspace's members) and as an invitation
is accepted (members alone). `GET /workspaces/{workspaceId}/entitlements` shows a workspace's members, so the app can
say how many seats are left.

## Plans

- **Free**, one per person, counted by ownership, never by membership. It's checked as a workspace is made, as a
  workspace moves to Free, and as someone is made an owner (by role or by invitation): each is refused when someone
  would own a second. A complimentary workspace isn't on Free, whatever its plan says, so it doesn't count.
- **Pay as you go** needs a payment method on file. Chosen without one, a workspace is **pending**: it isn't billed,
  isn't counted as a Free workspace, and has only what it takes to add a card, so making pending workspaces is never a
  way to Free's capacity around its one per person. The app says so on every page of it: add a card to start. The
  provider's word that the card is saved makes it active.
- Making a workspace with no plan named (an older client, the API used directly) gives Free where it's open to you,
  else Pay as you go pending. Naming a plan where the install doesn't bill is refused (422), never ignored.

A workspace's plan lives in tenants (`tenants.workspaces.plan`, `plan_status`, `complimentary`), since the one-Free
rule is about ownership, which is tenants'. The billing service keeps the provider's side, the customer and the card
(`billing.accounts`, one row a workspace, under row-level security), and moves the plan through tenants' client
([how services talk](architecture.md#how-services-talk-to-each-other)). Every move is in the workspace's security log
(`workspace.plan_changed`, `workspace.payment_method.added` and `.removed`).

## The payment provider

[`services/billing`](../../services/billing/README.md) talks to the provider through one interface, `Provider`: make
the customer, start a hosted page to add a card, make a card the default, detach a card, delete the customer, and read
a signed event.
Stripe's implementation (`stripe.go`) uses stripe-go; a test provider stands in for it in the API's tests, and
stripe-mock answers the Stripe implementation's own.

**Adding a card** never touches a card number. The owner's request (`POST /workspaces/{workspaceId}/payment-method-setups`)
makes the workspace's customer once (idempotent by the workspace's ID) and a Checkout session in setup mode, which
comes back to a path on the app. The workspace stays pending until the provider says otherwise.

**The webhook**, `POST /billing-events` on the API, is public and checked by signature alone, over the body's bytes
as sent, before anything reads them: an event whose signature, timestamp (five minutes' tolerance) or payload doesn't
match `STRIPE_WEBHOOK_SECRET` is refused, 400, whatever its body, so someone who can't sign learns nothing of what an
event looks like. The workspace an event is about comes from the provider's own metadata, and the customer must be the
one billing stored for it, so a forged event can't move another workspace. Handling is idempotent by state, not by
event ID: the same event twice leaves things as once. Events acted on:

| Event                     | What happens                                                                                                |
| ------------------------- | ----------------------------------------------------------------------------------------------------------- |
| `setup_intent.succeeded`  | The card is saved, made the customer's default, and any card before it detached. Pay as you go, active.     |
| `payment_method.detached` | Where it's the card on file: forgotten, and the workspace moves to Free, or to pending where Free is taken. |

Every other event is acknowledged and ignored.

**A late or replayed setup never displaces a newer card.** Two guards, either enough alone:

- **Still attached.** The provider is asked for the setup's payment method, and it's believed only while that method
  is still the setup's customer's. A card replaced or removed since was detached, so its event changes nothing.
- **Not older than the card on file.** `billing.accounts.payment_method_at` keeps when the provider made the setup
  behind the card on file, by the provider's clock, and keeps it when the card comes off. A setup made no later than
  that one is ignored: an older setup's event arriving late, or the last setup's again after its card was removed.

Two setups' events at once settle the same way. The decision and the write are one short transaction under the
account's lock, which tells tenants of the plan inside it, so a removal can't land between them. The provider is
called only after it commits: the replaced card is detached, and the card on file is made the default by reading
what's on file, setting it, and reading again until it held still across the call. The last to finish has read the
latest card, so the default ends as the card on file. A call that fails answers the event 500, and the provider's
retry comes through the same way.

**Removing a card** (`DELETE /workspaces/{workspaceId}/payment-methods/{paymentMethodId}`, owners) holds the account's
lock throughout, and checks the card is still the one on file. It moves the workspace to Free first, and is refused,
keeping the card, when an owner already has a Free workspace: they move one of them first. Then the card is detached
at the provider. If that fails, the workspace goes back to Pay as you go with its card on file, and the request fails,
to be tried again: a workspace is never on Free with a card kept. Only then is the card forgotten.

**Deleting a workspace** deletes its customer at the provider, which takes every card with it, and its account, so
nothing of it is charged again. tenants tells billing through billing's client (`POST /forgotten-workspaces`, an
internal endpoint) before the deletion commits, so a failure keeps the workspace, to be deleted again, and before it
takes the members' lock, since billing holds its account's lock while it moves a plan, which takes the members' lock.
A card whose setup finishes after its workspace is gone is detached when its event arrives, and the event is answered 204.

### Setting it up in Stripe

For each environment, in its own Stripe account or mode (test mode for staging):

1. Add a webhook endpoint at `https://api.<domain>/billing-events`, sending `setup_intent.succeeded` and
   `payment_method.detached`.
2. Set the API's secrets: `fly secrets set STRIPE_SECRET_KEY=… STRIPE_WEBHOOK_SECRET=… -a harbinger-<env>-api`, the
   second the endpoint's signing secret.
3. Set `BILLING_PROVIDER = "stripe"` in the environment's `api.fly.toml`, and deploy.

## The operator's override

An install's operators can grant a workspace capacity without payment: `complimentary`, `pay_as_you_go` or
`unlimited`. It's never the workspace's to set, and it isn't a plan anyone can choose, so it's not on the pricing
page. It's set by a command run beside the database, on a Machine:

```sh
harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none
```

Each grant and its removal is in the workspace's security log (`workspace.complimentary_granted` and `_removed`), with
no person as the actor. Nothing is billed while a grant stands. Taking a grant back from a workspace on Free makes it
count toward its owners' one Free workspace again, checked as a move to Free is, under the same locks: where an owner
has another on Free already, it moves to Pay as you go pending instead, and the command prints the plan it's left on.

## Billing correctly

The design every invoice follows. [`entitlements.Bill`](../../internal/entitlements/bill.go) is the arithmetic, exact
(rational numbers, never floats), and its tests are the worked examples below.

**A month is max($25, usage).** Each period is billed as a **$25 fee, in advance, plus a $25 credit grant that
applies to metered prices only**: the provider's credit grants can be scoped to metered prices, so the credit never
pays the fee itself. Usage past the free allowance is billed in arrears on the metered prices, and the credit covers it
first. The total is $25 + usage − min(usage, $25), which is max($25, usage), never both.

- **Usage is priced from the catalog**: each meter graduated, each step at its own rate, rounded to the cent once per
  meter, half up. The provider's prices are made from the same catalog, so a test can compare them.
- **Our meters are the source of truth.** We count usage ourselves and report it to the provider's meters, each report
  with an identifier, so a retry never counts twice.
- **Spend caps are ours to enforce.** A cap under the minimum counts as the minimum. Reaching it pauses metered
  usage, as Free's ceiling does; the provider only ever bills what we reported.
- **Periods start when the card goes on file**, a whole month each, with nothing prorated. Removing the card ends the
  period then: it's billed max($25, the usage so far), the fee already paid and not refunded.

| Month                                    | Usage      | Billed     |
| ---------------------------------------- | ---------- | ---------- |
| Nothing past the allowance               | $0         | $25        |
| 11,000 emails: 10,000 past the allowance | $10        | $25        |
| 41,000 emails                            | $40        | $40        |
| 150,000 emails, across a tier's edge     | $139.20    | $139.20    |
| The same, under a $100 cap               | capped     | $100       |
| The pricing page's small team            | about $7   | $25        |
| The pricing page's growing team          | about $50  | about $50  |
| The pricing page's large company         | about $375 | about $375 |

**Reconciliation**, daily: our count for each workspace's open period against the provider's meter summaries, and the
next invoice's preview against `Bill` on our count. A difference is reported and corrected by an adjustment, never
silently.

**When a payment fails**, the provider retries (its smart retries, about two weeks). For those two weeks the
workspace keeps Pay as you go and its owners are emailed; after them, it moves to Free's caps, with nothing deleted,
until a card works again. Paid and failed invoices come by the same webhook.

## What's left

Built: the modes and their settings, the catalog and entitlements, the plans and the one-Free rule, the Free member
cap, the operator's override, the provider seam with Stripe's implementation and its webhook, the plan choice on a new
workspace, the Billing page, and the invoice arithmetic. Left, each listed in [Before real users](go-live.md#billing):
metering, reporting usage, the subscription and its credit grant, spend caps, invoice and payment-failure webhooks,
reconciliation, usage emails, and the other limits each plan prints.
