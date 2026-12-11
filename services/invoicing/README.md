# Invoicing

Invoicing is the foundation app that bills a workspace's customers. It covers:

- invoices, line by line, from catalog items or free text
- tax by place
- payments applied to invoices, and credit notes
- customers' balances and aging
- autopay
- late fees
- invoices made from done jobs and from agreements

It reads customers, the catalog, jobs and agreements through their clients. It charges through Payments' client.

It follows the owner's playbook on:

- [document numbers](https://www.syntaqx.com/docs/fundamentals/identifier-conventions#document-numbers) and
  [numbering](https://www.syntaqx.com/docs/building-blocks/generated-documents#numbering)
- [dunning](https://www.syntaqx.com/docs/money/subscriptions#dunning)

## An invoice's life

| Status          | What                                                                  |
| --------------- | --------------------------------------------------------------------- |
| `draft`         | Being written: its lines change freely, and it can be deleted.        |
| `open`          | Issued: numbered, due, and never changed again. Payments apply to it. |
| `paid`          | Nothing left owing, by payments and credit notes together.            |
| `void`          | Cancelled. Only allowed with nothing paid or credited.                |
| `uncollectible` | Written off: it takes no more payments.                               |

`POST /invoices/{id}/status-changes` moves an invoice. Issuing does four things:

1. It taxes the invoice again, as of that day.
2. It gives the invoice the workspace's next number (`INV-0001`). Numbers run in one gapless series per workspace,
   taken in the issuing transaction. Credit notes have their own series (`CN-0001`).
3. It sets the due date from the workspace's net days.
4. It schedules autopay, if the customer has it on.

An issued invoice is revised by a credit note (`POST /invoices/{id}/credit-notes`), never edited. A credit note
credits a line's amount at the line's original tax rate.

## Tax

Tax goes through the tax contract in [`internal/tax`](../../internal/tax/tax.go). It finds a rate by the place the work
is for, then calls `tax.Apply`, which works for tax-exclusive and tax-inclusive prices. Each line's tax is rounded on
its own, half to even, in minor units. For example, three lines of 19.99 at 8.875% are 0.531 in tax, never 0.532.

The provider that ships is the workspace's own table (`/tax-rates`). The most specific rate for the place's country,
region and the item's tax code wins.

| Rate on file | Line's reason    | Tax        |
| ------------ | ---------------- | ---------- |
| None         | `not_registered` | Nothing    |
| `0`          | `zero_rated`     | Nothing    |
| Any other    | `taxable`        | The amount |

A Delaware rate is `0`.

## Payments, balances and aging

`POST /invoices/{id}/payments` records a payment taken outside: cash, a check, a bank transfer. Payments are appended,
never changed. A payment can be partial, but never more than the balance (422).

`POST /invoices/{id}/charges` charges the customer's default method through Payments. It takes an `Idempotency-Key`,
and one key charges once.

`/customer-balances` answers what each customer owes, per currency. `/receivables?as_of=` ages the open invoices by
days past due as of a date:

| Bucket    | Days past due |
| --------- | ------------- |
| `current` | Not yet due   |
| `1_30`    | 1 to 30       |
| `31_60`   | 31 to 60      |
| `61_90`   | 61 to 90      |
| `over_90` | Over 90       |

Only invoices issued, and payments received, by that date count.

## Autopay

A customer with autopay on (`PATCH /customer-balances/{customerId}`) is charged their default method when an invoice
is issued. If the charge fails:

- A soft decline is retried after 3, 7 and 14 days by default. The workspace can change this with
  `autopay_retry_days`.
- A hard decline stops autopay for that invoice at once.

A charge that is still processing is checked again in an hour. Every attempt is kept on the invoice. Every charge's key
is fixed per attempt, so a retried job never charges twice.

## Late fees and batches

`POST /invoice-batches` makes invoices from one of four sources, over a date range:

| Source       | What it bills                                                                         |
| ------------ | ------------------------------------------------------------------------------------- |
| `jobs`       | Every done, uninvoiced job, through Field service's client (`DoneJobs`).              |
| `visits`     | Completed agreement visits priced per visit, through Agreements' client (`Billable`). |
| `agreements` | Each period of agreements priced per period.                                          |
| `late_fees`  | A late fee for each invoice past due by the workspace's days.                         |

Each source is billed once. An invoice remembers its source, and the database refuses a second live invoice for the
same one. A single done job is invoiced with `job_id` on `POST /invoices`.

- **Late fees** are new invoices, flat or a percent of the balance. The late invoice is never changed.
- **Agreement periods** are counted from the agreement's start, by calendar months. A period that starts on the 31st
  bills on the last day of shorter months, and never drifts.
- **Billing agreements daily**: with `bill_agreements` on in `/invoicing-settings`, a daily job bills agreements'
  periods automatically.

## Events

Namespaced by the app:

| Type                               | When                                 |
| ---------------------------------- | ------------------------------------ |
| `invoicing.invoice.issued`         | An invoice is issued.                |
| `invoicing.invoice.paid`           | Nothing is left owing on it.         |
| `invoicing.invoice.payment_failed` | An autopay or a charge on it failed. |

## The client

`services/invoicing/client` serves the events feed, in-process or remote with `INVOICING_URL`.
