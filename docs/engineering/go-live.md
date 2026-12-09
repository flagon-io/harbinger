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
`fly.storage.tigris.dev`). Before real users, files people upload move to a domain of their own:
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
each time it answers. www shows the address the API gives it. So moving domains is a change of settings, not of
code.

**To do it:**

1. Buy `harbingerusercontent.dev` and `harbingerusercontent.com`.
2. For each environment, point `avatars.` at its bucket with a CNAME, and attach the domain to the bucket in Tigris.
   Follow Tigris's steps for a custom domain as they stand then.
3. Set `STORAGE_PUBLIC_URL` to `https://avatars.harbingerusercontent.<tld>` in the API's fly.toml.
4. Set www's allowed image origin to the same address, and deploy.
5. Check that an avatar loads from the new address, and that no page's content security policy blocks it.

**Two buckets:** what anyone may read and what only members may read are kept in separate buckets, not separate
folders of one. "Readable by anyone" is then a setting on the whole bucket, so a private file can't leak through a
rule someone got wrong. Each bucket can also have its own key and its own retention.

The private bucket is made with the first feature that keeps a workspace's files, not before. Its files are kept
under the workspace's ID. The API checks membership, as it does for everything else, and hands back a link that
expires after a few minutes. Another workspace's file is 404.
