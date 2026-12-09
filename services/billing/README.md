# billing

The payment provider's side of a workspace: its customer at the provider, the card on file, and the provider's word
about them. Off unless the install is set up to bill (`BILLING_PROVIDER`): then every operation is 404, and nothing
here runs. How billing works, and why: [Billing and entitlements](../../docs/engineering/billing.md).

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
- **Its internal endpoint**, through its client (`client/`): `POST /forgotten-workspaces`, tenants' as it deletes a
  workspace, which deletes the workspace's customer at the provider, with its cards, and its account.
- **The plan** is tenants': billing moves it through tenants' client (`services/tenants/client`, `MovePlan`), over
  HTTP, never its tables, while it holds the account's lock. A card on file makes the workspace Pay as you go; its
  removal, Free.
- **What changes** it records to the security log: `workspace.payment_method.added` and `.removed`.
