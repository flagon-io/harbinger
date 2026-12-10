# apps

The registry of apps and the OAuth 2.1 authorization server that grants them access, as
[Apps, authorization and MCP](../../docs/engineering/apps.md) describes: each app, its versions, and each version's
manifest (`internal/manifest`); consent, codes, tokens and their refresh and revocation; a person's authorized apps
and a workspace's apps with access; the apps a workspace registers, their versions and client secrets
(`registered.go`, `secrets.go`); and the apps installed on a workspace, with their requests (`installations.go`).

Hosted by the API (`cmd/harbinger`). Its tables are in `migrations/`, with our first pre-registered client,
`harbinger-local`, for tools on a person's own computer. It grows the way [services/example](../example/README.md)
shows.

What it tells people goes through identity (`Teller`), and what it asks of workspaces through tenants' client
(`Members`): who belongs where, a workspace's roster and its owners and admins, and workspaces' names. When a person
leaves a workspace, tenants tells this service (`/departures`), which takes the workspace from their grants and emails
them once per grant changed (`managers.go` and `notify.go` hold the emails).

When a person deletes their account, identity asks this service, through its client, to revoke every app they've let
in (`/closures`): each grant is kept, revoked, and its tokens with it, and their pending authorization requests go.
Their grants are part of their account's export (`/person-exports`).
