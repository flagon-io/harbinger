# messaging

A workspace's messaging, in the core: the email and texts it sends its contacts, the addresses and numbers they come
from, its templates, what each address has agreed to receive, and a log of every message and what became of it. Every
app, workflow and agent sends through it, never to a provider. How it decides and sends:
[messaging](../../docs/engineering/messaging.md).

| What                                                                            | Where                                                                                                                  |
| ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------- |
| Its tables, under forced row-level security                                     | [`migrations/20261211024710_messaging.sql`](migrations/20261211024710_messaging.sql)                                   |
| Sending settings: the window, a time zone, the rate, the postal address         | [`settings.go`](settings.go), `/workspaces/{id}/messaging-settings`                                                    |
| Senders: email addresses and numbers, their purposes and registration           | [`senders.go`](senders.go), `/workspaces/{id}/message-senders`                                                         |
| Templates, versioned, with `{{ variables }}`                                    | [`templates.go`](templates.go), [`render.go`](render.go), `/workspaces/{id}/message-templates`                         |
| The consent ledger and each address's state                                     | [`consents.go`](consents.go), `/workspaces/{id}/consents`, `/workspaces/{id}/consent-states`                           |
| Messages: sending, the log, each message's events, cancelling, resending        | [`messages.go`](messages.go), `/workspaces/{id}/messages`                                                              |
| The checks every send passes, and delivering through the outbox                 | [`gate.go`](gate.go)                                                                                                   |
| The providers: Resend (email), Twilio (texts) and the log transport             | [`transport.go`](transport.go)                                                                                         |
| Providers' status callbacks, inbound texts (STOP, START, HELP), unsubscribe     | [`callbacks.go`](callbacks.go), `/messaging-callbacks/...`, `/unsubscribes/{workspaceId}/{token}`                      |
| Sending for other services, and a contact's or record's timeline                | [`internal.go`](internal.go), [`client`](client/client.go): `Send`, `Timeline`                                         |
| Its events: `message.sent`, `.delivered`, `.failed`, `.held`, `consent.changed` | [`client/events.go`](client/events.go)                                                                                 |
| The demo workspace's senders and templates                                      | [`seed.go`](seed.go), from [`internal/seed/messaging.go`](../../internal/seed/messaging.go)                            |
| Tests against real Postgres, two workspaces                                     | [`messaging_test.go`](messaging_test.go), [`render_test.go`](render_test.go), [`transport_test.go`](transport_test.go) |

Every write is [offline-ready](../../docs/engineering/architecture.md#offline-ready-writes): a create may name its own
ID and is idempotent on it, every write takes an `Idempotency-Key`, senders, templates and settings have a `version`
that `If-Match` checks, deletes are tombstones, and senders, templates, consents and messages each have a changes
feed. A message is mergeable only by its own state machine; the consent ledger is appended, never changed.

Members read everything; owners and admins (or a workspace token) change settings, senders and templates. Every member
may send and record consent, as `messages:write` and `consents:write` allow.

## Configuration

| Setting                    | What                                                                                        |
| -------------------------- | ------------------------------------------------------------------------------------------- |
| `MESSAGING_EMAIL_PROVIDER` | `resend`, `log` or `none`. `log` only outside production; `local` defaults to it.           |
| `MESSAGING_SMS_PROVIDER`   | `twilio`, `log` or `none`. As above.                                                        |
| `RESEND_API_KEY`           | Resend's key, with `resend`.                                                                |
| `RESEND_WEBHOOK_SECRET`    | The signing secret of Resend's webhook to `/messaging-callbacks/resend`, with `resend`.     |
| `TWILIO_ACCOUNT_SID`       | The Twilio account, with `twilio`.                                                          |
| `TWILIO_AUTH_TOKEN`        | Its auth token, which also checks Twilio's callbacks' signatures, with `twilio`.            |
| `MESSAGING_URL`            | Where the service runs when it's split out; unset, its client calls it in the same process. |

`none` leaves the channel off: a message on it is blocked (`no_provider`), never queued forever. The callbacks are
checked against `PUBLIC_URL`, as the provider signed them.
