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

- **A platform fee of $25 a month**, per paid workspace, for support, billing and payment fees.
- **Platform usage at 2.5× our infrastructure cost**: records, file storage, API and MCP requests, automation runs,
  notification email, and audit log history past 90 days, metered as stored history.
- **AI at our model cost plus 40%**, shown as dollar credits.

Each meter's per-unit rate drops at volume, in published tiers. The rates aren't published yet; the pricing page shows
the tiers with "$X" until they are. Rates follow cost: when running Harbinger gets cheaper, they come down.

The page carries worked examples, marked as estimates: a small team at about $32 a month, a growing team at about $75,
and a large company at about $400.

## Spend caps

Each workspace can set a cap on what a month costs, with alerts at 80% and 100%. A cap pauses only the metered extras.
It never locks data: everything stays readable, editable and exportable.

## Enterprise

Enterprise is a fixed cost without volatility, at the published rates, never a private price:

- Commit to a year of expected usage at the published rates, optionally with a published commitment discount, and pay a
  fixed monthly or annual invoice.
- Usage past the commitment is billed at the same published rates, or rolled into next year's commitment.
- Care on top: custom SLAs, a dedicated channel, contracts and procurement, compliance paperwork and data residency.

There is no "contact us for the price".

## Programs

Discounts and credits for startups, non-profits, education and open-source projects.

## Self-hosted

Free and complete under the MIT License: every module and every feature, with no allowances. A self-hosted
installation brings its own AI keys and email provider.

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
