---
title: Secrets at rest
description: How the secrets Harbinger keeps to use, not only to check, are sealed, under which keys, and how a key is rotated out.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Harbinger keeps two kinds of secret. One it only checks: a password, a session's or an access token, an app's client
secret. Those are hashed, never kept as they are, and nothing here applies to them. The other it must use: send to
someone else, or sign with. A workspace's single sign-on client secret is sent to its identity provider; a webhook's
signing secret keys the HMAC each delivery carries. Those can't be hashed, so they're **sealed**: encrypted under a key
the database never holds, so a copy of the database alone opens nothing.

Every secret kept for use is sealed one way, the way this page describes: [`internal/secretbox`](../../internal/secretbox/secretbox.go),
under the install's keys (`ENCRYPTION_KEY`), each bound to its row, each re-sealed by its workspace's job when a key is
rotated. A new one (a workspace's issuer's signing keys, an encrypted field) takes the same design, not one of its own.

## What's sealed

| Secret                         | Where                                                                                                      | Bound to                                   | Re-sealed by      |
| ------------------------------ | ---------------------------------------------------------------------------------------------------------- | ------------------------------------------ | ----------------- |
| A single sign-on client secret | `tenants.sso_connections`: `client_secret`, and `pending_client_secret` while new settings wait for a test | the workspace's and the connection's IDs   | `tenants.reseal`  |
| A single sign-on signing key   | `tenants.sso_connections.signing_key`: the private half of the connection's `private_key_jwt` key          | its IDs, and the purpose `private_key_jwt` | `tenants.reseal`  |
| A webhook's signing secret     | `webhooks.secrets.sealed_secret`, with `secret_hint` beside it                                             | the workspace's and the secret's IDs       | `webhooks.reseal` |

Webhook secrets stored before sealing are read as they are until their workspace's re-sealing job seals them, which it
does on its first run; their column goes in a later migration ([open work](open-work.md#webhooks-old-queue-and-plaintext-secrets-dropped)).

## Sealing

`secretbox` seals with AES-256-GCM: a 32-byte key, and a fresh random 96-bit nonce each time, so sealing the same
secret twice never gives the same bytes. Beside the ciphertext, GCM authenticates the format, the key's name and the
secret's **context**: the IDs of what it belongs to, its row's workspace and then its own, each length-prefixed so no
two contexts run together. A sealed value copied to another row, or another workspace, doesn't open; neither does one
tampered with.

A sealed value is one `bytea`: a version byte, the key's name (its length, then the name), the nonce, then the
ciphertext and its tag. It names the key that sealed it, so opening uses that key without trying each, and a query can
tell which key sealed a value from its first bytes (`secretbox.Prefix`) without opening anything.

The row's ID is part of the context, so it's chosen before the row is written: a UUIDv7 made in Go, never the
column's default. The plaintext lives only in the request or job that uses it: it's shown once when it's made (a
webhook's secret), and never answered, logged or put in an error after that. Where the API shows something of it, a
hint is kept beside it (`whsec_…` and its last four characters), never made by opening it.

## The keys

`ENCRYPTION_KEY` holds the install's keys: comma-separated, each a name and 32 random bytes in base64, as
`name:base64`. A name is lowercase letters, digits and hyphens, up to 32: name them by when they were made
(`2026-12`), so the order reads at a glance.

- **The first key seals**, and opens.
- **Every key after it may only open.** It's kept while anything sealed under it remains, then removed.
- **The database never holds a key.** They're the environment's secrets (on Fly, the API app's), one set per
  environment, never shared between them, and never printed: an error names a key by its name or its place in the
  setting, never its bytes.
- **Fail closed.** Every process hosting tenants or webhooks reads it at boot, and won't start without it, with a key
  that isn't 32 bytes, with a name twice, or, anywhere but `APP_ENV=local`, with the local development key. Locally, a
  fixed key anyone can read stands in.

Random 96-bit nonces stay safe under one key for billions of seals; rotating a key every year or so keeps any key far
from that, and is the habit that makes a leaked key's rotation routine.

## Rotating a key

1. **Make a key:** `openssl rand -base64 32`, named by its month.
2. **Put it first, the old key after it:** `ENCRYPTION_KEY="2027-01:<new>,2026-12:<old>"`, set as the API app's
   secret ([deployment](deployment.md#2-secrets)). The machines restart sealing under the new key, and still open
   what the old one sealed.
3. **Re-seal:** run `harbinger reseal` on a machine
   (`fly ssh console --app harbinger-staging-api -C "/harbinger reseal"`). It seals again, under the first key,
   everything another key sealed, service by service, and says how many, and, once nothing is left under the keys after
   the first, that they can be removed. Each workspace's weekly job does the same on its own, so a week's wait does too.
4. **Remove the old key** from `ENCRYPTION_KEY`.

If a key leaks, rotate it as above, then have the secrets it sealed replaced at their source (a webhook's secret
rotated, a new client secret from the identity provider): a copy of the database taken while it was current still
opens with it. If a key is lost, what it sealed is lost: `harbinger reseal` counts those values as not opening and
fails, and each workspace's owners save the secret again.

## Re-sealing

Each service that seals keeps a periodic [job](architecture.md#background-jobs) per workspace holding a sealed secret
(`tenants.reseal`, `webhooks.reseal`), weekly, scheduled in the transaction that seals one. A run reads the
workspace's rows not sealed under the current key, in its tenant and a page at a time, pacing between pages, opens
each, seals it again and writes it back. A value that doesn't open is counted, logged by its workspace's ID, and left
as it is. Once the workspace has nothing sealed (its webhooks removed, its connection deleted), the job ends.

Those jobs are also how `harbinger reseal` finds what to look over: under row-level security nothing reads every
workspace's rows at once, so each service's queue, which isn't a workspace's, lists the workspaces that keep a sealed
secret. The command runs each one's re-sealing in turn.

## Sealing a new kind of secret

- A `bytea` column, sealed with `Keys.Seal`, its context the row's workspace ID then its own, the ID made before the
  row is written; and a hint beside it if the API shows one.
- The service takes the keys with `WithSecrets`, which `harbinger serve` and `harbinger reseal` hand it
  (`cmd/harbinger`), and `serve` requires `ENCRYPTION_KEY` wherever it runs.
- A `<service>.reseal` job per workspace, scheduled where it seals; `Reseal` and `ResealAll` beside it, and the
  service in `harbinger reseal`'s list.
- Its own tests with two workspaces: a value sealed for one row doesn't open for another, and re-sealing moves only
  its own workspace's.

A workspace's [own issuer](single-sign-on.md#a-workspaces-own-issuer) is the next: each of its private signing keys
sealed this way, bound to the workspace's and the key's IDs, its public half in the clear at the workspace's JWKS
address. The signing keys' own rotation (a new key published before it signs, the old one kept in the JWKS until what
it signed has expired) is the issuer's; `ENCRYPTION_KEY`'s rotation only re-seals them.
