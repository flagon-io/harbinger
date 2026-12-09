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

The private bucket is made with the first feature that keeps a workspace's files, not before. Its files are kept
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

## Billing

Harbinger Cloud's plans ([Pricing](../product/pricing.md)) need billing before anyone can pay, and some of their
promises need building before they're true.

**Why it waits:** no one pays on staging, and production shows coming soon. The plans and the estimator are already
published, so the model is settled and only the mechanics are left.

**To do it:**

1. Choose a payment provider, and keep its keys out of the code, as with every other setting.
2. Let a workspace add a card to move from Free to Pay as you go, and remove it to move back.
3. Meter usage against the free allowance each month, and bill Pay as you go at max($25, usage past the allowance).
   The $25 is all usage credit.
4. Enforce the Free ceiling: metered extras pause, and nothing is deleted. Reads, edits and export keep working.
5. Add spend caps, $100 by default for a new Pay as you go workspace, and never below $25.
6. Email a workspace's owners at 80% and 100% of the allowance or the cap.
7. Apply the rate limits and automation concurrency that each plan prints, and the backup window it promises:
   point-in-time restore for 30 days on Pay as you go.
8. Make export free on every plan, and downgrading or leaving self-serve.
9. Allow one Free workspace per person, counted by ownership and never by membership. A transfer that would give
   someone a second one waits until one of the two moves to Pay as you go.
10. Cap Free workspaces at three members, pending invitations included; apps and MCP connections don't count. Check it
    on inviting and adding, never by removing: a workspace over the cap after moving to Free keeps everyone, and can't
    add or invite anyone until it's under the cap or back on Pay as you go. At the cap, the invite screen explains it
    and offers Pay as you go. Nothing enforces it before billing.
