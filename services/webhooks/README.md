# webhooks

A workspace's own webhooks: the endpoints its owners and admins add, each with a signing secret, and every delivery
sent to them, signed, retried with backoff, and recorded attempt by attempt. Hosted by the API (`cmd/harbinger`), which
also runs its worker.

| What                                                  | Where                                                            |
| ----------------------------------------------------- | ---------------------------------------------------------------- |
| The service, its limits and the retry schedule        | [`webhooks.go`](webhooks.go)                                     |
| Endpoints: list, add, change, remove, ping, rotate    | [`endpoints.go`](endpoints.go)                                   |
| Deliveries: list, read with their attempts, redeliver | [`deliveries.go`](deliveries.go)                                 |
| The event types an endpoint can receive               | [`events.go`](events.go)                                         |
| Secrets and signatures                                | [`sign.go`](sign.go)                                             |
| The worker: claiming due deliveries and sending each  | [`worker.go`](worker.go)                                         |
| Tables, under forced row-level security               | [`migrations/00001_webhooks.sql`](migrations/00001_webhooks.sql) |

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
| `GET /webhook-event-types`                                | The event types there are, public: only what's actually delivered.                        |

Adding, changing and removing a webhook, and rotating its secret, each write the workspace's security log. A
workspace has 20 webhooks at most. A webhook's URL is `https`, on port 443, with no credentials or fragment, and never
a private address or a local name: checked when it's saved, and again by the guarded fetcher
([`internal/fetch`](../../internal/fetch/fetch.go)) at every attempt, which also never follows a redirect.

## Event types

An event type has a name, a description and the scope a subscriber needs. `ping` is the only one: every endpoint
receives it, and it isn't chosen. The core's events join the registry with their producers, once the event spine lets a
change record its event in its own transaction ([open work](../../docs/engineering/open-work.md)).

## Signing

Each delivery is signed in the Standard Webhooks format, so a receiver can use any library for it:

- `webhook-id`: the event's ID, the same on a redelivery, for the receiver to skip what it has already handled.
- `webhook-timestamp`: when this attempt was sent, in Unix seconds.
- `webhook-signature`: `v1,` and the base64 HMAC-SHA256 of `id.timestamp.body`, keyed with the secret's bytes after
  `whsec_`. While a secret rotates, two signatures, space-separated: the new secret's and the old one's.

How a receiver checks it: the docs site's [Webhooks](../../web/docs/content/docs/api/webhooks.mdx) page.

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

The worker runs in every API machine. It claims up to 10 due deliveries at a time from `webhooks.queue` with
`FOR UPDATE SKIP LOCKED` and a 2-minute lease, so machines never send the same one at once, and one that stops mid-send
leaves its deliveries to be claimed again. Each is then sent by `deliver`, which reads and writes the delivery in its
workspace. It polls every 5 seconds, and at once when a delivery is added in this machine. On shutdown it stops
claiming, and finishes what it has.

`deliver` is the one seam to the queue: delivery moves onto `internal/jobs` once that lands, by swapping the poller
([open work](../../docs/engineering/open-work.md)).
