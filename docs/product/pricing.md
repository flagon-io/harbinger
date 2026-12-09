---
title: Pricing
description:
  "How Harbinger Cloud is priced: a free allowance every month, then a platform fee and usage at cost times a printed
  markup."
kind: reference
owner: "@syntaqx"
reviewed: 2026-12-08
---

Harbinger Cloud is priced close to cost: free every month, then pay for what you use, at our cost plus a markup we
print. There are no plans and no seats. Every workspace has unlimited members and every feature: single sign-on, SAML,
SCIM, the API and MCP, integrations and every module. The public pricing page shows the same model; its numbers live in
`web/www/lib/pricing.ts`.

## The free allowance

Every workspace gets this every month. Free is a level of usage, not a plan.

| Allowance            | Free every month    |
| -------------------- | ------------------- |
| Records              | 25k                 |
| File storage         | 1 GB                |
| API and MCP requests | 250k                |
| Automation runs      | 1k                  |
| Notification email   | 1k                  |
| Audit log history    | 90 days             |
| AI                   | $0.50 of model cost |

Each person gets one free workspace, to limit abuse. Account email (sign-in codes, invitations, security notices) is
always free and never counts against anything.

## Past the allowance

Once a workspace adds a card and goes past the free allowance, it pays:

- **A platform fee of $25 a month**, per paid workspace, for running and billing it, payment fees included.
- **Platform usage**, what we run ourselves, at **2.5× our cost**, stepping down to 2× and then 1.6× at volume.
- **Pass-through services**, what we buy and resell as it is, at **our cost plus 40%**: AI and notification email
  now, SMS later.

### Platform rates

Every tier starts past the free allowance, and each is billed at its own rate (graduated, not all-or-nothing).

| Meter                      | Base rate                                           | Mid volume         | High volume       |
| -------------------------- | --------------------------------------------------- | ------------------ | ----------------- |
| API and MCP requests       | $6.00 per million, up to 10M                        | $5.00, 10M to 100M | $4.00, past 100M  |
| Records                    | $0.05 per 10k a month, up to 1M                     | $0.04, 1M to 10M   | $0.03, past 10M   |
| File storage               | $0.05 per GB a month, up to 1 TB                    | $0.04, 1 to 10 TB  | $0.03, past 10 TB |
| Automation runs            | $1.25 per 10k, up to 1M                             | $1.00, 1M to 10M   | $0.80, past 10M   |
| Audit history past 90 days | $1.00 per million stored events a month, up to 100M | $0.80, 100M to 1B  | $0.60, past 1B    |

### Pass-through rates

- **AI**: $1.40 per $1 of model cost, at the providers' published prices, past the $0.50 free taste. Shown as dollar
  credits.
- **Notification email**, past the 1k allowance: $1.00 per 1,000 up to 100k, $0.80 up to 1M, $0.65 past that.

### Rates follow cost

The rates are set from what running Harbinger measurably costs us, times the printed markup. When that measured cost
goes down, the rates go down with it; the markup stays the same.

### Worked examples

The page's estimator works a month's bill out from these rates (`web/www/lib/estimate.ts`), marked as an estimate: $0
inside the allowance, then the platform fee and each meter's usage, with the volume steps and a spend cap applied. It
starts at a workspace inside the allowance, and offers three examples computed in `web/www/lib/pricing.ts`: a small team
at about $32 a month, a growing team at about $75, and a large company at about $400.

## Spend caps

Each workspace can set a cap on what a month costs, with alerts at 80% and 100%. A cap pauses only the metered extras.
It never locks data: everything stays readable, editable and exportable.

## Enterprise

Enterprise is a fixed cost without volatility, at the published rates, never a private price:

- Commit to a year of expected usage at the published rates, optionally with a published commitment discount, and pay a
  fixed monthly or annual invoice.
- Usage past the commitment is billed at the same published rates, or rolled into next year's commitment.
- Care on top: dedicated support (a shared channel in the customer's team chat, or a private one in ours, with the
  channels, response times and named contacts set in each contract), contracts and procurement, compliance paperwork
  and data residency.

There is no "contact us for the price".

## Support

Every workspace, free or paying, gets the same community support on Discord, where the team and other people using
Harbinger help each other, with no promised response times. Paying never buys a faster lane: the platform fee pays for
running and billing the workspace, not for a support level. Dedicated support is Enterprise only.

## Programs

Discounts and credits for startups, non-profits, education and open-source projects.

## Self-hosted

Free and complete under the MIT License: every module and every feature, with no allowances. There are no cloud-only
features, ever: no enterprise edition, no separately licensed code, nothing held back for Cloud. Everything Cloud runs
is in the repository, and Cloud differs only in who runs it; Enterprise sells care and a fixed bill, never code.

A self-hosted installation runs on, and pays for, its own infrastructure, brings its own AI keys and email provider,
and gets community support on Discord with no guarantees. The site leads with Cloud: self-hosting is answered in the
pricing page's questions and on the open source page, never pitched beside Cloud's pricing.

## Why it's shaped this way

- **Everyone pays the same fair rates.** Big users pay for what they use, at the rates small ones pay, with volume
  discounts published for all. There are no tiers engineered to push anyone up to the next plan.
- **The markup is printed.** Cost plus a markup you can read means a price you can check, and one that falls when our
  costs do.
- **No feature gating, no seats.** Security isn't an upsell, and a business shouldn't ration who gets to use its own
  tools.
- **Only a little AI for free.** AI costs real money each time it's used; the free taste lets a workspace try it.
- **Audit history is metered past 90 days.** Keeping history costs storage, and a business keeps exactly as much as
  its own compliance rules need.
- **A fixed bill is a commitment, not a discount deal.** Enterprise buys predictability at the published rates, so no
  customer gets a better price for negotiating harder.
