# apps

The registry of apps that reach a person's workspaces: each app, its versions, and each version's manifest
(`internal/manifest`). It grows into the OAuth 2.1 authorization server that grants them access, as
[Apps, authorization and MCP](../../docs/engineering/apps.md) plans.

Hosted by the API (`cmd/harbinger`). Its registry's tables are in `migrations/`, with our first pre-registered client,
`harbinger-local`, for tools on a person's own computer; it has no routes yet. It grows the way
[services/example](../example/README.md) shows.

When a person deletes their account, identity asks this service, through its client, to revoke every app they've let
in (`/closures`): each grant is kept, revoked, and its tokens with it, and their pending authorization requests go.
Their grants are part of their account's export (`/person-exports`).
