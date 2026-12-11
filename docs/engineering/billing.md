---
title: Billing and entitlements
description: >-
  How an install bills its workspaces, or doesn't: the two modes, their settings, entitlements, the payment provider
  and its webhook, the operator's override, how an invoice comes to max($25, usage), deals, and what's left to build.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Billing is configuration. An install bills its workspaces only when it's set up to, and nothing in the code checks a
plan: every check asks a workspace's **entitlements**, which come from one catalog. Where the install doesn't bill,
every workspace is entitled to everything, and nothing says a word about plans. The public terms are in
[Pricing](../product/pricing.md); this page is how they're built.

## The two modes

| `BILLING_PROVIDER` | What it means                                                                                                                                                                                                                                                        |
| ------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `none`             | No billing. No plans, no caps, no allowances: every workspace is unlimited. The API lists no plans (`GET /plans` is `[]`), and workspaces carry none. Usage is still counted, and owners see what the month would cost ([a workspace's month](#a-workspaces-month)). |
| `stripe`           | Billing through Stripe. Every workspace is on Free or Pay as you go, and Free's caps apply. Needs `STRIPE_SECRET_KEY` and `STRIPE_WEBHOOK_SECRET`.                                                                                                                   |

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

An install's operators can grant a workspace capacity without payment: a complimentary grant, `pay_as_you_go` or
`unlimited`. It's never the workspace's to set, and it isn't a plan anyone can choose, so it's not on the pricing
page. Each grant has a reason, an optional end it lapses at on its own, and the operator who made it; it's made from
[the operators' console](operators.md#complimentary-capacity), or by a command run beside the database, on a Machine:

```sh
harbinger complimentary <workspace ID> pay-as-you-go | unlimited | none --reason "<why>" [--until 2027-06-30]
```

Each grant, change, ending and lapse is in the workspace's security log (`workspace.complimentary_granted`,
`_changed`, `_removed` and `_lapsed`) and in the operator log, with its reason. Nothing is billed while a grant stands.
Ending a grant on a workspace on Free, or its lapsing, makes it count toward its owners' one Free workspace again,
checked as a move to Free is, under the same locks: where an owner has another on Free already, it moves to Pay as you
go pending instead.

## Billing correctly

The design every invoice follows. [`entitlements.Bill`](../../internal/entitlements/bill.go) is the arithmetic, exact
(rational numbers, never floats), and its tests are the worked examples below.

**A month is max($25, usage).** Each period is billed as a **$25 fee, in advance, plus a $25 credit grant that
applies to metered prices only**: the provider's credit grants can be scoped to metered prices, so the credit never
pays the fee itself. Usage past the free allowance is billed in arrears on the metered prices, and the credit covers it
first. The total is $25 + usage − min(usage, $25), which is max($25, usage), never both.

- **Usage is priced from the catalog**: each meter graduated, each step at its own rate, rounded to the cent once per
  meter, half up. The provider's prices are made from the same catalog, so a test can compare them.
- **Our meters are the source of truth.** We count usage ourselves, in [the usage ledger](#the-usage-ledger), and
  report it to the provider's meters, each report with an identifier, so a retry never counts twice. The counting is
  built; the reporting isn't yet.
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

## The usage ledger

Every workspace's usage is counted, in either mode, in billing's ledger, `billing.usage_events`: tenant-owned, under
forced row-level security, append-only: an event is removed only by [retention](compliance.md#retention-and-legal-hold),
once it's past its minimum as a tax record and no legal hold keeps it.

- **A row is an event, a measurement, never money**: its meter, its quantity in the meter's raw measure (requests,
  emails, tokens), exact as `numeric`, its **dimensions** (what its price may vary on, such as the model: `jsonb`, a
  string to a string, at most 8), when it happened, and its recorder's **identifier**. The primary key is the
  workspace, the meter and the identifier, and a row already there is left as it is (`ON CONFLICT DO NOTHING`): the
  same identifier twice counts once, however often a retry sends it.
- **A month's usage** is the sum of its events whose time falls in it, by meter and dimensions. Nothing is aggregated
  ahead: the sum is the count, and an index on the workspace and the time keeps it quick.
- **Rating** turns it into the catalog's meters when the month is worked out (`rating.go`). A meter the catalog prices
  per unit of what it counts is its own sum. AI, priced per dollar of model cost, is recorded as tokens, a meter a
  kind (`ai_input_tokens`, `ai_output_tokens`, `ai_cache_read_tokens`, `ai_cache_write_tokens`), each event's model a
  dimension, and rated into the `ai` meter: each model's tokens of each kind at its published price per million then,
  its long-context price for a prompt marked long. The prices are the model registry's, which the `ai` service keeps
  and answers billing with through its client: one place a price is kept, the installation's own models' included.
  Exact throughout, rounded once, to the cent, by the invoice. Tokens on a model with no price now aren't rated, never
  as if free: the month leaves them out and says so (its meter's `unrated`), the log reports the model as an error,
  and the tokens are kept, rated once the model has its price again. `ai` itself is never recorded.
- **Recording goes through one seam**: billing's client, `Record` (`POST /usage-events`, internal), from any service
  or the platform, in process or remote. A service never writes the ledger itself, and a future app meters through
  the same call. A meter billing doesn't take (one the catalog doesn't have, or `ai`, which is only rated), a quantity
  that isn't a plain non-negative decimal, or dimensions that aren't the meter's (a token without its model) is 422.
- **Something used now and then** (an email, a run, an envelope) is recorded as it happens, its identifier one it
  already has: the message's ID, the run's.
- **AI** is recorded a model call at a time, by the `ai` service: each call of the workspace's own work, as its
  tokens, an event a kind it used, on its model, each with the call's ID as its identifier. The call and a job to
  record it commit together, and the job retries until billing answers, so a call is never lost nor counted twice
  while billing is out of reach ([the assistant](assistant.md#what-it-costs)).
- **Requests** are too many to record one at a time. The edge counts each request acting in a workspace by a token or
  an app, the REST API's or an MCP tool call's, in memory (`internal/metering`'s tally), and every 10 seconds records
  each workspace's count as one event with an identifier made for the batch. A batch that fails is kept, its
  identifier with it, and sent again, so it's never counted twice nor lost while billing is out of reach; the last
  batch is recorded as the process stops. The app's own requests, a person's session in a browser, aren't API usage
  and aren't counted.
- **Amounts held** (records, storage, audit history past 90 days) are readings, not events: their recorder will
  record one reading a day, its identifier the meter and the date, and their month is the mean of its days' readings,
  the latest carried to the month's end.
- **Deleting a workspace** deletes its ledger with it (`Forget`), and isn't done while a legal hold is in force.

What's counted today, and what reads zero:

| Meter                      | Counted                                                                    |
| -------------------------- | -------------------------------------------------------------------------- |
| API and MCP requests       | Yes, by the edge, as above.                                                |
| Notification email         | Not yet: nothing sends notification email. Account email is never counted. |
| Records                    | Not yet: no module keeps records.                                          |
| File storage               | Not yet: workspaces keep no files. Avatars are people's, not workspaces'.  |
| Automation runs            | Not yet: automations aren't built.                                         |
| Audit history past 90 days | Not yet: keeping history past the included 90 days isn't offered.          |
| Envelopes for signature    | Not yet: signing isn't built.                                              |
| AI                         | Yes, by the `ai` service: its tokens, by model, at the models' prices.     |

A meter not counted yet reads zero, and says why: never a number made up. Each one's recorder comes with what it
measures, and adds it to `billing.Counting`.

## A workspace's month

`GET /workspaces/{workspaceId}/billing-periods/current`, for its owners, works out the month so far from the ledger,
in both modes, with the same arithmetic an invoice uses (`entitlements.Bill`):

- **On Free**, each meter against its allowance as a ceiling: what's left, how far past it the usage went, and what
  the ceiling would pause, now or, at this pace, by the month's end.
- **On Pay as you go**, the invoice so far and projected: each meter's line (the allowance used, the part past it and
  what that comes to), the usage, the $25 fee, the credit it spent, and the total, max($25, usage), within the spend
  cap. Until spend caps are kept, the cap is a new workspace's, $100.
- **The projection** is the pace so far over the whole month: the usage times the month's length over the time gone,
  counting at least a day gone, so a month's first hours don't project a burst across it.
- **Each limit** on each plan, with where the workspace stands where its use is counted (members, open invitations
  included), and whether the plan's check would let one more in. That's the enforcement's own question
  (`entitlements.For` and `Allows`, on tenants' count, through its client), never a copy of the rule.
- **The month** is the calendar's, in UTC, until the subscription is built; then a paying workspace's is its period.

Where the install doesn't bill, it says so (`billing` is `off`): nothing is charged, and it's what the month would
cost if billing were on. The workspace's Billing page shows it to its owners in either mode, headed "Billing is off:
this is what this month would cost" or "This month so far", and so does `harbinger billing preview --workspace <ID>`
for operators, on a Machine. A complimentary grant is shown with it, and when it lapses: nothing is billed while it
stands.

## Deals

This is a design: nothing of it is built. A **deal** is a workspace's own terms over the published ones, for a
reason: founding customers first, then the [programs](../product/pricing.md#programs) the pricing page promises, then
Enterprise commitments. It changes what a workspace is billed and how much it may use, through the same rating every
invoice goes through, and never through a plan.

### The patterns

Custom terms in usage-billed software come in a handful of shapes. Each is a rule over a price someone could check:

| Pattern                          | What it is                                                                                               | Here                                                                            |
| -------------------------------- | -------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- |
| A percentage off                 | Usage costs a fraction less, forever or for some months.                                                 | Yes: on platform meters only, never under cost.                                 |
| A price ceiling (grandfathering) | Rates as they were on a date: a later rise doesn't apply.                                                | Yes: rises never apply, falls always do.                                        |
| A bigger allowance               | More of each meter free each month.                                                                      | Yes: a multiple of the catalog's, for some months or always.                    |
| Granted credits                  | An amount the workspace's usage draws down, once or each month, that may expire.                         | Yes: a ledger, never a counter, metered usage only.                             |
| A different platform fee         | The monthly minimum, and its credit, at another amount, or none.                                         | Yes.                                                                            |
| A custom rate card               | Rates negotiated for one customer.                                                                       | No ([why](#the-founding-offer-and-the-rules-around-deals)).                     |
| A contract, invoiced             | A commitment for a term, paid on invoice, its usage drawing it down at published rates, overage past it. | Later: Enterprise, as [Pricing](../product/pricing.md#enterprise) describes it. |

### Terms, templates and deals

A deal's terms come from a fixed vocabulary, a Go type in `internal/entitlements` beside the catalog, never code per
customer:

```json
{
  "usage_discount_percent": "50",
  "usage_discount_months": 24,
  "rate_ceiling": true,
  "allowance_multiple": "2",
  "allowance_months": 24,
  "minimum_usd": "25",
  "credit_usd": null,
  "credit_every": null,
  "credit_expires_months": null,
  "months": null
}
```

Every field is optional; `null` is the published term. `months` is how long the deal lasts, `null` for as long as the
workspace does. A discount or allowance with months of its own ends sooner, and the rest carries on.

- **A template** (`billing.deal_templates`, global) is a named offer: its key (`founding`), its name ("Founding
  customer"), the words owners read, whether it's a published program or a contract, and who may have it (at most so
  many workspaces, offered until a date).
- **Its versions** (`billing.deal_template_versions`, global) hold the terms, and never change once published: editing
  the terms publishes a new version, for new deals; a deal already made keeps the version it was made with.
- **A deal** (`billing.deals`, tenant-owned, under row-level security) is one workspace's: the template's version, when
  it starts and ends, the catalog version its ceiling is at where the terms set one, who applied it and why, the owner who
  accepted it and when, and when, why and by whom it ended early.

A workspace has at most one deal in force. Deals don't stack: an offer combining two is a template of its own, so what
a workspace pays never depends on the order two discounts were applied in. A complimentary grant wins over a deal:
nothing is billed while one stands, and the deal waits, its months still counting.

**A founding customer is a template**, `founding`, whose terms are
[below](#the-founding-offer-and-the-rules-around-deals). Nothing in the code knows the word: a program, a partner's terms or an
Enterprise contract is the same tables with other rows.

### Rating, in one order

[`entitlements.Bill`](../../internal/entitlements/bill.go) takes the period's usage, the catalog version and the
deal's terms, and works the month out, exact, in this order:

1. **Allowance.** Each meter's allowance is the catalog's, times the deal's multiple while it lasts.
2. **Rates.** Each meter's usage past its allowance, graduated at the period's catalog. With a rate ceiling, the meter is
   rated at the ceiling's version too, and the lower of the two is taken: a rise never reaches it, a fall always does.
3. **Rounding**, to the cent once per meter, half up, as now.
4. **Discount.** A platform meter's amount, less the deal's percentage, rounded once, and never below what the meter
   costs us at those volumes (the amount over its markup). Pass-through meters, AI and email, are never discounted:
   they're priced at cost plus 40%, so half off would sell them under cost.
5. **The minimum.** The month is max(minimum, usage): the deal's minimum where it sets one, else $25, as a fee in advance
   and a credit of the same amount for metered usage only.
6. **Credits.** Granted credits pay what usage is left past the minimum's credit, the one expiring soonest first,
   metered usage only, never the fee.
7. **The spend cap** applies to what the workspace pays after all of that: a discount means more usage before the cap,
   never a cap the deal ignores. A cap under the deal's minimum counts as the minimum.

Each period records the catalog version and the deal's terms version it was rated by, so any invoice can be worked out
again from what it says it used. `Bill`'s tests are worked examples, one or more for each step, with deals: a founding
workspace's month, a discount meeting its cost floor, a ceiling across a rise and a fall, a credit expiring mid-period.

### Reported to Stripe, idempotently

Our rating is the source of truth; the provider only ever bills what we tell it, and reconciliation checks it did.

- **Allowances** need nothing at the provider: we report only usage past the workspace's allowance, the deal's
  included, so a bigger allowance is a smaller report.
- **Rates**: each catalog version is its own set of prices at the provider (a price never changes there either). A
  workspace's subscription has the prices of the version it's rated at, meter by meter; a ceiling keeps a meter on its
  ceiling version's price until a newer one is lower.
- **Discounts** are a negative line on the period's invoice, the amount `Bill` worked out, named for the deal
  ("Founding customer: 50% off platform usage"), added while the invoice is a draft, with an idempotency key from the
  deal and the period, and found by its metadata before it's added, so a retry or a second webhook never adds two.
  The provider's own coupons would round and order differently from `Bill`, and reconciliation would chase the
  differences forever.
- **Credits** are the provider's credit grants, scoped to metered prices, expiring as the terms say, each made with our
  grant's ID as its idempotency key; our ledger (`billing.credit_entries`, append-only: a grant, each draw-down,
  expiry, a void) is the balance, and the provider's is checked against it.
- **A different minimum** is the fee's price at that amount, and a credit grant of the same.

**Reconciliation** compares the invoice's preview, its discount line included, with `Bill` on our count, the period's
catalog version and the deal's terms, daily and once more before the invoice finalizes. A difference is reported and
corrected by an adjustment, never silently, as now.

### When list prices change

The catalog becomes versioned: each version effective from a date, the old ones kept in the code, since periods
already billed cite them.

- **A rise** is announced to every paying workspace's owners at least 30 days before it applies, and reaches each from
  its first period after the date. A deal with a rate ceiling never gets it.
- **A fall** reaches every workspace from its next period, those with a ceiling included: rates follow cost.
- **A new meter** has no ceiling, so it's at its rate for everyone; a ceiling covers the meters there were.
- **A smaller allowance** is a rise, and a ceiling covers it too.

This is what grandfathering means here, and it's honoured by construction: the ceiling's version is a row the deal
points to, and `Bill` takes the lower of two rates.

### Offered, accepted and honoured

1. **Offered.** An operator with the billing role applies a template's current version to a workspace from
   [the console](operators.md#a-workspace), with a reason, confirmed with their key. It's an offer until an owner
   accepts it, and nothing changes until then.
2. **Accepted.** The workspace's owners see the offer on their Billing page, with the terms in the template's words and
   a link to the published program, and one accepts it. The acceptance is recorded with the version accepted: the
   terms the workspace agreed to are exactly those it's rated by.
3. **Honoured.** A deal ends when its terms say, or when the workspace is deleted; never by a change to the template,
   the catalog or the plan. Ending one early needs an owner's agreement, or an admin's reason (fraud, the program's
   terms broken), and its owners are told. A move to Free keeps it, waiting; ownership changing hands keeps it: a deal
   belongs to the workspace.

### What owners see

- **Their Billing page**: a "Your terms" card with the deal's name, its terms in plain words, when it started and when
  it ends (or "for as long as this workspace exists"), and what it saved this period. The estimate there uses them.
- **Their invoices**: the usage at the published rates, then the deal's line taking its amount off, so the published
  price and the difference are both on the page.
- **Their security log**: `workspace.deal_applied` (offered), `_accepted`, `_changed`, `_ended`, `_lapsed`, and
  `workspace.credit_granted`, with the operator as who acted.

### Its record

Templates and their versions, published by an admin, approved by a second where the install asks for two people
([two people](operators.md#two-people)), are in the operator log (`deal_template.published`). Every deal and credit
is in the operator log, with the operator's reason, and in the workspace's security log. Deals over the install's
threshold, and credits over it, need a second operator's approval.

### The founding offer, and the rules around deals

1. **Founding customers never pay more than launch prices, for life, and get twice the allowance for 24 months.** The
   `founding` template: a ceiling on each meter's rates at the catalog version in force when the deal starts, for as
   long as the workspace exists, and each meter's allowance doubled for its first 24 months. The $25 minimum stays.
   It's offered to the first 100 workspaces that start Pay as you go before a published date, and printed on the
   pricing page.

   It's a ceiling, never a fixed price: each meter is rated at the lower of the ceiling and the current rate, so a cut
   always reaches a founding customer and a rise never does. That's why it can last for life: it costs us only if our
   prices rise, and our costs per unit fall over time. What costs us real capacity, the doubled allowance, ends. When a
   meter is retired for a new one, the ceiling carries to its successor at the price the catalog version mapping them
   sets, never higher than the old meter's ceiling for the same usage.

2. **Programs are published, never private.** Founding, startup, non-profit, education and open-source terms are each
   on the pricing page, the same for everyone who qualifies; no customer gets terms for negotiating harder. So there's
   no custom rate card, ever: a customer who needs a fixed bill buys an Enterprise commitment at the published rates.
3. **Discounts never reach pass-through.** AI and email are resold at cost plus 40%; a discount there sells below cost.
4. **A deal belongs to the workspace**, kept through a move to Free and a change of owner: transfers are how businesses
   reorganize, not how they game an offer.
5. **Owners accept a deal before it applies**, so the terms on record are the ones agreed. A credit granted as an
   apology needs no acceptance.

## What's left

Built: the modes and their settings, the catalog and entitlements, the plans and the one-Free rule, the Free member
cap, the operator's override, the provider seam with Stripe's implementation and its webhook, the plan choice on a new
workspace, the Billing page, the invoice arithmetic, the usage ledger with the requests meter counted, and a
workspace's month on the Billing page and by command. Left, each listed in [Before real users](go-live.md#billing):
the other meters' recorders as what they measure is built, reporting usage, the subscription and its credit grant,
spend caps, invoice and payment-failure webhooks,
reconciliation, usage emails, and the other limits each plan prints. Designed and left, in [Open work](open-work.md):
the rest of [the operators' console](operators.md), and [deals](#deals).
