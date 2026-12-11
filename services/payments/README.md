# Payments

Payments is the core service that takes money from a workspace's customers. It keeps a customer's payment methods on
file, charges them, and refunds charges. It works through a payment provider behind one interface (`Provider`, in
`provider.go`). Stripe is the provider it ships with. A fake provider, `test`, stands in locally and in tests. Other
services, Invoicing among them, charge through its client and never through a provider.

Its rules follow the owner's playbook on
[keeping PCI scope small](https://www.syntaqx.com/docs/security/sensitive-data#keep-pci-scope-small) and
[which SAQ the architecture decides](https://www.syntaqx.com/docs/compliance/pci-dss#which-saq-architecture-decides).

## Card data never reaches us

A payment method is added through the provider's hosted fields, in the customer's browser:

1. `POST /customer-payment-setups` starts a setup at the provider. It answers with the provider's `client_secret` and
   the account's `publishable_key`.
2. The page mounts the provider's own fields with those two values. The card number goes from the browser straight to
   the provider.
3. Once the provider confirms the setup, the method is put on file in one of two ways: `POST /customer-payment-methods`
   with its `payment_setup_id`, or the provider's `setup succeeded` webhook. Whichever arrives first puts it on file,
   and the other changes nothing.

What Payments keeps is the provider's token, a brand, the last four digits and an expiry. It never holds a card number
or a security code. The web app loads the provider's script with `@stripe/stripe-js`'s `pure` import, and only on the
pages that take a card. Only those pages' content security policy allows the provider's origins.

## Accounts

A workspace connects its own account at the provider with `POST /payment-accounts`, which only owners and admins may
call. Payments takes three keys:

- the secret key (`sk_test_`) or restricted key (`rk_test_`)
- the publishable key (`pk_test_`)
- the webhook signing secret (`whsec_`)

Only test-mode keys are accepted. Keys are sealed and never shown again. Each account answers with its `webhook_url`,
`{PUBLIC_URL}/payment-events/{paymentAccountId}`, to register at the provider.

`POST /payment-accounts/{id}/tests` tests the account step by step: its keys, the provider answering, and whether a
webhook has arrived.

The `test` provider needs no keys. It is on locally by default (`PAYMENTS_TEST_PROVIDER`) and refused in production.
It offers test methods: a card that succeeds, cards declined softly and hard, and a bank account that settles later.

## Charges

`POST /payments` charges a customer's default method, or a method that is named. Each charge has a key, and
the same key charges once:

- the caller's `Idempotency-Key` through the API
- the caller's own key through the client (`"client:"+key`)

A charge runs in three steps:

1. A transaction records the payment as `pending` and queues a check.
2. Payments asks the provider, with the payment's own idempotency key (`harbinger-payment-{id}`).
3. A second transaction settles the payment to `succeeded`, `processing` or `failed`, through guarded transitions.

A crash between steps leaves a pending payment. The check job (`payments.check`) settles it from the provider. It
backs off from an hour, doubling to a day. A failure carries the provider's code and a decline kind:

- `soft`: worth retrying
- `hard`: never retried, such as a stolen or expired card

`POST /payments/{id}/refunds` refunds all or part of a payment.

## Webhooks

`POST /payment-events/{paymentAccountId}` takes the provider's events. Each is verified against that account's
signing secret before anything is read. A bad signature, or one past the provider's tolerance, is 400. Events are
deduplicated by their ID, so a replay changes nothing. Transitions are guarded, so an event that arrives out of
order can't move a payment backwards. The endpoint is tenantless until the signature proves which account it is for.

## Events

| Type                | When                                 |
| ------------------- | ------------------------------------ |
| `payment.succeeded` | A payment is taken.                  |
| `payment.failed`    | A payment failed, with decline kind. |
| `payment.refunded`  | Money was given back on a payment.   |

## The client

`services/payments/client`:

- `Charge(ctx, ChargeRequest)`: idempotent by `Key`
- `Payments(ctx, ids)`
- `Events()`: the events feed

They work in-process, or remote with `PAYMENTS_URL`.

## Settings

| Setting                   | What                                                                                              |
| ------------------------- | ------------------------------------------------------------------------------------------------- |
| `PAYMENTS_TEST_PROVIDER`  | `on` or `off`: the fake provider. On by default only with `APP_ENV=local`; refused in production. |
| `PAYMENTS_STRIPE_API_URL` | Where the Stripe adapter calls, for a local mock of its API. Refused in production.               |
