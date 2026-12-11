# billing

The payment provider's side of a workspace: its customer at the provider, the card on file, and the provider's word
about them, and every workspace's usage. The provider's side is off unless the install is set up to bill
(`BILLING_PROVIDER`): then its operations are 404. The usage ledger and a workspace's month work in either mode. How billing works, and why: [Billing and entitlements](../../docs/engineering/billing.md).

- **Its table** (`migrations/`): `billing.accounts`, one row a workspace (its `tenant_id`), under forced row-level
  security: the provider's customer ID, the card's ID, brand and last four digits, and when the provider made the
  setup behind it, so an older setup's event never displaces it. Never a card number: cards are added on the
  provider's hosted page.
- **The provider** is an interface, `Provider` (`provider.go`): make a customer, start a hosted page to add a card,
  make a card the default, detach one, delete a customer, and read a signed event. `stripe.go` is Stripe's, on stripe-go, tested against
  stripe-mock (`make up` runs it) and against payloads signed as Stripe signs them.
- **Its operations** (`billing.go`), for a workspace's owners: list its payment methods, start adding one
  (`POST /workspaces/{workspaceId}/payment-method-setups`, which answers the hosted page's URL), and remove one. And
  the provider's webhook, `POST /billing-events`, public and checked by its signature alone, before anything reads
  the body.
- **The usage ledger** (`usage.go`), `billing.usage_events`, in either mode: every meter's usage, one row an event,
  a measurement with its dimensions (what its price may vary on), its recorder's identifier unique in its workspace and
  meter, so a retry counts once. Recorded through the client's `Record` (`POST /usage-events`); the edge records API
  and MCP requests in batches (`internal/metering`), and the ai service each metered model call's tokens, a kind an
  event, on its model (`services/ai/billing.go`).
- **Rating** (`rating.go`): a month's tokens, by meter and model, priced at the models' published prices into the
  catalog's `ai` meter, the prices asked of the ai service through its client (`services/ai/client`, `ModelPrices`),
  as the model registry has them then. Tokens on a model with no price aren't rated: the month says so.
- **A workspace's month** (`month.go`): `GET /workspaces/{workspaceId}/billing-periods/current`, for its owners in
  either mode, the month so far rated on Free and on Pay as you go by `entitlements.Bill`, projected to its end, with
  each limit checked as enforcement checks it, from tenants' standing (`Standing`, through its client) and the ledger,
  rated. What the
  Billing page shows, and `harbinger billing preview` prints.
- **Its internal endpoints**, through its client (`client/`): `POST /forgotten-workspaces`, tenants' as it deletes a
  workspace, which deletes the workspace's customer at the provider, with its cards, its account and its ledger; and
  `POST /usage-events`.
- **The plan** is tenants': billing moves it through tenants' client (`services/tenants/client`, `MovePlan`), over
  HTTP, never its tables, while it holds the account's lock. A card on file makes the workspace Pay as you go; its
  removal, Free.
- **What changes** it records to the security log: `workspace.payment_method.added` and `.removed`.
