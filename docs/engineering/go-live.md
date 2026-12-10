---
title: Before real users
description: What has to be done before Harbinger is ready for real people, and why each item waits until then.
kind: reference
owner: "@syntaqx"
---

Harbinger runs on staging, and production shows coming soon, with nothing in it that isn't ours. Some work is right to
leave until real people arrive: it costs money, or waits on a decision, and staging works without it. This page lists
that work, so none of it is forgotten. Opening production ([Launching](deployment.md#launching)) waits until every
item here is done.

When something is left for later, add it here, saying what to do and why it waits. When it's done, take it off.

## Files on their own domain

Avatars are served from the bucket's own address today (`STORAGE_PUBLIC_URL`, an address under
`t3.tigrisbucket.io`). Before real users, files people upload move to a domain of their own:
`harbingerusercontent.dev` for staging and `harbingerusercontent.com` for production, a subdomain for each kind of
file:

| Subdomain  | Serves                                                               | Read by                                       |
| ---------- | -------------------------------------------------------------------- | --------------------------------------------- |
| `avatars.` | What anyone may see: avatars, and later workspaces' logos.           | Anyone, at its address.                       |
| `files.`   | A workspace's files, when the first feature that keeps them arrives. | Members only, by a link that expires quickly. |

**Why this matters before real users:**

- **No cookies reach the files.** Browsers never send a session cookie from `useharbinger.com` to another domain, so
  an uploaded file can't be used to act as the person viewing it.
- **No script runs on our origin.** An SVG or HTML file that someone uploads, with a script inside, runs on the files'
  domain, never on `useharbinger.com`.

**Why it can wait:** staging holds only test data, and nothing in the code depends on the address. The database keeps
each file's key (`avatars/<id>.webp`), never its address, and the API builds the address from `STORAGE_PUBLIC_URL`
each time it answers. The app shows the address the API gives it. So moving domains is a change of settings, not of
code.

**To do it:**

1. Buy `harbingerusercontent.dev` and `harbingerusercontent.com`.
2. For each environment, point `avatars.` at its bucket's public address with a CNAME, DNS only, and attach the domain
   to the bucket in Tigris ([Moving files to their own domain](deployment.md#moving-files-to-their-own-domain)).
3. Set `STORAGE_PUBLIC_URL` to `https://avatars.harbingerusercontent.<tld>` in the API's fly.toml.
4. Set the app's allowed image origin to the same address, and deploy.
5. Check that an avatar loads from the new address, and that no page's content security policy blocks it.

**Two buckets:** what anyone may read and what only members may read are kept in separate buckets, not separate
folders of one. "Readable by anyone" is then a setting on the whole bucket, so a private file can't leak through a
rule someone got wrong. Each bucket can also have its own key and its own retention.

The private bucket is made with the first feature that keeps a workspace's files, not before: [A record's life](records-life.md#the-private-bucket) designs it. Its files are kept
under the workspace's ID. The API checks membership, as it does for everything else, and hands back a link that
expires after a few minutes. Another workspace's file is 404.

## Production's data

Production holds nothing yet, so it runs on the least it can, and each of these waits only because it costs money
without a user to serve.

1. **Its database's plan.** Production's Managed Postgres cluster is on the Developer plan: one shared CPU, 256 MB,
   twenty connections and no PgBouncer. Staging moves to a plan with PgBouncer first, and proves the API behind it;
   then production moves to a plan sized for launch, with the API switched to the pooled connection string as
   staging's was ([Postgres](deployment.md#3-postgres)).
2. **Its avatars' bucket.** Production's bucket isn't made. Make it as staging's was, with its two settings, and
   uncomment `STORAGE_PUBLIC_URL` in its fly.toml ([The avatars' bucket](deployment.md#4-the-avatars-bucket)). Until
   then, production's API can't store a picture.

## Ready for scale and for splitting

Harbinger runs as one process on one database today, and is built so that neither has to stay true. Before real
users, with the core and the foundation apps in place, we prove it rather than assume it: the long tail (a great many
small workspaces, a few large ones) costs little and stays fast, and any service can leave the process, and later the
database, without a change to the others.

**Why it waits:** most of what it measures doesn't exist yet. The proof is worth running once the core and the
foundation apps carry real records, events and workflows; run earlier, it proves only the parts that are already
small.

**To do it**, each a check that runs again whenever it matters, not once:

1. **Every service split, end to end.** `make test-split` already runs the platform's tests with each service in a
   process of its own. Extend it to every service and foundation app, and run the browser checks (`make a11y`) and the
   smoke test against the split API in CI.
2. **Every service on its own database.** A service's tables move to a database of their own by configuration alone.
   The platform tables services still share are [the remaining coupling](architecture.md#tenancy): give each service
   its own copy, through events, then prove it by running each service on a separate database in CI.
3. **The long tail, generated.** Seed a staging-sized database with 100,000 workspaces in a realistic spread (most
   with a few members and records, a few with millions), then hold budgets under load: the edge's latency at the 99th
   percentile, the event relay's lag, the job runner's throughput and fairness, search's latency, and the query plans
   of every list operation, each led by `tenant_id` under row-level security.
4. **No noisy neighbours.** One busy workspace can't slow the others: rate limits per workspace, fair shares on the
   job runner and the event relay, automation concurrency from entitlements, and statement timeouts, each proved by a
   test that runs one workspace hot beside idle ones.
5. **Cells.** A workspace placed in a cell (a database of its own), routed there by the control plane, and moved
   between cells without losing an event ([tenancy](architecture.md#tenancy)).
6. **Failure, contained.** One service or its database down: the rest keep answering, outboxes hold what they owe and
   catch up, and nothing is sent twice. Run it as a scheduled drill on staging.
7. **Migrations at size.** Every migration against the generated database: lock timeouts set, backfills batched, and
   nothing that holds a table for longer than its budget.
8. **What the long tail costs.** The monthly cost of an idle Free workspace and of a typical one, measured, and kept
   inside what the free allowance can carry.

## Billing

Harbinger Cloud's plans ([Pricing](../product/pricing.md)) need billing before anyone can pay, and some of their
promises need building before they're true. How it works, and the design every invoice follows:
[Billing and entitlements](billing.md).

**Why it waits:** no one pays on staging, and production shows coming soon. Both run with `BILLING_PROVIDER = "none"`
until the provider's account and keys exist.

**Done:**

- Stripe is the payment provider, behind a seam (`services/billing`), its keys secrets like every other setting
  (`STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`), and billing is off unless it's configured (`BILLING_PROVIDER`).
- A workspace adds a card on the provider's hosted page to move from Free to Pay as you go, and removes it to move
  back. The webhook (`POST /billing-events`) is signed and moves the plan.
- Entitlements decide every check, from one catalog that the pricing page reads too.
- One Free workspace per person, counted by ownership: checked on making a workspace, moving to Free, and making
  someone an owner, which is refused while it would give them a second.
- Free's three members, pending invitations included, checked on inviting and on accepting, never by removing anyone.
  At the cap, inviting says why and points the owners to Pay as you go in the workspace's billing settings.
- A workspace waiting for its card has its owner alone and nothing metered, so pending is no way around one Free per
  person.
- Deleting a workspace deletes its customer at the provider, with its cards.
- The operator's complimentary override, by command, in the security log.
- The invoice arithmetic, max($25, usage) with the $25 as credit, tested against worked examples.
- Our own count of usage, the source of truth: the usage ledger, each event with an identifier so a retry counts
  once, recorded through billing's client, with API and MCP requests counted by the edge
  ([the usage ledger](billing.md#the-usage-ledger)). Each workspace's owners see the month so far on its Billing page,
  in either mode, and operators by `harbinger billing preview`: while billing is off, what it would cost.

**To do it:**

1. In Stripe: the products and prices, made from the catalog (`internal/entitlements`), with a test that they match;
   then the webhook endpoint and the two secrets, per environment, and `BILLING_PROVIDER = "stripe"`
   ([setting it up](billing.md#setting-it-up-in-stripe)).
2. Make each Pay as you go workspace's subscription as its card goes on file: the $25 fee, a $25 credit grant scoped to
   metered prices, and its metered prices. End it when the card is removed.
3. Report each Pay as you go workspace's usage past its allowance, from the ledger, to the provider's meters, with an
   identifier on each report, so a retry never counts twice. And record each other meter as what it measures is built:
   notification email, records, storage, runs, audit history, envelopes and AI read zero until then.
4. Enforce the Free ceiling: metered extras pause, and nothing is deleted. Reads, edits and export keep working. A
   pending workspace's allowance is none, so its metered extras pause from the start; its settings and billing, where
   the card is added, are never metered.
5. Add spend caps, $100 by default for a new Pay as you go workspace, and never below $25, enforced by us.
6. Handle `invoice.paid` and `invoice.payment_failed`: two weeks' grace on a failed payment, then Free's caps until a
   card works.
7. Reconcile daily: our count against the provider's meter summaries and the next invoice's preview.
8. Email a workspace's owners at 80% and 100% of the allowance or the cap.
9. Apply the rate limits and automation concurrency that each plan prints, and the backup window it promises:
   point-in-time restore for 30 days on Pay as you go. The catalog already holds each number.
10. Make export free on every plan, and downgrading or leaving self-serve.
