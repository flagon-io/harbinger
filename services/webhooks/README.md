# webhooks

A workspace's own webhooks: the endpoints its owners and admins add, each with a signing secret, and every delivery
sent to them, signed, retried with backoff, and recorded attempt by attempt. Hosted by the API (`cmd/harbinger`), which
also runs its job runner.

| What                                                  | Where                                                            |
| ----------------------------------------------------- | ---------------------------------------------------------------- |
| The service, its limits and the retry schedule        | [`webhooks.go`](webhooks.go)                                     |
| Endpoints: list, add, change, remove, ping, rotate    | [`endpoints.go`](endpoints.go)                                   |
| Deliveries: list, read with their attempts, redeliver | [`deliveries.go`](deliveries.go)                                 |
| The event types an endpoint can receive               | [`events.go`](events.go)                                         |
| Following producers' events into deliveries           | [`follow.go`](follow.go)                                         |
| Secrets and signatures                                | [`sign.go`](sign.go)                                             |
| Secrets sealed at rest, and re-sealed                 | [`seal.go`](seal.go)                                             |
| Delivery: each delivery's job, sending it             | [`deliver.go`](deliver.go)                                       |
| Tables, under forced row-level security               | [`migrations/00001_baseline.sql`](migrations/00001_baseline.sql) |

## The API

Under `/workspaces/{workspaceId}/webhooks`, for the workspace's owners and admins only (a member is 403, another
workspace's webhook 404). Reading needs the `webhooks:read` scope, changing `webhooks:write`.

| Operation                                                 | Does                                                                                      |
| --------------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| `GET /webhooks`, `POST /webhooks`                         | Lists them; adds one, answering its secret this once, and sends it a ping if it's active. |
| `GET`, `PATCH`, `DELETE /webhooks/{webhookId}`            | Reads one; changes it (merge patch); removes it, with its deliveries.                     |
| `POST /webhooks/{webhookId}/secrets`                      | Rotates its secret: answers the new one once, and the old one signs beside it for a day.  |
| `POST /webhooks/{webhookId}/pings`                        | Sends it a ping now.                                                                      |
| `GET /webhooks/{webhookId}/deliveries[/{deliveryId}]`     | Lists its deliveries, newest first, by cursor; reads one with every attempt.              |
| `POST /webhooks/{webhookId}/deliveries/{id}/redeliveries` | Sends a delivery's event again, as a new delivery with the same `webhook-id`.             |
| `GET /webhook-event-types`                                | The event types there are, public: the ping, and every producer's public type.            |

Adding, changing and removing a webhook, and rotating its secret, each write the workspace's security log. A
workspace has 20 webhooks at most. A webhook's URL is `https`, on port 443, with no credentials or fragment, and never
a private address or a local name: checked when it's saved, and again by the guarded fetcher
([`internal/fetch`](../../internal/fetch/fetch.go)) at every attempt, which also never follows a redirect.

## Event types

An event type has a name, a description and the scope a subscriber needs. `ping` is the platform's own: every endpoint
receives it, and it isn't chosen. The rest are the producers' public types ([the registry](../../docs/engineering/events.md#the-registry)),
handed to the service with each producer's client (`WithProducers`): every service that records public events
(`producing` in `cmd/harbinger`), the same ones workflows follow. An internal type is never listed, or subscribed to.

The service follows each producer's log ([consuming events](../../docs/engineering/events.md#consuming-events)), one
subscription a producer, `webhooks.deliveries.<producer>`. For each event in a workspace, every active endpoint there
subscribed to its type gets a delivery, made with its job in the subscription's transaction, and unique by endpoint
and event, so an event applied again makes none. An event in an older version than its type's newest, recorded beside
it while a producer moves to a new one, is sent to no one: an endpoint subscribes to the name, and gets the newest.

The body is the event's envelope, as Standard Webhooks suggests every body be (its `type`, a `timestamp`, its `data`),
with the rest of the envelope beside them: `id`, `version`, `workspace_id`, `actor`, `subject`, `subject_version`,
`subjects` and `occurred_at`. Where it sits in the log, and the request that caused it, are the platform's, and left
out.

## Signing

Each delivery is signed in the Standard Webhooks format, so a receiver can use any library for it:

- `webhook-id`: the event's ID, the same on a redelivery, for the receiver to skip what it has already handled.
- `webhook-timestamp`: when this attempt was sent, in Unix seconds.
- `webhook-signature`: `v1,` and the base64 HMAC-SHA256 of `id.timestamp.body`, keyed with the secret's bytes after
  `whsec_`. While a secret rotates, two signatures, space-separated: the new secret's and the old one's.

How a receiver checks it: the docs site's [Webhooks](../../web/docs/content/docs/api/webhooks.mdx) page.

Signing needs the secret itself, not a hash, so each is sealed at rest under the install's key (`ENCRYPTION_KEY`,
[`internal/secretbox`](../../internal/secretbox/secretbox.go)), its workspace's and its own ID the associated data, with
a hint beside it (`whsec_…` and its last four characters) to show; a copy of the database alone signs nothing. It's
opened only to sign an attempt. Each workspace with a secret has a weekly re-sealing job, `webhooks.reseal`, which
seals again under the current key what an older key sealed, so a key rotated out can be dropped
([secrets at rest](../../docs/engineering/secrets.md)). Secrets stored before sealing are sealed by the same job, and
read as they are until then.

## Delivery

A delivery is sent at least once, in no promised order. A 2xx answer within 10 seconds succeeds it. Anything else (a
timeout, a refused address, a redirect, another status) is an attempt that failed, and the delivery is tried again on
this schedule, after the attempt before:

| Attempt | 1   | 2   | 3     | 4      | 5   | 6   | 7    | 8    |
| ------- | --- | --- | ----- | ------ | --- | --- | ---- | ---- |
| After   | now | 5 s | 5 min | 30 min | 2 h | 5 h | 10 h | 10 h |

After the eighth, about a day and a few hours in, it has failed. Turning a webhook off fails what it hasn't yet sent.
Each attempt keeps the request's headers and the response's status, headers and first 4 KB. Deliveries are kept for 30
days.

Each delivery is a one-off job on the platform's [job runner](../../docs/engineering/architecture.md#background-jobs),
`webhooks.deliver`, in the service's own queue (`webhooks.jobs`), keyed by the delivery's ID and enqueued in the
transaction that makes the delivery. Every API machine runs the runner: it claims due jobs with `FOR UPDATE SKIP
LOCKED` under a lease it renews, so machines never send the same delivery at once, and one a stopped machine held is
claimed again; each machine sends up to 16 at once, and pauses while the database is busy. The job calls `deliver`, the
one seam, which reads and writes the delivery in its workspace: it makes an attempt and settles the delivery, or
answers the runner with when the next attempt is due (`jobs.Again`). A delivery whose schedule runs out fails, and so
does its job (`jobs.Fail`), kept failed in `webhooks.jobs` for 7 days, with its error, for an operator to see beside
the delivery. An error of the database's is retried by the runner's own backoff. On shutdown the runner stops
claiming, gives what's sending up to 10 seconds, and hands back the rest.
