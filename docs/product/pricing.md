---
title: Pricing
description:
  "How Harbinger Cloud is priced: Free, the monthly allowance as a ceiling, or pay as you go, $25 a month that is all
  usage credit, then usage at cost times a printed markup."
kind: reference
owner: "@syntaqx"
reviewed: 2026-12-09
---

Harbinger Cloud is priced close to cost, at our cost plus a markup we print, on two plans that differ only in capacity,
never in features. There are no seats. Every workspace, on either plan, has every feature: single sign-on, SAML,
two-factor authentication, SCIM, roles, approvals, the audit log, the API and MCP, integrations and every Harbinger app. Free
holds up to three members; pay as you go has no limit, and is never priced per seat. The public pricing page shows the
same model; its numbers, the plans and the packages live in `web/www/lib/pricing.ts`.

None of the billing is built yet: this is the model the product will keep. Where a term below needs work before Cloud
can keep it, [What's still to build](#whats-still-to-build) lists it.

## The free allowance

Every workspace gets this every month, on either plan.

| Allowance               | Free every month    |
| ----------------------- | ------------------- |
| Records                 | 25k                 |
| File storage            | 1 GB                |
| API and MCP requests    | 250k                |
| Automation runs         | 1k                  |
| Notification email      | 1k                  |
| Audit log history       | 90 days             |
| AI                      | $0.50 of model cost |
| Envelopes for signature | 25                  |

Account email (sign-in codes, invitations, security notices) is always free and never counts against anything. An
envelope is one document sent for signature through Harbinger's own [signing](universal-capabilities.md#documents),
however many people sign it. Signing has no per-seat fee, and every signer, the audit trail, templates and the API are
included; only envelopes past the allowance are metered.

Setup and help conversations with the assistant ([Ask](../engineering/assistant.md)) are free too: getting a workspace
set up, and asking how Harbinger works, are free on every plan, never count against the AI allowance, and keep working
past Free's ceiling. They're rate limited per person and per workspace, against abuse, never metered. They run on the
same model for every workspace, whatever its plan: the installation's setup model, a fast one.

## The plans

### Free

The free allowance, as a hard ceiling. No card, and nothing is ever billed.

When a workspace reaches the ceiling, metered usage stops until the month turns over: what would go past it (new
records and files, automation runs, notification email, envelopes sent for signature, AI) pauses. Nothing is deleted.
Reading, editing and exporting what's there keep working, documents already signed included. Setting up billing moves the workspace to pay as you go, and it carries on at once.

A person can own one Free workspace. The limit counts workspaces an account **owns** on Free, never ones it belongs
to: anyone can be invited to any number of workspaces, Free or pay as you go. A second workspace someone makes starts
on pay as you go. If ownership of a Free workspace moves to someone who already owns one, one of the two must move to
pay as you go before the transfer completes. The limit is per account; stronger checks against abuse, such as a
verified domain or a card check for a second Free workspace, are a later option, not built.

A Free workspace has at most **three members**, its owner included. Pending invitations count toward the three. Apps
and MCP connections aren't people, so they don't count. Pay as you go has no limit, and never charges per seat.

Moving to Free never removes anyone. A workspace over three keeps every member; it can't add or invite anyone until
it's under the cap or back on pay as you go. Reaching the cap is a reason to offer pay as you go, not an error: the
invite screen says what the cap is and offers pay as you go, where members are unlimited.

### Pay as you go

The same free allowance every month, then usage past it, billed at the printed rates. It needs billing set up (a
card), and keeps spend caps.

- **$25 a month, all of it usage credit.** It's a monthly minimum, not a fee on top: a month's bill is $25 or the usage
  past the free allowance, whichever is more, never the two added up. It covers running and billing the workspace,
  payment fees included.
- **Platform usage**, what we run ourselves, at **2.5× our cost**, stepping down to 2× and then 1.6× at volume.
- **Pass-through services**, what we buy and resell as it is, at **our cost plus 40%**: AI and notification email
  now, SMS later.

So a workspace that uses $10 past the allowance pays $25, and one that uses $80 pays $80.

Setting up billing changes what happens past the ceiling, and the capacity in the table below, nothing else: no
feature turns on, because every feature is already on.

### Where the plans differ

Capacity and care, never features. `planDifferences` in `web/www/lib/pricing.ts` is the same table.

|                             | Free                                                    | Pay as you go                                 |
| --------------------------- | ------------------------------------------------------- | --------------------------------------------- |
| Members                     | Up to 3                                                 | Unlimited, never per seat                     |
| Past the allowance          | Usage pauses at the ceiling                             | Keeps running, billed, within your spend cap  |
| Audit log history           | 90 days                                                 | 90 days included, longer metered (rate below) |
| API and MCP rate limit      | 10 requests a second per workspace                      | 100 a second, more on request                 |
| Automations running at once | 2                                                       | 20                                            |
| Backups                     | Daily, restore from the last 7 days                     | Daily plus point-in-time, last 30 days        |
| Support                     | Community, on Discord; security reports always answered | Email, a reply within one business day        |

### Platform rates

Every tier starts past the free allowance, and each is billed at its own rate (graduated, not all-or-nothing).

| Meter                      | Base rate                                           | Mid volume         | High volume       |
| -------------------------- | --------------------------------------------------- | ------------------ | ----------------- |
| API and MCP requests       | $6.00 per million, up to 10M                        | $5.00, 10M to 100M | $4.00, past 100M  |
| Records                    | $0.05 per 10k a month, up to 1M                     | $0.04, 1M to 10M   | $0.03, past 10M   |
| File storage               | $0.05 per GB a month, up to 1 TB                    | $0.04, 1 to 10 TB  | $0.03, past 10 TB |
| Automation runs            | $1.25 per 10k, up to 1M                             | $1.00, 1M to 10M   | $0.80, past 10M   |
| Audit history past 90 days | $1.00 per million stored events a month, up to 100M | $0.80, 100M to 1B  | $0.60, past 1B    |
| Envelopes for signature    | $0.50 per envelope, at any volume                   | The same           | The same          |

**Stops planned** is a meter to come, for [Routing](universal-capabilities.md#routing) used on its own beside another
field-service system: per stop planned a month, its rate printed here before it ships. Re-plans are free, and there's
no fee per vehicle.

### Pass-through rates

- **AI**: $1.40 per $1 of model cost, at the providers' published prices, past the $0.50 free taste. Shown as dollar
  credits. Setup and help conversations with the assistant are never metered
  ([the free allowance](#the-free-allowance)). Which model metered AI work runs on is the workspace's choice, on every
  plan, among the models the installation offers; only the default differs, given by the plan's entitlements
  (`ai_default_model_role`): **Free** defaults to the fast role (Haiku), **Pay as you go** to the standard role
  (Sonnet). Owners change it either way. A choice they've made is kept when the plan changes; a workspace on the
  default follows the new plan's ([the assistant](../engineering/assistant.md#models-by-role)).
- **Notification email**, past the 1k allowance: $1.00 per 1,000 up to 100k, $0.80 up to 1M, $0.65 past that.

### Rates follow cost

The rates are set from what running Harbinger measurably costs us, times the printed markup. When that measured cost
goes down, the rates go down with it; the markup stays the same.

### Worked examples

The page's estimator works a month's bill out from these rates (`web/www/lib/estimate.ts`), marked as an estimate,
and names the plan it implies: $0 inside the allowance, where Free works; past it, pay as you go, at $25 or the usage,
whichever is more, with the volume steps and a spend cap applied. Volume steps count as savings only where they lower
the month: under $25 they change nothing.

It starts at a workspace inside the allowance, and offers three examples computed in `web/www/lib/pricing.ts`:

- **A small team** uses about $7 past the allowance and pays $25: $25 a month, all of it usage credit, $18 of it unused.
- **A growing team** uses about $50, and pays about $50.
- **A large company** uses about $375, and pays about $375. It has lifted the $100 default cap, so the estimator
  shows the example with no cap; with the default, its month would stop at $100.

The estimator's cap starts at the $100 default, so moving the sliders past it shows the month at the cap; clearing
the field lifts it.

## Spend caps

Each pay-as-you-go workspace has a cap on what a month costs. A new one starts at $100, so a mistake can't run up a
surprise bill; its owners can raise, lower or lift it. A cap can't go below the $25 minimum. We email at 80% and 100%
of the cap, and on Free at 80% and 100% of the allowance. A cap pauses only the metered extras. It never locks data:
everything stays readable, editable and exportable.

## Packages

Optional add-ons on top of pay as you go. They sell service and commitments, never features. Prices are to be set; the
page offers a conversation, or says a package is coming, and prints no number.

- **Support**, price to be set: people who know your workspace. Response-time targets, a private channel with the
  team, and help with onboarding.
- **Assurance**, price to be set: the paperwork and guarantees a regulated business needs. A BAA or DPA, security
  questionnaires answered, compliance reports, and an uptime SLA with credits.
- **Retention**, price to be set: more history, kept longer, where you say. Longer audit and security log history,
  backups kept past 30 days, and data pinned to a region. Stored audit history is still metered at the printed rate.

## Enterprise

Enterprise is a fixed cost without volatility, at the published rates, never a private price:

- Commit to a year of expected usage at the published rates, optionally with a published commitment discount, and pay a
  fixed monthly or annual invoice.
- Usage past the commitment is billed at the same published rates, or rolled into next year's commitment.
- Care on top: every package, on terms set in the contract; dedicated support (a shared channel in the customer's team
  chat, or a private one in ours, with named contacts); contracts and procurement.

There is no "contact us for the price".

## Support

Every workspace gets community support on Discord, where the team and other people using Harbinger help each other,
and security reports are always answered. Pay as you go adds email support, with a reply within one business day.
Response-time targets, a private channel and onboarding help are the Support package; Enterprise sets support in its
contract.

## Our promises

These are the plans' terms, on every plan:

- **Every feature on every plan**, single sign-on, SAML, two-factor authentication, SCIM, roles, approvals and the
  audit log included.
- **Nothing is deleted at the Free ceiling.** Reads, edits and export keep working; only the metered extras pause.
- **We warn by email** at 80% and 100% of the allowance or the cap.
- **Export is always free**, on every plan.
- **Moving to Free or leaving is self-serve**, any time, with no call to cancel.
- **Moving to Free removes no one.** A workspace over Free's three members keeps them all; it can't invite more until
  it's under the cap or back on pay as you go.
- **Limits are published**, and changes come with notice.
- **A new pay-as-you-go workspace gets a $100 spend cap**, changeable, so a mistake can't run up a surprise bill.
- **Account and security email is always free.**
- **No meter on people outside the workspace.** A business's customers signing in to its portal (external accounts)
  count only through the meters they already move, records and requests, never per person or per monthly active user.
- **No fee per connection.** Single sign-on and SCIM connections, a workspace's or its customers', are never charged
  for, however many.
- **No fee per entity.** A workspace runs as many legal entities as it has, at no cost for any of them.
- **No fee for using another payment provider**, and no fee per order on a subscription.
- **Apps and bundles are free to install.** Harbinger's own cost only the usage they make; a third party's may charge
  for its own service ([Core and apps](core-and-apps.md#pricing-and-positioning)).

## What's still to build

The model is decided; these terms need work before Cloud charges anyone:

- Billing itself: metering each workspace's usage, invoicing at max($25, usage), and the default cap. Adding a card,
  which moves a workspace to pay as you go, is built.
- The Free ceiling: pausing metered writes at the allowance.
- Usage warnings by email at 80% and 100%.
- Per-workspace rate limits by plan (the API's limit today counts per person, by the hour) and automation concurrency.
- Backups as each plan promises them, point-in-time recovery included.
- Email support, and the packages.

## Programs

Discounts and credits for founding customers, startups, non-profits, education and open-source projects. Each
program's terms are printed here, the same for every workspace that qualifies, never a private price.

**Founding customers** never pay more than launch prices, for life: the first 100 workspaces to start Pay as you go
before a published date. When our prices fall, theirs do too; when they rise, theirs don't. They also get twice the
allowance for their first 24 months. The others' terms are still to be set
([deals](../engineering/billing.md#deals)).

## Self-hosted

Free and complete under the MIT License: every Harbinger app and every feature, with no allowances. There are no cloud-only
features, ever: no enterprise edition, no separately licensed code, nothing held back for Cloud. Everything Cloud runs
is in the repository, and Cloud differs only in who runs it; plans, packages and Enterprise sell capacity, care and a
fixed bill, never code.

A self-hosted installation runs on, and pays for, its own infrastructure, brings its own AI keys and email provider,
and gets community support on Discord with no guarantees. The site leads with Cloud: self-hosting is answered in the
pricing page's questions and on the open source page, never pitched beside Cloud's pricing.

## Why it's shaped this way

- **Everyone pays the same fair rates.** Big users pay for what they use, at the rates small ones pay, with volume
  discounts published for all. The plans differ in capacity, not in what's unlocked, so nothing is engineered to push
  anyone up.
- **The minimum is credit, not a fee.** A paying workspace's first $25 of usage is already paid for, so the minimum
  covers running and billing the workspace without charging for nothing.
- **Free is a ceiling, not a bill.** A workspace with no card can never owe money; reaching the ceiling pauses, it
  never charges or deletes.
- **The markup is printed.** Cost plus a markup you can read means a price you can check, and one that falls when our
  costs do.
- **No feature gating, no seats.** Security isn't an upsell, and a business shouldn't ration who gets to use its own
  tools. Free's three members are room for a small team to try it; past that, pay as you go has no limit, and a new
  person costs nothing.
- **Only a little AI for free.** AI costs real money each time it's used; the free taste lets a workspace try it.
- **Audit history is metered past 90 days.** Keeping history costs storage, and a business keeps exactly as much as
  its own compliance rules need.
- **A fixed bill is a commitment, not a discount deal.** Enterprise buys predictability at the published rates, so no
  customer gets a better price for negotiating harder.
