# quotes

Quotes: priced offers to a customer, or a contact who isn't one yet, at one of their places, from the catalog, for
one-time work or a recurring plan, sent as a link the customer accepts and signs, or declines, without signing in.
Accepting makes what was sold: an agreement for each recurring line, and a job for the one-time work. An installable
app, never on by default; it needs Customers, the Catalog and Agreements, and makes jobs when Field service is
installed too. Hosted by the API (`cmd/harbinger`).

| What                                        | Where                                                                            |
| ------------------------------------------- | -------------------------------------------------------------------------------- |
| The service and the clients it calls        | [`quotes.go`](quotes.go)                                                         |
| A quote, as the API answers it              | [`types.go`](types.go)                                                           |
| Quotes: drafts, changes, the changes feed   | [`api.go`](api.go)                                                               |
| Who it's for, and its lines' prices         | [`lines.go`](lines.go)                                                           |
| Sending, revising and voiding               | [`send.go`](send.go)                                                             |
| The link: the customer's view and answer    | [`public.go`](public.go)                                                         |
| Making the agreements and the job           | [`fulfil.go`](fulfil.go)                                                         |
| Its events, for webhooks and other services | [`client`](client/client.go)                                                     |
| The demo's quotes                           | [`seed.go`](seed.go), from [`internal/seed`](../../internal/seed/demo_quotes.go) |
| Tables, under forced row-level security     | [`migrations/`](migrations/)                                                     |

## The API

Under `/workspaces/{workspaceId}`, with `quotes:read` and `quotes:write`, and answering 404 where Quotes isn't
installed.

| Operation                                  | Does                                                                              |
| ------------------------------------------ | --------------------------------------------------------------------------------- |
| `GET /quotes`, `POST /quotes`              | Lists them, newest first (`status`, `customer_id`, `number`, `q`); makes a draft. |
| `GET`, `PATCH`, `DELETE /quotes/{quoteId}` | Reads one; changes a draft; deletes a draft.                                      |
| `POST /quotes/{quoteId}/deliveries`        | Sends it, numbering it the first time, with a new link shown once.                |
| `POST /quotes/{quoteId}/revisions`         | Makes its next revision: a draft under the same number.                           |
| `POST /quotes/{quoteId}/status-changes`    | Voids it, with a reason.                                                          |
| `GET /quotes/changes`                      | What changed since a cursor, tombstones included: for copies kept offline.        |

And with no session, by the link's token: `GET /quote-links/{quoteLinkId}`, the quote as its customer sees it, and
`POST .../acceptances` and `POST .../declines`, their answer.

## A quote's life

`draft`, then `sent`, then `accepted` or `declined`; a sent quote past the end of its `expires_on`, in its zone, reads
as `expired` (worked out as it's read, never stored). A quote that's out can't change: revising it makes the next
revision, a draft under the same number, and sending that one makes the last `superseded`, its link stopped. `void`
withdraws one, with its reason. A draft is deleted; anything sent keeps its number and its record.

A quote is numbered when it's first sent, `Q-0001` and on, gapless in the workspace (`internal/sequence`, in the
transaction that sends it), never at draft, so a draft thrown away leaves no gap, and every revision and a voided
quote keep theirs (the playbook's [generated documents](https://www.syntaqx.com/docs/building-blocks/generated-documents)
and [document numbers](https://www.syntaqx.com/docs/fundamentals/identifier-conventions#document-numbers)).

Its lines are each a catalog item at the item's price when it's set, or one of the seller's, in the item's currency
and unit, copied and kept as quoted. A one-time line is work done once. A recurring line is a plan: its recurrence (in
the quote's zone), what its amount is the price of (`per`: each visit, or a period), and an optional first visit at a
price of its own, a start-up fee. Totals are what's paid once (one-time lines and first visits) and what recurs, by
per. Every line of a quote is in one currency.

## The link, and the customer's answer

Sending makes a link whose token is the workspace's ID and 32 random bytes, base64url: the workspace tells the link
where to look with no session, and the random part makes it unguessable. Only the token's SHA-256 is kept; the link is
in the send's answer once, and sending again makes a new one, stopping the last. A link opens only while its
workspace has Quotes.

Accepting records, as evidence ([electronic signatures](https://www.syntaqx.com/docs/compliance/electronic-signatures)):
the name the customer typed, the signature they drew (a PNG data URL, at most 200 KB), the version of the consent text
they agreed to (`ConsentVersion`, sent back from the link, 409 if it changed meanwhile), the SHA-256 of the quote as
they were shown it (the link's document, as deterministic JSON), and the server's time, the client's address and
browser. An acceptance is written once: a trigger refuses any change, and only a workspace's purge removes it.

## What accepting makes

Acceptance takes the IDs of what it makes there and then (an agreement for each recurring line, and a job for the
one-time lines when the quote is a customer's at one of their places and the workspace has Field service), records
`quotes.quote.accepted`, and queues `quotes.fulfil`. That job makes each through its owner's client, with the workspace
named, as the acceptance came with no session: `agreementsclient.Create` (Agreements' `/agreement-creations`) and
`fieldserviceclient.Create` (Field service's `/job-creations`, each line at the price it was quoted at, its ID the
quote line's). The same IDs again are the same agreement and job, so a retry never makes a second. The quote's
`fulfilment` says how it went: `pending`, `done`, or `failed` with `fulfilment_error` when an app refused. A contact's
quote makes nothing: there's no customer yet, and a recurring line needs a place to be sent at all.

## Events

`quotes.quote.sent`, `quotes.quote.accepted` and `quotes.quote.declined`, public, under `quotes:read`, declared in
[`client`](client/client.go), each recorded in the transaction of its change. Webhooks follow them.

## Not built yet

- **Tax.** Totals are before tax: lines keep their tax behavior and code from the catalog, and a tax engine adds tax
  to the totals when it lands, as a quote's estimate until the invoice finalizes
  ([sales tax](https://www.syntaqx.com/docs/money/sales-tax#tax-is-a-quote-until-the-invoice-finalizes)).
- **Sending mail.** Quotes doesn't deliver the link yet: `deliveries` keeps the address it's going to and answers
  `delivered: false`, and the seller hands the link over. Delivering it, and the signed copy after acceptance, is
  Messaging's, through its client, once Quotes calls it.
- **A rendered document.** The printable view is the app's page, and the evidence is the hash of the quote's JSON as
  shown. The rendered file, kept in Files write-once with its hashes, and consent to electronic records as its own
  record, are next ([open work](../../docs/engineering/open-work.md#signatures-ours-or-a-providers)).
- **An e-signature provider.** Signing is our own ceremony; a workspace connecting a provider instead comes with the
  connectors' registry.
- **The address's location.** The client's address is kept; its approximate location, from a GeoIP file, comes with
  [the client's location](../../docs/engineering/open-work.md#the-clients-location-for-evidence).
- **Options and approvals.** One set of lines a quote: no good-better-best options, and no discount approval bands.
