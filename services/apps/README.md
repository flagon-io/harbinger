# apps

The registry of apps that reach a person's workspaces: each app, its versions, and each version's manifest
(`internal/manifest`). It grows into the OAuth 2.1 authorization server that grants them access, as
[Apps, authorization and MCP](../../docs/engineering/apps.md) plans.

Hosted by the API (`cmd/harbinger`), with no routes or tables yet. It grows the way
[services/example](../example/README.md) shows.
