---
title: Apps, authorization and MCP
description:
  How apps reach a person's workspaces through OAuth 2.1 and the MCP server, and how installable apps and hosted UI
  extensions grow out of the same registry.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Phase 1 is built, and so are phase 2's developer surface and installations
([registered apps](#registered-apps), [installable apps](#installable-apps)); the rest is a design. People and other
companies build on Harbinger through three things, all in the API's one binary:

- **One app registry.** An app is an entry with versions. Each version is a **manifest**: one declarative document
  listing everything the app asks for. The manifest is the single source of truth from registration through consent
  and installation.
- **One OAuth 2.1 authorization server.** It issues opaque, checksummed tokens, each bound to one resource, the REST
  API or the MCP server. The edge proves them the way it proves a personal access token.
- **One MCP server**, at `mcp.useharbinger.com`: the API's binary, on a host of its own. Its tools are the documented Huma operations, and each tool call
  runs through the same edge as an API request.

Apps come in two kinds, in one registry:

| Kind                | Acts as                                         | Where                                                | Ships  |
| ------------------- | ----------------------------------------------- | ---------------------------------------------------- | ------ |
| **OAuth app**       | A person, within the scopes they grant          | Only the workspaces the person picks at consent      | First  |
| **Installable app** | Itself (a bot), or a person within both's reach | The workspaces an owner or admin installs it on      | Second |
| (either, later)     | Adds **hosted UI extensions** and its own tools | Sandboxed frames inside the product, in its installs | Third  |

MCP clients are OAuth apps. Tenancy doesn't change: a token never decides a tenant. The edge turns
`/workspaces/{workspaceId}` into the tenant only through the caller's membership and, for an app's token, its grant as
well. Another workspace is 404.

The specifications this design follows, and the versions read, are listed [at the end](#specifications-read). The open
questions, each with what would reopen it, are in [Decided, and when to revisit](#decided-and-when-to-revisit).

## The decisions, and why

1. **One registry, two kinds of app, versioned manifests**, in a new service, `apps` ([the registry](#the-registry)).
   Installable apps and hosted UI extensions then arrive as additions, not a second system: `manifest_version` 1
   defines `oauth`, `installation`, `tools`, `extensions` and `connect_origins` from the start, and every grant and
   installation records the version it accepted.
2. **Our own authorization server, in the API** ([the authorization server](#the-authorization-server)). The issuer
   is the API's origin, the token and revocation endpoints are the API's, and the authorization endpoint is the product's page
   (`app.`), since only the product holds the person's session. Not a hosted identity provider: grants are tied to workspaces,
   memberships and our scope catalog, which only we know.
3. **Opaque, checksummed tokens, not JWTs** ([credentials](#credentials)). The issuer and the resource servers share a
   process and a database, so a lookup is local, and in exchange revoking or narrowing a grant takes effect at once.
4. **PKCE S256 for every client, exact redirect URIs** (loopback's port excepted), and `iss` on every authorization
   response (RFC 9207), as OAuth 2.1 and the MCP spec ask.
5. **Client ID Metadata Documents and pre-registration; no Dynamic Client Registration**
   ([client registration](#client-registration)). The MCP spec says the first **SHOULD** be supported, and deprecates
   the last. Documents are fetched through one guarded fetcher; a client's logo never is.
6. **One resource per token** ([audience](#audience)). The REST API and the MCP server are separate audiences, and the
   edge refuses a token at the other. Sessions and personal access tokens aren't taken by the MCP server.
7. **Grants narrow, membership decides** ([the edge](#the-edge)). The edge requires the membership **and** the grant;
   either missing is 404. Write scopes and "all workspaces" ask for a recent sign-in.
8. **One vocabulary** ([scopes and permissions](#scopes-and-permissions)). An installable app's permissions are the
   same `<resource>:<action>` scopes. Scopes, events, MCP tools and extension points are registries the core owns,
   which apps write to under their own namespace.
9. **The MCP server is in the API's binary** ([the MCP server](#the-mcp-server)), stateless, its tools generated from
   the Huma operations that opt in. Each tool call runs in-process through the API's router and edge, so scopes,
   workspaces, rate limits and logs are the API's own, and no token is passed through.
10. **OAuth and MCP endpoints are plain handlers**, outside the house rules, since they speak their specifications'
    wire formats (form-encoded requests, `{"error": …}`, JSON-RPC). The operations the product calls to run consent follow
    every house rule.
11. **Hosted UI extensions run in sandboxed frames** ([hosted UI extensions](#hosted-ui-extensions)), an origin per
    app, and talk to the product only through a `postMessage` bridge. The frame never holds a token, and the product's
    Content-Security-Policy gains one reviewed `frame-src` entry, never an origin per app.
12. **A security log as a platform package** ([the security log](#the-security-log)), `internal/securitylog` with its
    own schema, since what it records comes from every service.

What they cost:

- Every request with an `hba_` costs a lookup, as sessions and personal access tokens already do.
- A client that supports only Dynamic Client Registration can't connect.
- An MCP client and a REST client of the same app need a token each, one per resource.
- Two refreshes racing with the same refresh token look like theft and revoke the family, so clients serialize
  refreshes.
- `/oauth/*` and the MCP server's host aren't in the OpenAPI document: they're documented in their metadata and in prose.
- Every cross-workspace list filters by the grant (`Principal.InWorkspace`), and its tests prove it with two
  workspaces.

## What ships when

| Phase                   | Ships                                                                                                                                                                                                                                      |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 1. OAuth and MCP        | The registry and manifests; the authorization server with Client ID Metadata Documents and first-party pre-registration; consent; Settings › Applications; workspace settings' apps with access; the security log; the MCP server's tools. |
| 2. Installable apps     | The developer surface (registering apps, publishing versions, keys, client secrets); installations; installation tokens; user-to-server tokens; the event catalog; signed webhooks.                                                        |
| 3. Extending the inside | Hosted UI extensions; tools an app adds to the MCP server (built: [tools apps add](#tools-apps-add)); scopes, events and extension points that apps register.                                                                              |

Phase 1 lays the seams that make phases 2 and 3 additions rather than rewrites:
[the seams](#seams-the-first-prs-lay).

## The registry

### Apps and versions

An **app** is who the person sees on a consent screen: its name, its owner, its logo, whether we've verified it. An
**app version** is what it asks for: one manifest, immutable once published. Every grant and installation records
the version it accepted. A new version of a third-party app that asks for more takes effect only when someone accepts
the difference. Until then, existing grants and installations keep what they accepted. Harbinger's own apps are kept
on their current version instead: a new one applies to every installation at once
([the marketplace](marketplace.md#updates-that-ask-for-more)).

Every client is an app, even one we only know from its metadata document:

| Source                 | How it enters the registry                                                                                                                                        | Phase |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- |
| Client ID Metadata     | The first authorization request naming its URL. We fetch the document and record it as an app with `source = metadata_document`, its version the document's hash. | 1     |
| First-party, seeded    | A migration: our own clients, pre-registered. The first is `harbinger-local`, for agents and scripts that publish no metadata document (below).                   | 1     |
| Registered by its team | The developer surface: a workspace's owners and admins register it and publish versions ([registered apps](#registered-apps)).                                    | 2     |

### Registered apps

**A workspace owns every app its team registers**, never a person:

- **Apps outlive the people who make them.** Someone leaves, and their app keeps running for every workspace that
  installed it, managed by whoever runs the workspace now. Nothing waits on moving it out of a departed person's
  account.
- **One ownership model.** Who may change an app is who may change the workspace: its owners and admins, by the role
  they already hold, with nothing per app to grant or audit.
- **Everything is in a workspace.** There's no personal space to build an app in: a developer makes a workspace for
  it, as for anything else.

Owners and admins manage the workspace's apps at Workspace settings › Developer settings › Apps (`/<slug>/settings/apps`). A
member of the workspace is 403 there, and anyone outside it 404. Each action is written to the workspace's security
log. A script or an app calls these with a token holding `apps:read` or `apps:write`, a workspace scope, so an app's
token reaches only the apps of workspaces its grant does. Client secrets and deleting an app stay a signed-in
session's (`auth.SessionOnly()`): a secret signs in as the app, and deleting one ends it for every workspace, so
neither is a token's. Each new client secret emails the workspace's owners and admins.

| Operation                                                      | Does                                                                                                                                             |
| -------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `POST /workspaces/{workspaceId}/apps`                          | Registers an app, with its first version as a draft, and a confidential OAuth client. The slug is the app's for good, deleted or not.            |
| `GET /workspaces/{workspaceId}/apps`                           | The workspace's apps.                                                                                                                            |
| `GET`, `PATCH`, `DELETE /apps/{appId}`                         | One app. A change to what it asks for (name, links, redirect URIs, scopes, webhook URL) goes into its draft; deleting asks for a recent sign-in. |
| `GET /apps/{appId}/versions`, `PATCH .../versions/{versionId}` | Its versions; `state: published` publishes the draft, which becomes the current version.                                                         |
| `POST`, `GET /apps/{appId}/client-secrets`, `DELETE .../{id}`  | Its client's secrets (`hbk_`): shown once, two live at a time for rotation; making one asks for a recent sign-in.                                |

What the form takes becomes a manifest, validated as one: an `oauth` section when the app lists redirect URIs or
OAuth scopes, its auth method `client_secret_basic`, and an `installation` section when it asks anything of a
workspace. Each scope comes with the reason shown at consent and install. A name or slug can't say Harbinger: only our
own apps do. A webhook URL must be on a public host. `visibility` (`private`, the default, or `public`) applies at
once rather than through a draft: a private app is installed only on its own workspace, a public one on any.

Publishing a version that asks no installation for more than it accepted upgrades them at once; one that asks for more
becomes an upgrade request in each ([installable apps](#installable-apps)). A deleted app's tokens stop working, its
slug is never reused, and its installations show it as deleted.

### The manifest

A manifest is JSON, validated against a schema we version (`manifest_version`, starting at 1). It's the same document
whether a developer writes it or we synthesize it from a client's metadata document. A metadata-document client's
manifest has only `oauth`, with no scope list, so it may ask for any scope an OAuth token may hold. An app registered
by its team may ask for no scope beyond its manifest's; the authorization server refuses one that does with
`invalid_scope`.

```json
{
  "manifest_version": 1,
  "slug": "field-scheduler",
  "name": "Field Scheduler",
  "description": "Plans visits from your open deals.",
  "version": "1.4.0",
  "homepage_url": "https://scheduler.example.com",
  "privacy_policy_url": "https://scheduler.example.com/privacy",
  "terms_url": "https://scheduler.example.com/terms",
  "oauth": {
    "redirect_uris": ["https://scheduler.example.com/oauth/callback"],
    "token_endpoint_auth_method": "private_key_jwt",
    "scopes": [{ "name": "user:read", "reason": "Shows your name on plans you make." }]
  },
  "installation": {
    "scopes": [
      { "name": "crm.deals:read", "reason": "Reads open deals to plan visits." },
      { "name": "crm.deals:write", "reason": "Notes the planned visit on the deal." }
    ],
    "events": ["crm.deal.created", "crm.deal.closed"],
    "webhook_url": "https://scheduler.example.com/harbinger/webhooks"
  },
  "permissions": [
    {
      "name": "field-scheduler.visit:plan",
      "description": "Plan visits for the workspace's crews.",
      "scope": "crm.deals:write",
      "admins": true
    }
  ],
  "tools": [
    {
      "name": "plan-visit",
      "description": "Plans a visit for a deal and returns the proposed time.",
      "url": "https://scheduler.example.com/harbinger/tools/plan-visit",
      "input_schema": { "type": "object", "properties": { "deal_id": { "type": "string" } }, "required": ["deal_id"] },
      "scopes": ["crm.deals:read"]
    }
  ],
  "extensions": [
    {
      "id": "schedule",
      "point": "workspace.sidebar.page",
      "title": "Schedule",
      "bundle": "dist/schedule/index.html",
      "scopes": ["crm.deals:read"]
    },
    {
      "id": "deal-panel",
      "point": "crm.deal.panel",
      "title": "Visits",
      "bundle": "dist/deal-panel/index.html",
      "scopes": ["crm.deals:read"]
    }
  ],
  "connect_origins": ["https://api.scheduler.example.com"]
}
```

What validation enforces, at publish and again at load:

- Every scope is in the catalog, and may be held by the credential kind its section implies: `oauth` scopes by an
  OAuth token, `installation` scopes by an installation token. User scopes (`user:*`) never go in `installation`,
  since a bot has no user.
- Every scope a tool, extension or event needs is one of the installation's. An extension's or tool's scopes are a
  subset of its app's, never a way around them.
- Every event and extension point exists in its registry. Tool names are unique within the app, and are exposed as
  `<app slug>.<tool name>`.
- URLs are `https`, except loopback redirect URIs, whose port isn't matched. Redirect URIs have no wildcards and no
  fragments. Custom schemes wait for registered native apps (phase 2), which will say so in the manifest.
- An app asks for `oauth`, `installation` or both. Tools and extensions need `installation`, since they act within
  one. An extension has a `bundle` (a relative path inside it) or a `url`, never both.
- `permissions` declares the app's own permissions, which roles and teams grant where it's installed
  ([declaring permissions](permissions.md#declaring-permissions)): each named under the app's slug and never one the
  core declares, unique, described, with one of the installation's scopes, at most 50. They need `installation`.
- `connect_origins` lists every origin an extension may talk to. It's shown at install, and it becomes the bundle's
  `connect-src` ([Hosted UI extensions](#hosted-ui-extensions)).

Three more sections, read now, describe how an app installs and how it's listed:

- `requires`: the apps it builds on, each `{"app": "<slug>", "version": ">=N"}`, installed with it. Any app may
  require Harbinger's own apps, never a bundle, itself, or an app the registry doesn't have; a range no version
  satisfies is refused. Every manifest is validated against the same registries, Harbinger's and anyone's.
- `configuration`: `{"version": N}`, the version of the configuration it installs as data. An installation records
  it. What a configuration holds is the objects and fields design's
  ([open work](open-work.md#the-foundations-designs)); until it lands, installing one records the version and applies
  nothing.
- `listing`: who it's for (`audience`, a sentence), what installing it adds (`adds.objects`, `adds.pages`) and the tags
  that match it to a business (`tags.activities`, `tags.sizes`, `tags.sells`, by the official catalog's slugs).

The `crm.*` scopes, events and extension points above are an app's, which phase 3 registers: until then a manifest
naming them is refused. Today the identity, the links, `oauth`, `installation`, `requires`, `configuration` and
`listing` are read. The rest of the schema is defined now, so manifests written later don't need a new version for
these sections. A manifest with a section its `manifest_version` doesn't define is refused; a section added to version
1 later (an app's offline sync scope, say) is additive, since every manifest written before stays valid.

### The data model

Each table belongs to one service and lives in its schema. Tables with a `tenant_id` have it leading their indexes,
with row-level security forced and a policy, as every tenant-owned table does.

| Table                           | Service    | Holds                                                                                                                                                                                                                                  | Tenant-owned | Phase |
| ------------------------------- | ---------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------ | ----- |
| `apps.apps`                     | `apps`     | An app: slug, name, owner, `source` (`first_party`, `metadata_document`, `registered`), verified, status, and its current version: what a new grant accepts.                                                                           | No           | 1     |
| `apps.app_versions`             | `apps`     | A version: `manifest` (jsonb), `manifest_version`, its SHA-256 (of jsonb's canonical text), state (`draft`, `published`, `retired`), a trigger holding it.                                                                             | No           | 1     |
| `apps.clients`                  | `apps`     | An OAuth client of an app: `client_id` (generated, or the metadata document's URL), public or confidential, auth method, the document's fetch and cache times, its last refresh its host refused, and whether an operator imported it. | No           | 1     |
| `apps.redirect_uris`            | `apps`     | A registered client's exact redirect URIs. A metadata-document client's come from its document.                                                                                                                                        | No           | 1     |
| `apps.authorizations`           | `apps`     | A person's grant to a client, one per person and client: scopes, `workspace_mode` (`all` or `selected`), the app version accepted, last used, revoked.                                                                                 | No, by user  | 1     |
| `apps.authorization_workspaces` | `apps`     | The workspaces a `selected` grant reaches, with `user_id` and `client_id` repeated, so a workspace's admins and the person can each see their side.                                                                                    | Yes          | 1     |
| `apps.authorization_requests`   | `apps`     | A pending consent: client, redirect URI, PKCE challenge, scopes, resource, state, for 10 minutes.                                                                                                                                      | No, by user  | 1     |
| `apps.authorization_codes`      | `apps`     | A code's hash, bound to its client, redirect URI, challenge, scopes and resource; 60 seconds, used once.                                                                                                                               | No           | 1     |
| `apps.token_families`           | `apps`     | One chain of refresh tokens, started by one code exchange: what reuse detection revokes.                                                                                                                                               | No           | 1     |
| `apps.access_tokens`            | `apps`     | An access token's hash and hint, its family, scopes, resource and expiry; later its installation.                                                                                                                                      | No           | 1     |
| `apps.refresh_tokens`           | `apps`     | A refresh token's hash, its family and parent, when it was used.                                                                                                                                                                       | No           | 1     |
| `apps.client_secrets`           | `apps`     | A confidential client's secrets, hashed, two at a time for rotation.                                                                                                                                                                   | No           | 2     |
| `apps.app_keys`                 | `apps`     | An app's public keys (JWK), by `kid`, for its JWTs and `private_key_jwt`.                                                                                                                                                              | No           | 2     |
| `apps.installations`            | `apps`     | An app on a workspace: the app version accepted, scopes, status (`active`, `suspended`), who installed it.                                                                                                                             | Yes          | 2     |
| `apps.installation_requests`    | `apps`     | A newer version's request for more, waiting for an owner or admin; also a member's request to install.                                                                                                                                 | Yes          | 2     |
| `apps.installation_tokens`      | `apps`     | An installation token's hash, its installation, scopes and expiry.                                                                                                                                                                     | Yes          | 2     |
| `webhooks.endpoints`            | `webhooks` | Where events go: a workspace's own endpoint, later an app's `webhook_url` too: its URL, description, whether it's active, and the event types it receives.                                                                             | Yes          | 1     |
| `webhooks.secrets`              | `webhooks` | An endpoint's `whsec_` signing secrets, [sealed](secrets.md) with a hint beside each: the current one, and the one before for a day after a rotation.                                                                                  | Yes          | 1     |
| `webhooks.deliveries`           | `webhooks` | One event sent to one endpoint: its payload, its state (`pending`, `succeeded`, `failed`) and when it's next tried.                                                                                                                    | Yes          | 1     |
| `webhooks.attempts`             | `webhooks` | Each try at a delivery: the request's headers, the response's status, headers and first 4 KB, or why it couldn't be sent.                                                                                                              | Yes          | 1     |
| `webhooks.jobs`                 | `webhooks` | The service's [job queue](architecture.md#background-jobs): a delivery's job, by its ID and its workspace's, holding nothing of the delivery itself, and each workspace's re-sealing.                                                  | No           | 1     |
| `webhooks.subscriptions`        | `webhooks` | Which event types an app's endpoint receives in a workspace, and for which installation.                                                                                                                                               | Yes          | 2     |
| `securitylog.user_events`       | platform   | What happened to a person's account: [the security log](#the-security-log).                                                                                                                                                            | No, by user  | 1     |
| `securitylog.workspace_events`  | platform   | What happened in a workspace.                                                                                                                                                                                                          | Yes          | 1     |

`apps` is a new service, and owns everything above in its schema. It never reads identity's or tenants' tables. It
learns who's calling from the principal (`internal/auth`). Services talk only over HTTP, against each other's
contracts, even in one process: what apps needs of tenants (a person's membership) it asks through tenants' client,
and what the edge needs of apps (proving an `hba_`, with its grant) it asks through apps' client, against an internal,
unpublished endpoint. Each client hands its request straight to the service's handler in-process, with no network
and no retries, or, when `APPS_URL` (or `TENANTS_URL`) says another process runs it, sends it over the private
network with deadlines and retries.
Neither imports the other's Go package. The webhooks service learns of installations and their subscriptions from the
apps service's events, never its tables.

Each service records its own events in its own schema, with the change ([events](events.md#events)); the webhooks
service follows every service's public events and only delivers them. Its job queue, `webhooks.jobs`, is its one table without a `tenant_id`: a
delivery's job holds the delivery's ID and its workspace's, so the job runner claims work across workspaces with `FOR
UPDATE SKIP LOCKED`, then the job reads and writes the delivery itself in its workspace, under row-level security.

Tables "by user" have no `tenant_id`. Their rows are a person's across workspaces, read under `database.AsUser`, the
way memberships are. A policy matches `user_id` to `app.user_id`, and errors when none is set.
`authorization_workspaces`' policy lets a workspace see and remove its rows, and only the person add them: an admin
never adds to a member's grant.

A workspace reads the grants reaching it in its tenant (`database.InTenant`), through a second policy on
`authorizations`, `workspace_view`, for reading alone: a live grant with a row for the workspace, or a grant to every
workspace whose person is one of its members. An `all` grant has no rows, since it reaches whichever workspaces its
person is in, now or later, so the workspace finds it the way the edge does, by membership: apps asks tenants for the
workspace's roster through its client (`POST /rosters`) and names its members for the transaction
(`app.member_ids`), which the policy reads. Membership is tenants' answer, as it is at the edge; the rows a selected
grant reaches through stay Postgres's alone. A workspace never changes a grant: taking itself from one is done as the
grant's person, once the workspace has found the grant reaching it.

## Credentials

Every token is made by `credential.New` with its own prefix: random base62, a CRC32 checksum, a SHA-256 hash stored,
the last four characters kept as its hint. The edge refuses a mistyped one without a lookup, and secret scanners can
recognize each kind.

| Prefix | Kind (`credential.Kind`) | What it is                                                                    | Lifetime                        | Phase |
| ------ | ------------------------ | ----------------------------------------------------------------------------- | ------------------------------- | ----- |
| `hbs_` | `session`                | A signed-in session (exists).                                                 | As today                        | —     |
| `hbp_` | `personal_access_token`  | A person's token for a script (exists).                                       | Up to 366 days, or never¹       | —     |
| `hbw_` | `workspace_access_token` | A workspace's own token, acting as it, no person (exists).                    | Up to 366 days, or never¹       | —     |
| `hbd_` | (not a bearer)           | A directory sync token: only its workspace's SCIM endpoint takes it (exists). | Until revoked                   | —     |
| `hba_` | `oauth_access_token`     | An app's access token, acting as a person.                                    | 1 hour                          | 1     |
| `hbr_` | (not a bearer)           | A refresh token: only the token endpoint takes it.                            | 30 days idle, rotated every use | 1     |
| `hbc_` | (not a bearer)           | An authorization code: only the token endpoint takes it.                      | 60 seconds, once                | 1     |
| `hbk_` | (not a bearer)           | A confidential client's secret.                                               | Until rotated                   | 2     |
| `hbi_` | `installation_token`     | An installation's token, acting as the app itself.                            | 1 hour, not refreshable         | 2     |

¹ `expires_at` is required when one's made: a time at most 366 days ahead, or `null`, sent explicitly, for a token that
never expires. Leaving it out is 422, so nobody gets a token that never expires by omission. The forms offer 7, 30, 60
and 90 days and a year, then "No expiration" last, warning that a token that never expires is a risk; a personal
token starts at 30 days, a workspace's at 90. One that never expires is marked "Never expires" wherever it's listed or
shown, and the email saying it was made says so. A workspace's [maximum token
lifetime](workspaces.md#maximum-token-lifetime) refuses, in that workspace alone, a token made to work longer or
forever, an app's line of `hba_` tokens by how long ago the person last authorized it.

A user-to-server token is an `hba_` with an installation attached, not a kind of its own: it acts as a person, within
the installation's reach as well.

**Opaque, not JWTs.** The authorization server and the resource servers are one process with one database, so a
lookup is a local query, which the edge already makes for every session and personal access token. In exchange:

- revoking takes effect on the next request;
- narrowing a grant narrows its live tokens at once, since the edge reads the grant's current scopes;
- no signing keys to rotate for our own tokens;
- nothing in a token that a client could read and come to depend on.

The one JWT we verify is an installable app's own assertion, signed with its private key ([Installable
apps](#installable-apps)). We never issue one to anyone outside. A service in a process of its own never sees a
caller's token at all: the API proves it, and passes what it proved on in a service token, a JWT only the API's
processes sign and read, on the private network
([service tokens](architecture.md#service-tokens)).

## The authorization server

### Endpoints

The issuer is the API: `https://api.useharbinger.com` (`.dev` on staging), built from `PUBLIC_URL`, never from a
request's `Host`. Consent needs the person's session, and only the product holds it, so the authorization endpoint is
the product's page, on its `app.` host. Its other endpoints are the API's, but for the MCP server's resource metadata,
which is on the MCP server's host (RFC 9728 puts it beside the resource):

| Endpoint                                      | Where  | Spec             | Does                                                                               |
| --------------------------------------------- | ------ | ---------------- | ---------------------------------------------------------------------------------- |
| `GET /.well-known/oauth-authorization-server` | API    | RFC 8414         | The server's metadata.                                                             |
| `GET /.well-known/oauth-protected-resource`   | API    | RFC 9728         | The REST API's resource metadata.                                                  |
| `GET /.well-known/oauth-protected-resource`   | MCP    | RFC 9728         | The MCP server's resource metadata, on its own host.                               |
| `GET /oauth/authorize`                        | `app.` | OAuth 2.1 §4.1.1 | Validates the request through the API, signs the person in, and asks consent.      |
| `POST /oauth/token`                           | API    | OAuth 2.1 §3.2   | Exchanges a code or refresh token. Later: client credentials for installable apps. |
| `POST /oauth/revoke`                          | API    | RFC 7009         | Revokes an access or refresh token.                                                |

These endpoints speak OAuth's wire format: form-encoded requests, and errors as `{"error": "invalid_grant", ...}`. So
they're plain handlers on the API's router, outside Huma and the house rules (plural paths, the one error shape), the
same as the probes. They're documented here and in their metadata, not in the OpenAPI document. The operations the product
calls to run consent are ordinary Huma operations, under every house rule:

| Operation                                                         | Security             | Does                                                                                               |
| ----------------------------------------------------------------- | -------------------- | -------------------------------------------------------------------------------------------------- |
| `POST /authorization-requests`                                    | `auth.SessionOnly()` | Validates an authorization request and keeps it, and returns what consent shows.                   |
| `POST /authorization-requests/{authorizationRequestId}/decisions` | `auth.SessionOnly()` | Approves (with the workspaces and scopes chosen) or denies, and returns where to send the browser. |

Their shape follows from consent being the product's page, with the API deciding what's granted:

- **Where to go, never a redirect.** Both answer `redirect_to` in their JSON, and the page sends the browser there
  itself: the product's `form-action 'self'` blocks a form's redirect to the client's origin.
- **The page reads the request; the API judges it.** The product refuses only a request it can't read (no
  `client_id` or no `redirect_uri`, a parameter sent twice, one past the operation's `maxLength`, whose limits
  `web/app/lib/authorize.ts` keeps the same), on the page, since there's no client to answer yet. Everything else goes
  to the API as the client sent it.
- **Scopes by name.** The request's answer names each scope asked for, with whether the grant holds it (`granted`).
  The page describes each from the catalog (`GET /scopes`), with its level, so one catalog describes a scope on every
  screen that shows one.
- **What to show is the page's; what's granted is the API's.** The answer carries what decides the screen: `granted`
  on each scope, the client's `verified` and `source`, and the grant's workspaces. The product picks the step (a new
  grant, asking for more, or continuing) and skips the screen for a verified, registered client whose grant covers
  the request (`web/app/lib/consent.ts`). A skipped screen still posts a decision, which the API checks and records
  as it does any other: the page can leave out a screen, never a rule.

Metadata (`/.well-known/oauth-authorization-server`), in phase 1:

```json
{
  "issuer": "https://api.useharbinger.com",
  "authorization_endpoint": "https://app.useharbinger.com/oauth/authorize",
  "token_endpoint": "https://api.useharbinger.com/oauth/token",
  "revocation_endpoint": "https://api.useharbinger.com/oauth/revoke",
  "response_types_supported": ["code"],
  "grant_types_supported": ["authorization_code", "refresh_token", "client_credentials"],
  "code_challenge_methods_supported": ["S256"],
  "token_endpoint_auth_methods_supported": ["none", "client_secret_basic"],
  "revocation_endpoint_auth_methods_supported": ["none", "client_secret_basic"],
  "scopes_supported": ["user:read", "user:write", "workspaces:read", "workspaces:write"],
  "client_id_metadata_document_supported": true,
  "authorization_response_iss_parameter_supported": true,
  "service_documentation": "https://docs.useharbinger.com/api"
}
```

There's no `registration_endpoint`: see [client registration](#client-registration). A registered app's client is
confidential, and proves itself at the token and revocation endpoints with one of its `hbk_` secrets by HTTP Basic
(`client_secret_basic`, RFC 6749 §2.3.1); a secret in the form's body is refused. Phase 2 adds `private_key_jwt` to the
auth methods. The `client_credentials` grant mints [installation tokens](#installable-apps).

### Client registration

The MCP authorization spec (2026-07-28) defines three ways for a client to get a client ID. Our choices:

| Mechanism                              | The spec says                                                     | We                                                                                                 |
| -------------------------------------- | ----------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Client ID Metadata Documents           | Authorization servers and clients **SHOULD** support it           | Support it, from phase 1.                                                                          |
| Pre-registration                       | Clients **SHOULD** support static client credentials              | Our own clients, and every [registered app](#registered-apps)'s.                                   |
| Dynamic Client Registration (RFC 7591) | **MAY**; deprecated as of 2026-07-28, kept at least twelve months | Don't build it, until a client we need lacks the others ([decided](#decided-and-when-to-revisit)). |

With a **Client ID Metadata Document**, the `client_id` is an `https` URL with a path, and the document at it
describes the client. On an authorization request with such a `client_id`, the API:

1. fetches the document, unless a cached copy is still fresh, through the guarded fetcher ([SSRF](#threat-model));
2. checks it's JSON, at most 5 KB, with `client_id` exactly the URL, a `client_name` and `redirect_uris`;
3. takes its auth method as `none`, and refuses any other: a shared secret, which the draft forbids, and, until
   phase 2 supports it, `private_key_jwt`;
4. matches the request's `redirect_uri` against the document's;
5. records or updates the app and its client. The app's slug is the URL's host and a hash of the whole URL, so two
   clients on one host never share an app. A changed document is a new app version, named by the document's hash,
   and becomes the app's current version (`apps.current_version_id`), so consent shows what changed; a document that
   changes back is the version it was.

A client that publishes no document, such as an agent on a person's computer, uses the pre-registered public client
`harbinger-local`: its redirect URIs are `http://127.0.0.1/callback`, `http://localhost/callback` and
`http://[::1]/callback`, any port. Anything on the device can claim it, so it's unverified, consent shows the loopback
warning, and nothing is skipped for it.

#### Fetching a document

It caches documents per their `Cache-Control` `max-age`, for at least 5 minutes and at most 24 hours (`no-store`,
`no-cache` or none at all keep it 5 minutes). It never caches an error or an invalid document, and fetches a URL at
most once a minute whatever the headers say. A metadata-document client has no logo in phase 1: we don't fetch
`logo_uri`, and consent shows the client's initials and its hostname.

A failed fetch says one of two things, and the API tells them apart:

- **The client can't be fetched now.** Its host refused us or didn't answer: a `401`, `403`, `408`, `429` or `5xx`, a
  timeout, a network error. That's about our request, not the client: a client whose host sits behind bot protection
  that challenges cloud providers' addresses, ours among them, answers `403` to every fetch from our servers while
  answering a person's browser fine. So a refresh that fails this way leaves the last good copy standing in
  (stale-if-error), for up to **7 days** past its fetch (`StaleFor`, beside `MinCache` and `MaxCache` in
  `services/apps/clients.go`), and asks the host again at most once a minute meanwhile
  (`apps.clients.metadata_attempted_at`). A week rides out a weekend's outage, or a rule nobody notices until Monday,
  and still bounds a copy we can't check to seven times the longest we'd cache it. Past it, or on first contact with
  no copy at all, the authorization request is `503`, and consent says the app can't be reached right now, to try
  again. Each such fetch is logged at warn level with the `client_id`, the status (0 for no answer), whether the
  answer carried a bot challenge's header, and whether a copy stood in.
- **The client is unknown.** A `404`, `410` or any other status, an address the guarded fetcher refuses, a body past
  5 KB, or a document that fails a check. That ends the copy kept: it never stands in again, whatever the host says
  next, until a fetch succeeds. The request is `422`, as for a `client_id` that names no one, and the refusal is
  logged at info level.

A copy never stands in for a client whose app isn't active: a suspended app's client is unknown, and never fetched.

#### Importing a document

A client whose host refuses our servers from the very first fetch has no copy to stand in, so nobody can connect it.
For such a client an operator can bring the document in by hand: fetched from their own machine, where the host
doesn't challenge them, and imported with `harbinger import-client-document`. The command:

- takes the `client_id` URL as its one argument and the document's JSON on stdin;
- checks it exactly as a fetched document is checked: a metadata document's URL, at most 5 KB, `client_id` equal to
  the URL, a `client_name` and `redirect_uris`, no shared secret, and every redirect URI the manifest allows;
- refuses a client whose app isn't active;
- records it as the client's document, its app and version as a fetch would, marked imported
  (`apps.clients.metadata_imported`).

An imported copy is never fresh: every authorization request asks the host first, at most once a minute. It stands in
only when that fetch is refused or fails for a reason that says nothing about the client (as above), and then with no
time limit, logged at warn level each time (`an imported metadata document stands in`). A live fetch that succeeds
replaces it and clears the mark; a `404`, `410` or invalid document ends it, as it ends any copy.

The runbook, for a client whose host refuses cloud addresses:

1. On your own machine, fetch the document from the `client_id` URL, and read it: it's what you're vouching for.

   ```sh
   curl -fsS -H 'Accept: application/json' https://client.example/oauth/metadata.json > document.json
   ```

2. Import it on one of the environment's API Machines, the document on stdin:

   ```sh
   fly ssh console --app harbinger-production-api \
     -C "/harbinger import-client-document https://client.example/oauth/metadata.json" < document.json
   ```

   It prints the client's name, or says what's wrong with the document and records nothing.

3. Connect the client. The logs say each time the imported copy stands in. When the client changes its document,
   fetch and import it again: the import replaces the last one, and a changed document is a new version, as a fetched
   one is.

### The flow

1. An MCP client calls `POST https://mcp.useharbinger.com` with no token and gets 401 with `WWW-Authenticate: Bearer
realm="harbinger", resource_metadata="https://mcp.useharbinger.com/.well-known/oauth-protected-resource",
scope="user:read workspaces:read"`.
2. It reads the resource metadata, then the authorization server's.
3. It sends the browser to `https://app.useharbinger.com/oauth/authorize` with `response_type=code`, `client_id`,
   `redirect_uri`, `scope`, `state`, `code_challenge` (S256) and `resource=https://mcp.useharbinger.com`.
4. The product passes the parameters to `POST /authorization-requests`. Until the client and redirect URI check out, it's 422,
   an error shown by the product, and the browser is never sent to an unverified `redirect_uri`. After that, errors go back to
   the client by redirect, with `state` and `iss`: the operation answers 200 with only `redirect_to`. A request that
   checks out is kept, as the person's, for 10 minutes, and the answer is what consent shows.
5. The person signs in if they haven't, and sees consent ([Consent](#consent)).
6. On approval, `POST /authorization-requests/{id}/decisions` records the grant, mints a code and returns the redirect
   URL: `redirect_uri?code=hbc_…&state=…&iss=https://api.useharbinger.com` (RFC 9207). The product sends the browser there
   with a client-side navigation, because CSP's `form-action 'self'` also governs where a form submission may be
   redirected.
7. The client posts `grant_type=authorization_code`, the code, `code_verifier`, `redirect_uri`, `client_id` and the
   same `resource` to `/oauth/token`. It gets `{"access_token": "hba_…", "token_type": "Bearer", "expires_in": 3600,
"refresh_token": "hbr_…", "scope": "…"}`, with `Cache-Control: no-store`.

The rules along the way:

- **PKCE, S256, for every client**, confidential ones too. A request without `code_challenge`, or with `plain`, is
  refused.
- **Redirect URIs match exactly**, as strings. The one exception is OAuth 2.1 §2.3.1's: a loopback URI
  (`http://127.0.0.1`, `http://[::1]`, `http://localhost`) matches whatever its port. No wildcards, no prefix matching.
  Custom schemes are allowed only for registered native apps.
- **A code works once, for 60 seconds**, bound to its client, redirect URI, challenge and resource. A second
  exchange is refused, and revokes the tokens the first one issued (OAuth 2.1 §4.1.3).
- **`state` is the client's**; we return it untouched. `iss` is on every authorization response, errors included.

### Consent

Consent is the product's page, with its frame-ancestors `'none'`, like every other.

- **It names the client honestly.** It shows the app's name, and its hostname beside it: the `client_id`'s, and the
  redirect URI's when that differs (the spec says the redirect URI's hostname **MUST** be shown). Unverified is said
  plainly. A client whose redirect URIs are all loopback gets a warning that any app on the device could be posing as
  it.
- **The person picks workspaces.** Either some of theirs, each ticked, or "all my workspaces, including ones I join
  later". None is preselected. A grant reaches only the workspaces picked, and only while the person is a member.
- **The person reviews scopes.** Each scope shows its description from the catalog. User scopes apply to the person;
  workspace scopes apply in the workspaces picked. Phase 1 grants all requested scopes or none; unticking single
  scopes waits ([decided](#decided-and-when-to-revisit)).
- **Asking for more is consent again.** There's one grant per person and client. A request asking for a scope or
  workspace beyond the grant shows only what's new. Approving adds it to the grant. Tokens already issued keep the
  scopes they were issued with, so asking for more is never silent.
- **Nothing's skipped for a client that isn't trusted.** A request the grant already covers still shows a one-click
  "continue" screen to a metadata-document or unverified client. Only a verified, registered client with a covering
  grant is redirected straight back. The spec says to auto-redirect only to trusted redirect URIs.
- **Step-up for power.** Approving a write scope the grant doesn't hold yet, or "all my workspaces" when the grant
  doesn't reach them yet, asks for a recent sign-in, within 10 minutes, the same as making a personal access token.
  The decisions operation answers 401 with `error="insufficient_user_authentication"`, as `httpapi.RecentSignIn`
  does, and keeps the request; the product signs the person in again, and the decision is retried.
- **Only their workspaces.** Each workspace picked is checked through the tenants client before anything is
  recorded: one the person isn't in is 422, as consent never offers it. The edge still checks the membership on every
  request a token makes, so leaving a workspace ends the grant's reach there. And it ends for good: when someone
  leaves a workspace or is removed, tenants tells apps through its client (`POST /departures`), which takes the
  workspace from every grant of theirs, so joining again revives none. A grant left reaching no workspace has its
  token families revoked. A grant to every workspace keeps reaching whichever they're in, as they chose.
- **The person is told.** A new grant, or a grant that grows, writes to the person's
  [security log](#the-security-log) and to each newly reached workspace's, in the grant's own transaction, and then
  emails the person, through identity's `POST /messages`, so their address never leaves identity. A grant to every
  workspace writes to no workspace's log: it reaches whichever they're in, now or later. A missed email is logged,
  and the decision stands.

### Tokens

| Rule                  | What it means                                                                                                                                                                                    |
| --------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Short access          | `hba_` works for an hour, at most; less if the grant goes first.                                                                                                                                 |
| Rotation              | Every refresh returns a new `hbr_` and retires the one used, for every client, public or confidential (OAuth 2.1 §4.3.1).                                                                        |
| Reuse detection       | A retired refresh token presented again revokes its whole family, every refresh and access token from the same code exchange, and emails the person. Other devices of the same app keep working. |
| Bound to the grant    | A refresh can't add scopes or change the resource. It may narrow them. The effective scopes are always the token's intersected with the grant's current scopes.                                  |
| Idle expiry           | A refresh token unused for 30 days stops working; the grant stays until revoked. A grant unused for a year is revoked, and the person is told.                                                   |
| Revocation (RFC 7009) | `/oauth/revoke` takes an `hba_` or an `hbr_`. Revoking a refresh token revokes its family. An unknown token is still 200. Revoking a grant in Settings revokes every family under it.            |
| No grace window       | Two refreshes racing with the same token count as reuse. Clients serialize refreshes. No grace was [decided](#decided-and-when-to-revisit), with when to revisit it.                             |

A reused refresh token and a revocation are written to the person's security log in the transaction that revokes. The
person is emailed of a reuse, the same way as of a new grant. `/oauth/revoke` answers 200 to a token another
client holds, and leaves it alone: a client revokes only its own. Revoking an access token ends it alone.

### Audience

Every token is bound to **one** resource, named with RFC 8707's `resource` parameter:

| Resource                       | Accepted at                                                                    |
| ------------------------------ | ------------------------------------------------------------------------------ |
| `https://api.useharbinger.com` | The REST API: every route on the API's host.                                   |
| `https://mcp.useharbinger.com` | The MCP endpoint, and the operations its tools dispatch to, but only as tools. |

A request with no `resource` gets the REST API's. More than one, or one we don't serve, is `invalid_target`. The
MCP spec requires clients to send `resource`, and requires the server to accept only tokens issued for it. So an MCP
token can't be used as a general API key, and an API token is refused by the MCP server. A token sent to the wrong resource
is 401, `error="invalid_token"`.

## Scopes and permissions

### One vocabulary

Scopes stay `<resource>:<action>`, and write still doesn't imply read. An installable app's permissions are scopes,
the same strings, not a second vocabulary. A person reads the same names on a token, a consent screen, an install
screen and a log line. Since nothing implies anything, we never have to resolve a hierarchy, which the MCP spec
otherwise requires the server to account for.

`internal/scope` grows in four ways:

| Change                   | What                                                                                                                                                                                                                         | Phase |
| ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- |
| A level on every scope   | `user` (acts on the person: `user:read`) or `workspace` (acts inside a workspace, so it's bounded by the grant's workspaces). `workspaces:read` and `workspaces:write` are user-level: listing and creating your workspaces. | 1     |
| New kinds that hold them | `oauth_access_token` may hold whatever a personal access token may. `installation_token` may hold workspace scopes only, as `workspace_access_token` already does.                                                           | 1, 2  |
| A registry, not a list   | `scope.Register` at startup, from each service's `Register`. An app adds its own scopes, named `<app>.<resource>:<action>` (`crm.deals:read`). The core checks the shape and uniqueness, never the words.                    | 3     |
| Required and listed      | The house rules keep checking that every scope an operation names is registered, and `GET /scopes` keeps serving the catalog, app scopes included.                                                                           | —     |

The same pattern carries everything an app contributes: **scopes, events, MCP tools and extension points are each
a registry the core owns and apps write to.** Every entry is namespaced by its app, and validated by shape at
startup. An entry that collides or names an unknown scope stops the API from starting.

### What a token may do

An OAuth app acts as the person, so it can never do more than the person could:

> **allowed** = the operation's scopes ⊆ (token's scopes ∩ grant's current scopes)
> **and**, in a workspace: the person is a member **and** the grant reaches the workspace
> **and** the operation's own checks of the person's role pass

A session's or personal access token's reach is unchanged: wherever the person is a member. Operations that manage
the account stay `auth.SessionOnly()`, so no app can make a personal access token, change a password or approve
another app, whatever its scopes.

## The edge

The edge ([`internal/server/edge.go`](../../internal/server/edge.go)) keeps its order: who, how much, what, where.
What changes:

| Step       | Change                                                                                                                                                                                                                                                                                                                                                                                                                |
| ---------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Who        | `auth.Credentials` becomes a router in `cmd/harbinger`, by prefix: `hbs_` and `hbp_` to identity, `hbw_` to tenants' client, and `hba_` and `hbi_` to apps' client, which proves it over HTTP and returns the principal, its grant included, so the edge's later checks ask nothing more. Services still never import each other. Any checksummed prefix that proves no one is 401, the way `hbp_` is today.          |
| Principal  | `auth.Principal` gains `App`, `Authorization`, `Resource` and the grant's workspaces, and later `Installation`. Its new `InWorkspace(id)` is true for a session or personal access token, the grant's answer for an OAuth token, and false for a kind it doesn't know, so it fails closed. `PrincipalFrom` takes a principal with no user ([below](#the-principal-with-no-user)), and `UserFrom` keeps requiring one. |
| Resource   | A token's resource must be the route's: the MCP server and tool dispatches take the MCP resource, everything else the API's. A mismatch is 401 `invalid_token`.                                                                                                                                                                                                                                                       |
| What       | `auth.User(scopes...)` declares a third alternative, `{oauth_access_token: scopes}`, so every operation a personal access token can call, an OAuth token can too, with the same scopes. The OpenAPI document gets an `oauth2` security scheme (authorization code flow, the catalog's scopes), so the reference documents it. A 403 for a missing scope keeps its challenge, and adds `resource_metadata`.            |
| Where      | `inWorkspaceAs` asks for the membership, as today, **and** `p.InWorkspace(id)`. Either missing is the same 404. The tenant is still the membership's workspace, set by `tenancy.WithTenant`, and all work still runs in `database.InTenant`. Lists across workspaces (`GET /workspaces`) filter by `InWorkspace`, and the two-workspace test proves it.                                                               |
| Challenges | Every 401 adds `resource_metadata` pointing at its resource's metadata (RFC 9728 §5.1), so an MCP client finds the authorization server, and a REST client can too.                                                                                                                                                                                                                                                   |
| How much   | Unchanged: 5,000 requests an hour per person, whichever their credential, apps and MCP included, so authorizing apps buys no more. A per-app share of that budget waits until it's needed ([decided](#decided-and-when-to-revisit)). Installations get budgets of their own in phase 2.                                                                                                                               |

The router is `credentials` in `cmd/harbinger`. The apps client calls `POST /authenticate`, apps' one internal
endpoint, in process unless `APPS_URL` says where apps runs. It answers the principal, with the scopes the token was
issued that its grant still holds, and the grant's workspaces as they are now, or 401 for a token that's unknown,
expired, or whose family or grant is revoked.

A token's grant is consulted only to **narrow**: it can remove a workspace the person belongs to, never add one they
don't. Tenancy is decided by Postgres-backed membership, every time.

### The principal with no user

Built with workspace access tokens ([workspaces](workspaces.md#access-tokens)), so an installation token is one more
case of it rather than a new path through the edge:

- **The principal.** `auth.Principal` has no `User`, and names its one `Workspace` and the `Role` whose permissions it
  acts with there, at most. `AsWorkspace` is true only for a kind that acts so (today `workspace_access_token`) with
  both set: anything else without a user is no one. `PrincipalFrom` answers it; `UserFrom` answers false, so code
  that needs a person never mistakes it for one.
- **Where.** `InWorkspace` reaches its own workspace alone. The edge asks for no membership, since the credential's
  issuer found the token in its workspace's tenant; it puts the workspace in the context as the tenant, with the
  principal's role, and every other workspace is 404.
- **What.** Only an operation declaring `auth.Workspace(scopes...)` takes it: `auth.User`'s alternatives plus one for
  the kind. Every scope there must be one the kind may hold, and the operation must be under a workspace, or the API
  doesn't start. Anything about a person (`auth.User`) or a session (`auth.SessionOnly`) is 403.
- **How much.** Counted per workspace (`workspace:<id>`), its tokens together. An installation's budget, when it
  comes, is decided then.
- **The record.** The security log has a column for who acted when it was no person
  (`actor_workspace_access_token_id`); `securitylog.Event.By(principal)` fills the person or the token. An
  installation adds its own column beside it.

## The MCP server

**In the same binary, on a host of its own.** The MCP server is a handler on the API, at `https://mcp.useharbinger.com`
(`https://mcp.useharbinger.dev` on staging). It's a modular monolith: the tools are the services' operations, the
edge is already here, and in-process dispatch costs no network hop and no second token. Like any service, it can be
split out later for a concrete reason.

**The host.** `MCP_PUBLIC_URL` is the MCP server's address and its resource identifier, the one source for its
routes, its metadata, its challenges and the tokens issued for it. It's required outside local. A request reaches the
MCP server only when its `Host` is that URL's host (in any case, with or without the default port), so a caller can
match the configured host but never name another. Any other host is the API's, Fly's checks and Flycast included. On
the MCP server's host:

| Route                                       | Serves                                                                                             |
| ------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `POST /`                                    | The MCP endpoint.                                                                                  |
| `GET /`                                     | The landing page, for a person who opens the address in a browser.                                 |
| `GET /.well-known/oauth-protected-resource` | The resource metadata (RFC 9728): the resource, the API as its authorization server, its scopes.   |
| Anything else                               | 404, the API's probes included, so the REST API can't be reached through it. Coming soon, all 404. |

The REST API's host has no MCP routes, so the MCP server has one address. Locally, `MCP_PUBLIC_URL` defaults to the
API's origin with the endpoint at `/mcp` (`http://localhost:8080/mcp`), so no name has to resolve: there, its routes
join the API's, at `/mcp` and `/.well-known/oauth-protected-resource/mcp`. On the API's host it must have a path.

**The landing page** is the API's own: one embedded template (`internal/mcp/landing.gohtml`), with no framework. It
says what the server is, gives the address to copy, the two steps to connect a client, and the tools, rendered as the
API starts from the same list `tools/list` serves, so it can't drift. Its one inline style and one script are allowed
by their SHA-256 under a Content-Security-Policy that otherwise allows nothing, and its one animation stops under
`prefers-reduced-motion`.

**Streamable HTTP, stateless.** The current revision, 2026-07-28, has no protocol-level sessions and no GET stream:
each JSON-RPC request is one POST carrying its version, identity and capabilities in its `_meta`, and there's no
handshake. That suits our Machines exactly: any of them answers any request, with nothing sticky. Clients on
2025-11-25 are served statelessly too: that revision lets a server answer `initialize` without assigning
`MCP-Session-Id`, and answer GET with 405. The handler is ours, a small JSON-RPC one in `internal/mcp`, with no
library: the surface is a handful of methods. Every answer is JSON, never an SSE stream, until a tool needs to stream.

| Concern        | Behavior                                                                                                                                                                                                                                                                                                                                                                                                                                                                  |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Methods        | POST is the endpoint. GET is the landing page (below), except one asking only for `text/event-stream`, which is 405, as 2025-11-25 expects of a server without a stream. Anything else is 405. An `Mcp-Session-Id` is ignored, never minted. `Last-Event-ID` is ignored. A body is one JSON-RPC message, at most 1 MiB: a batch isn't one. A notification is 202, with no body.                                                                                           |
| Versions       | `2026-07-28` and `2025-11-25`, from `MCP-Protocol-Version`. Another is 400 with `UnsupportedProtocolVersion` (-32022), its `data` listing ours. A request without the header is 400 `HeaderMismatch`, except 2025-11-25's `initialize`, which comes before any header. 2026-07-28's `initialize` is an unknown method.                                                                                                                                                    |
| Headers        | `MCP-Protocol-Version` must match the body's `_meta` version, `Mcp-Method` its method and, on `tools/call`, `Mcp-Name` its tool's name (decoded first, when it's `=?base64?…?=`), or it's 400 with `HeaderMismatch` (-32020). 2025-11-25 has no `Mcp-Method` or `Mcp-Name`, so they're checked there only when sent. A 2026-07-28 request without `_meta`'s version and client capabilities is 400, -32602.                                                               |
| Methods served | `server/discover` (our versions, capabilities and identity), `ping`, `tools/list` and `tools/call`; 2025-11-25's `initialize`. Another is 404 with -32601, as the spec says. Every 2026-07-28 result has `resultType` and our `serverInfo` in `_meta`.                                                                                                                                                                                                                    |
| Origin         | A request carrying an `Origin` not on our list is 403, which the spec requires against DNS rebinding. The list starts empty, since our clients are servers and native apps.                                                                                                                                                                                                                                                                                               |
| Auth           | Only an `hba_` whose resource is the MCP server. No token is 401 with `WWW-Authenticate: Bearer realm="harbinger", resource_metadata="<MCP_PUBLIC_URL>/.well-known/oauth-protected-resource", scope="user:read workspaces:read"`: the scopes basic use needs. Any other token, sessions' and personal access tokens' included, is the same 401 with `error="invalid_token"`. Personal access tokens aren't accepted in phase 1 ([decided](#decided-and-when-to-revisit)). |
| Refusals       | A refusal at the HTTP level (401, 403, 429, 503) has a JSON-RPC error as its body, its code the status: an application-defined code, outside the ranges JSON-RPC and MCP reserve.                                                                                                                                                                                                                                                                                         |
| How much       | Each MCP request counts once against the person's rate limit, the same as an API request, whatever it asks: a tool call included.                                                                                                                                                                                                                                                                                                                                         |
| Capabilities   | Tools first. Resources, prompts and `subscriptions/listen` come when something needs them.                                                                                                                                                                                                                                                                                                                                                                                |
| No passthrough | The client's token goes nowhere. A tool runs in-process as the principal the edge proved. A tool an app adds is called with a credential Harbinger signs ([tools apps add](#tools-apps-add)), never with the person's token, and the app calls back with its own installation token.                                                                                                                                                                                      |

### Tools are the operations

The documented Huma operations are the contract, so tools are generated from them, not written beside them:

- **Opt-in, and always decided.** An operation becomes a tool when it says so (`Extensions: httpapi.Tool()`, which
  the OpenAPI document shows as `x-mcp-tool`). Only an operation an OAuth access token may call (`auth.User`): never
  an `auth.SessionOnly()` one, one asking for a recent sign-in, or a hidden one. The API refuses to start if one opts
  in. Every operation an OAuth access token may call says one way or the other: a tool, or `httpapi.NotTool(why)`,
  and `cmd/harbinger`'s `TestEveryOperationDecidesTool` fails on one that says neither, so a new operation can't skip
  the decision. What's not a tool: a person's own account settings, changed in Settings; what changes who or what may
  reach a workspace (invitations, roles, tokens, single sign-on, installing apps, webhooks' addresses), or moves
  everything it holds (exports, imports), which a person decides in the product; changing an app, which reaches every
  workspace with it installed; and changes feeds, which keep an offline copy in step.
- **Derived, not duplicated.**

  | Tool field     | Comes from                                                                                                                                                                                                                                        |
  | -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
  | Name           | The operation's ID (`list-workspaces`).                                                                                                                                                                                                           |
  | Title          | Its summary.                                                                                                                                                                                                                                      |
  | Description    | Its description.                                                                                                                                                                                                                                  |
  | `inputSchema`  | An object of its path parameters, in snake case (`workspace_id`), its query parameters, and its body as `body`; nothing else (`additionalProperties: false`).                                                                                     |
  | `outputSchema` | Its 200 or 201 response's schema. On 2025-11-25, which allows only an object's, a list's is left out.                                                                                                                                             |
  | Annotations    | Its method: GET is `readOnlyHint`; GET, PUT and DELETE are `idempotentHint`; DELETE is `destructiveHint`. Each is said, true or false, since a missing `destructiveHint` means true; and `openWorldHint` is false: a tool reaches only Harbinger. |

  Every `$ref` is inlined, so a tool's schemas stand alone. Since every operation must have examples, so does every
  tool. Tools are listed by name, the same order every time.

- **Listed by reach.** `tools/list` shows only the tools the token's scopes allow, so a client never offers what it
  can't do. Any tool can still be called, and one beyond the token's scopes is refused for them (below), never
  hidden as unknown. A name that's no tool is -32602.
- **Each tool knows its app.** An operation of one of Harbinger's own apps carries its app's slug
  (`httpapi.App(slug, httpapi.Tool())`, `x-harbinger-app`); the core's and the foundation apps' carry none. An
  optional app's tools are listed only when a workspace the token's grant reaches has the app on: `cmd/harbinger`
  asks tenants for the person's workspaces, keeps those the grant reaches, and asks apps what's on across them
  (`POST /tool-reach`, internal). Called in a workspace without the app, a tool is the tool error the edge's 404
  makes, as if the operation weren't there.
- **The tools** are the person and their workspaces: `get-current-user` (`user:read`), `list-workspaces`,
  `get-workspace` and `get-workspace-entitlements` (`workspaces:read`), the scopes a 401 asks for; the workspace's
  members, teams, invitations, legal holds and security log; its webhooks and their deliveries; the apps it has, may
  install and has asked for; the plans; contacts (`contacts:read`, `contacts:write`), customers (`customers:read`,
  `customers:write`) and, where the pipeline app is installed, pipelines and deals (`deals:read`, `deals:write`). How
  a person connects a client is the docs site's [Connect an MCP client](../../web/docs/content/docs/api/mcp.mdx).
- **Installed apps add their own**, called on the app's servers: [tools apps add](#tools-apps-add).

### Each tool call is an API request

A `tools/call` is dispatched **in-process through the API's own router, edge included**. The MCP handler builds the
operation's request (method, path, query, body) and serves it through the same handler as the network does. It hands
the edge the principal it has already proved, through an unexported context key that only `internal/server`'s
dispatcher sets. No header can carry it, so nothing from outside can forge it. From there, it's an ordinary request:

- **the rate limit** counts it once, as the MCP request that carried it, and not again as it's dispatched;
- **`permit`** checks its scopes. A missing scope makes the MCP request itself HTTP 403, with the edge's
  `error="insufficient_scope"` challenge, the scopes it needs, and `resource_metadata` added, which the spec's step-up
  flow reads; its body is a JSON-RPC error, code 403, with the edge's message;
- **`inWorkspaceAs`** requires the membership and the grant. Another workspace is the tool error "There's no such
  workspace.", the same as a 404;
- **the access log** writes its route template, status and duration, plus the tool's name, under the outer request's
  `Request-Id`;
- **the operation** runs in `database.InTenant`, as always.

The edge takes a dispatched principal only for an operation that's a tool: anything else is 404.

The result is the operation's body as `structuredContent`, with its JSON as text content; on 2025-11-25, a list is
text alone, since `structuredContent` must be an object there. When the response's `Link` names a next page, a
second text says to call again with its `cursor`. A 4xx is a tool result with `isError: true` and our one error shape
as its text, and so is an argument the tool doesn't take. A 5xx says only that something went wrong.

### Tools apps add

An app's manifest lists the tools it adds (`tools`: a name, a description, the `https` URL Harbinger calls, an input
schema of type object, and the scopes a token needs, each one of the installation's). The developer surface takes
them as `tools` on `POST /workspaces/{workspaceId}/apps` and `PATCH /apps/{appId}`, at most 50, each URL on a public
host, and they're published with the version like everything else in it.

- **Granted on install.** Installing a version accepts its tools whole, as it accepts its scopes. A newer version
  whose tools are new or changed (a description, address, input or scopes: anything an agent or the app's servers
  would see differently) asks the workspace first, as an upgrade asking for more scopes does: an `upgrade` request
  naming them (`added_tools`), which the install screen and Installed apps show, marked. Until an owner or admin
  accepts, the installation keeps the tools it accepted. Harbinger's own apps add no manifest tools: their operations
  are their tools, and they're always current.
- **Listed where installed.** `tools/list` shows an installed app's tool as `<app slug>.<tool name>` when a workspace
  the token's grant reaches has the app installed and on, as the version accepted there has it, and the token holds
  `app-tools:write` and the tool's scopes. Its input is the app's schema with `workspace_id` added and required: the
  workspace to call it in. An app's schema may not take `workspace_id` itself (registering refuses it). Its
  annotations say it reaches beyond Harbinger (`openWorldHint`) and may change things.
- **Called through the API.** The MCP server dispatches a call to
  `POST /workspaces/{workspaceId}/tool-calls` (`tool`, `arguments`), the same way as any tool, so the edge's checks
  apply: the grant, the membership, the rate limit, `app-tools:write`. The operation finds the installation in the
  workspace, in its tenant: a tool no installation there adds, or a suspended one's, is 404. A token without the
  tool's scopes, or a tool scope the installation no longer holds, is 403 naming them.
- **The call.** Harbinger POSTs `{tool, arguments, workspace_id, installation_id, user_id}` (TypeIDs) to the tool's
  URL through the guarded fetcher: `https` on port 443 to a public address alone, no redirects, 10 seconds from
  resolving the host to the last byte, and an answer of at most 256 KB. Its `Authorization: Bearer` is a JWT
  Harbinger signs (EdDSA) for that call: `iss` the API's URL, `aud` the tool's URL, `sub` the installation, with the
  workspace, the app, the person, the tool and the body's SHA-256 (`body_sha256`), lasting a minute, with a `jti`.
  The app checks it against `/.well-known/jwks.json`, public on the API. Its keys are derived from the platform's
  encryption keys (`internal/signing`, by HKDF), so they rotate with them: the current key signs, and every key that
  still opens secrets is published. The person's token never leaves Harbinger.
- **The answer.** A 2xx's JSON is the tool's result, as `structuredContent` and text. A 4xx with our error shape's
  `message` is that message, clipped to 1,000 characters, as a tool error; any other 4xx, a 5xx, an answer that isn't
  JSON, one too large or too slow, or an address the fetcher refuses, says which, as a tool error. The operation
  answers 200 whatever the app did (`is_error`, `result`, `message`), so a client sees the app's failure as the
  tool's, never as Harbinger's.
- **Logged.** Every call is written to the workspace's security log (`installation.tool_called`), by the person and
  the app holding the token, naming the installation, the app and its version, with the tool in its details, before
  it's sent: a call that can't be logged isn't made.

## Installable apps

Phase 2. An installable app is registered by its team, with a manifest that has an `installation` section. How a
public one is listed, found and installed from a listing, and how Harbinger's own apps are installable apps too, is
[the marketplace](marketplace.md).

- **Installing** (built). An owner or admin of a workspace installs it at `/apps/<slug>/install`, after a screen
  listing its scopes, each with its reason, and its events. `POST /workspaces/{workspaceId}/installations` names the
  version that screen showed, so an app that has published another since is 409 and shown again. The installation
  records the version accepted and what it asked. A workspace installs an app once (409 after), and only a public app
  or its own (404 otherwise). Members see the workspace's installed apps at `/<slug>/settings/installed-apps`, and may ask
  for one (`POST /workspaces/{workspaceId}/installation-requests`), which an owner or admin approves, installing it, or
  declines. Owners and admins suspend, resume and uninstall. Installations and requests are tenant-owned, under
  row-level security. The install screen names the workspace that owns the app (`workspace_name`, which apps asks
  tenants for, `POST /workspace-names`). A token holding `installations:read` or `installations:write` does what the
  person's session would, as their role allows.
- **Requirements** (built). An app registered by its team may require Harbinger's own apps (`requires` on
  `POST /workspaces/{workspaceId}/apps` and `PATCH /apps/{appId}`, with an `installation` section). Installing it
  installs those the workspace lacks, each its own installation, and removing one an installed app requires is 409;
  [Harbinger's own apps](marketplace.md#built-so-far) install the same way. Installing and asking take `via`
  (`marketplace` from the Marketplace, `link` by default), which the installation keeps.
- **Owners and admins hear of it** (built). An install, a member's request (once, however often they ask), and a new
  version asking for more each email the workspace's owners and admins, whom tenants' roster names (`POST /rosters`'
  `manager_ids`), through identity, once the change commits: security mail, which always goes. So no admin, nor
  anyone in an owner's or admin's account, lets an app in unnoticed.
- **Its own identity.** The app proves itself with a JWT signed by one of its private keys: RFC 7523's assertion, at
  most 10 minutes, `iss` its client ID, `aud` the token endpoint, a `jti` used once. We hold only the public keys,
  several at once for rotation. With it, the app lists its installations (`GET /installations`) and mints installation
  tokens.
- **Installation tokens** (built). The app mints one at the token endpoint by the client credentials grant (RFC 6749
  §4.4): `grant_type=client_credentials` and `installation_id`, authenticated as its confidential client with a client
  secret by HTTP Basic, until its signed key (`private_key_jwt`) lands. It gets an `hbi_` for an hour, with no refresh
  token: it mints another. It may ask for fewer scopes than the installation's (`scope`). Another app's installation,
  or one that isn't on, is `invalid_grant`, the same answer for both. Apps prove it through the token's row, then the
  installation's, read in that workspace's tenant; a suspended or uninstalled installation's tokens stop at once, and
  its scopes are what it was minted with that the installation still holds. The path's workspace must be the
  installation's; anything else is 404. Its principal has no user, like a workspace access token's
  ([the principal with no user](#the-principal-with-no-user)): `auth.Workspace` has an `{installation_token: scopes}`
  alternative, and operations that make sense only for a person, which declare `auth.User`, don't take it. What it may
  do is its scopes' permissions and its app's own ([tokens, apps and agents](permissions.md#tokens-apps-and-agents)).
- **User-to-server.** The app's OAuth client runs the same authorization code flow. The `hba_` it gets carries the
  installation, and the edge allows an operation only within **the person's grant ∩ the installation's scopes**, in
  workspaces where **the person is a member ∩ the app is installed**.
- **Upgrades ask** (built). A third-party version that asks for more becomes an `installation_request` of kind
  `upgrade` in each installation's workspace. The installation keeps its old version and scopes until an owner or
  admin accepts. A version that asks for no more applies at once, and so does every version of Harbinger's own apps,
  whatever more it asks for, with what it requires installed with it: `harbinger migrate` moves every installation of
  one to its current version. Each upgrade is in the workspace's security log with both versions and the scopes and
  events it added. Publishing reaches every workspace's installation by acting as the
  app (`app.app_id`), which their policies let see only that app's rows; each write still happens in its own tenant.
- **Events and webhooks.** Each event type is registered, like a scope, by the core or an app
  (`<app>.<resource>.<action>`), with its payload's schema and **the scope a subscriber needs**. An installation
  receives only the manifest's events whose scope it holds. A change records its event in its own transaction
  ([events](events.md#recording-one)), and the webhooks service, following it, delivers at least once, in no promised order, retrying with backoff, to the app's
  `webhook_url`, through the guarded fetcher. Deliveries are signed in the playbook's Standard Webhooks format:
  `webhook-id`, `webhook-timestamp` and `webhook-signature: v1,<base64 HMAC-SHA256 of id.timestamp.body>`, with a
  `whsec_` secret per endpoint, and two signatures while a secret rotates. An app's endpoint, like a workspace's, is a
  connection, so it can be tested: a ping answered with its status, time and an excerpt of the reply, its deliveries
  as its activity ([every connection can be tested](architecture.md#every-connection-can-be-tested)). Connectors,
  installable apps themselves, ship the same.

## Hosted UI extensions

Phase 3. An app puts its own UI inside the product at **extension points**: a page in a workspace's sidebar, a panel
on a record, a tab in settings, an action button. Its UI runs in a frame on a domain that isn't ours, and asks the
product for data through a bridge, so it never holds a token.

**Extension points are a registry the core owns.** The core registers its own points (`workspace.sidebar.page`,
`workspace.settings.tab`), and an app registers points for its records (`crm.deal.panel`, `crm.deal.action`). Each
point declares its kind (page, panel, tab or action), the context the host passes (the workspace's ID, a record's ID)
as a schema, and the sizes it allows. A manifest's extension names a point, a URL or a bundle, and its scopes.

**How one runs:**

- **On the user-content domain family**, with an origin of its own per app: `<app>.ext.harbingerusercontent.com`
  (`.dev` on staging), beside `avatars.` and `files.`
  ([Files on their own domain](go-live.md#files-on-their-own-domain)). No cookie of ours reaches it, and its script
  never runs on our origin. `ext.harbingerusercontent.com` goes on the Public Suffix List, so one app's subdomain can't
  set cookies on another's.
- **Hosted bundles first.** The app uploads its static assets with the version. We serve them on its origin, with
  `default-src 'none'`, scripts and styles from that origin only, `connect-src` its `connect_origins`,
  `frame-ancestors https://useharbinger.com`, `form-action 'none'` and `base-uri 'none'`. The bundle is immutable per
  version and reviewed with it.
- **An app's own URL later**, through a shim we serve on its origin that frames the app's URL. The product's
  Content-Security-Policy then needs only one reviewed entry, `frame-src https://*.ext.harbingerusercontent.com`, and
  never the origin of an app we haven't reviewed ([the Content-Security-Policy](architecture.md#the-content-security-policy)).
- **Sandboxed.** `sandbox="allow-scripts allow-forms"`. A hosted bundle gets an opaque origin: no cookies, no storage,
  nothing to share with another extension. It gets no `allow-top-navigation`, no `allow-modals` and no
  `allow-popups`. Navigating or opening a link is a bridge request, which the host shows with an interstitial.
- **The bridge.** A small SDK on top of `postMessage`. At load, the host hands the frame a `MessageChannel` port with
  a nonce, and from then on only that port is listened to. The host also checks every message came from that frame's
  `contentWindow`, since an opaque origin's messages say `"null"`. The extension asks for its context, or for an
  operation by ID with its parameters. The host checks the operation is a tool, its scopes are among both the
  extension's and the installation's, and the request's workspace is the frame's. Then the product's server calls the API
  with a short-lived user-to-server token for this person and installation, which it holds and never sends to the
  frame. Messages are data validated against a schema, never HTML the host renders.
- **Framed by the host.** The host draws the chrome around every frame: the app's name and "by <owner>", so nobody
  mistakes it for Harbinger. The product never asks for a password inside a frame, and says so.

## Settings and admin surfaces

| Surface                                                          | Who               | Shows                                                                                                                                                     | Does                                                                                                       | Phase |
| ---------------------------------------------------------------- | ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- | ----- |
| Settings › Applications                                          | The person        | Each authorized app: name, hostname, verified, the workspaces it reaches, its scopes, when granted, when last used. Sorted by granted, last used or name. | Revoke one, or all; remove a workspace or a scope (narrowing applies to live tokens at once).              | 1     |
| A workspace's Apps (`/<slug>/settings/installations`)            | Owners and admins | The apps members have granted this workspace, by app: which members, scopes, last used, whether through MCP. Never another workspace's grants.            | Remove this workspace from a member's grant. Later: a policy that only admin-approved apps may be granted. | 1     |
| A workspace's Agents and MCP (`/<slug>/settings/agents`)         | Its members       | The MCP server's address and how to connect a client; for owners and admins, the grants reaching the workspace that signed in to the MCP server, by app.  | Owners and admins: remove this workspace from a member's grant, as on Apps.                                | 1     |
| A workspace's Installed apps (`/<slug>/settings/installed-apps`) | Its members       | Installations: app, version, scopes, who installed it, pending requests.                                                                                  | Owners and admins: install, accept an upgrade, suspend, uninstall. Members: ask for an app.                | 2     |
| Developer settings › Apps (`/<slug>/settings/apps`)              | Owners and admins | The workspace's apps, versions, client, redirect URIs, client secrets; later keys and webhook deliveries.                                                 | Register, publish a version, make and revoke secrets; later add keys, redeliver a webhook.                 | 2     |

Settings › Applications is in the Integrations group of a person's settings: what's connected to their account. A
workspace's Authorized apps, Installed apps and Agents and MCP are in its settings' Third-party access group; on
Authorized apps and Agents and MCP, members who aren't owners or admins are told who to ask, and where their own apps are. Agents and MCP is the
MCP clients alone: every member sees where to connect one, since any of them may. A workspace's own registered apps are its settings'
Developer settings, as a person's tokens are theirs.

Their operations: `GET /authorized-apps`, `GET`, `PATCH` and `DELETE /authorized-apps/{authorizedAppId}`;
`GET /workspaces/{workspaceId}/authorized-apps` and `DELETE /workspaces/{workspaceId}/authorized-apps/{authorizedAppId}`
(owner or admin, else 403; another workspace is 404). Each of a workspace's entries says which servers the grant's
tokens were issued for (`resources`: `api`, `mcp`, from `apps.token_families`), and `?resource=mcp` lists only those
that signed in to the MCP server: the workspace's agents. Every one is `auth.SessionOnly()`: deciding which apps reach an
account or a workspace is a person's, never an app's. An authorized app's ID is its grant's. Then
`/workspaces/{workspaceId}/installations` and `/workspaces/{workspaceId}/installation-requests`;
[registered apps](#registered-apps)' operations; later `/apps/{appId}/keys`.

What each does:

- **Narrowing never widens.** `PATCH` takes the scopes and workspaces the grant keeps, some of those it holds; one it
  doesn't is 422, as is keeping none (revoke instead). The grant's tokens are narrowed in the same transaction, the
  refresh tokens too, so growing the grant again later never widens a token issued before. Narrowing an `all` grant
  to some workspaces makes it `selected`: it no longer reaches those the person joins later.
- **Revoking ends every token family** under the grant at once, and is idempotent, as revoking a personal access
  token is.
- **A workspace removing itself** from a `selected` grant takes its row; from an `all` grant, it makes the grant
  `selected` over the other workspaces the person is in now (`POST /user-workspaces`, through tenants' client), so
  the workspace's choice never spreads to the rest of theirs, and their future workspaces wait for them to grant
  again. A grant left reaching nothing has its token families revoked, as a departure's does. The member is emailed.
- **A departure** (`POST /departures`, from tenants, as a person leaves a workspace or is removed from it) takes the
  workspace from every grant of theirs that reached it, and once that commits emails them once per grant changed,
  naming the workspace as tenants' roster does, and saying whether they left or were removed.
- **A workspace sees every scope** a member's grant holds, the user-level ones too: what the app can do as them is
  what decides whether it belongs there. Last used is the grant's, in any workspace: a token isn't tied to one.
- **Last used** is written as the edge proves a token, at most once a minute.

## The security log

A platform package, `internal/securitylog`, with its own schema, the way the rate limiter has: what it records comes
from every service and belongs to none. It has two tables. `user_events` is a person's, read and written under
`database.AsUser`. `workspace_events` is a workspace's, tenant-owned, read and written in its tenant. Each row holds
who acted (the person, the app, or a workspace access token, with no person; the installation arrives with phase 2),
the action, the subjects' IDs, its details (what else says what changed, by name: an installation's upgrade holds
`previous_version`, `version`, `added_scopes` and `added_events`), the request's `Request-Id`, and the client network's
hash. Never an address, a token or personal data. Both are append-only: their
policies let a row be read and added, never changed, and removed only past 90 days, by
[retention](compliance.md#retention-and-legal-hold) while no legal hold keeps it.

| Action                                                                                                                                                 | Written when                                                                                                      | Log                               | Email                                                                    |
| ------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------- | --------------------------------- | ------------------------------------------------------------------------ |
| `oauth.authorization.created`                                                                                                                          | A person grants an app.                                                                                           | The person's; each workspace's    | The person                                                               |
| `oauth.authorization.expanded`                                                                                                                         | A grant gains scopes or workspaces.                                                                               | The person's; new workspaces'     | The person                                                               |
| `oauth.authorization.narrowed`                                                                                                                         | The person removes a scope or workspace.                                                                          | The person's; removed workspaces' | —                                                                        |
| `oauth.authorization.revoked`                                                                                                                          | The person revokes it, or it expires unused.                                                                      | The person's; each workspace's    | When it expires                                                          |
| `oauth.authorization.workspace_removed`                                                                                                                | An admin removes their workspace from a member's grant, or the person leaves the workspace or is removed from it. | The workspace's; the person's     | The person                                                               |
| `oauth.refresh_token.reused`                                                                                                                           | A retired refresh token comes back, and its family is revoked.                                                    | The person's                      | The person                                                               |
| `oauth.token.revoked`                                                                                                                                  | A client revokes a token (RFC 7009).                                                                              | The person's                      | —                                                                        |
| `app.registered`, `app.version.published`, `app.deleted`, `app.key.added`, `app.key.revoked`, `app.client_secret.created`, `app.client_secret.revoked` | Developer surface (phase 2; keys later).                                                                          | The owning workspace's            | Owners and admins, for a new client secret (keys too, when they come)    |
| `installation.created`, `.requested`, `.request_declined`, `.upgrade_requested`, `.upgraded`, `.suspended`, `.resumed`, `.removed`                     | Installed apps (phase 2).                                                                                         | The workspace's                   | Owners and admins, for `.created`, `.requested` and `.upgrade_requested` |
| `installation.tool_called`                                                                                                                             | A token calls a tool an installed app adds ([tools apps add](#tools-apps-add)).                                   | The workspace's                   | —                                                                        |

Tokens minted and calls to Harbinger's own tools aren't logged here: they're routine, counted in "last used", and in
the access log. A call to a tool an installed app adds is, since it sends the workspace's data to the app's servers.

Each log is read by those it belongs to, newest first, a page at a time by cursor, narrowed by an action or the start
of one at a dot (`workspace.member`) and by a time range (`since`, `until`):

| Operation                                       | Security               | Who                    | MCP tool |
| ----------------------------------------------- | ---------------------- | ---------------------- | -------- |
| `GET /users/me/security-events`                 | session only           | The person, their own  | No       |
| `GET /workspaces/{workspaceId}/security-events` | `security-events:read` | The workspace's owners | Yes      |

Each entry says who acted (a person's ID, an app's, both or neither: neither is the installation itself, its operator
or the payment provider's word), the action, what it was done to by type and ID, the request's ID and when. Who acted,
and a member it was done to, are named through identity's client (`securitylog.People`), never by reading identity's
tables. The network's hash is never shown. A person's log takes a session alone, as their sessions and tokens do: no
token reads what happened to the account it acts for. A workspace's takes a token holding `security-events:read`, so
an owner's own token, or an app they granted, can export it elsewhere.

In the app, a person's is Settings › Security log (`/settings/security-log`) and a workspace's is its settings'
Archive › Security log (`/<slug>/settings/security-log`, [the app's surface](workspaces.md#the-apps-surface)). Both have the same filter, a row an event (who acted, the action,
a sentence saying what it means, and how long ago, the exact moment on hover) and an export of what's filtered, as JSON
or CSV, the newest 10,000. The sentences are one map, `web/app/lib/security-log.ts`, whose test fails when
`internal/securitylog` defines an action it has no sentence for.

## Threat model

| Threat                                     | Mitigation                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |
| ------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Consent phishing                           | Consent names the client's and the redirect URI's hostnames, says when it's unverified, warns on loopback-only redirects, and shows no logo we haven't vetted. Nothing is preselected. Powerful grants ask for a recent sign-in. Every grant emails the person. A workspace can later require admin approval.                                                                                                                                                                                                                                         |
| Redirect URI manipulation                  | Exact string match against the registered or document's URIs; only loopback's port varies. No wildcards, no fragments, `https` except loopback.                                                                                                                                                                                                                                                                                                                                                                                                       |
| Open redirects                             | Until the client and redirect URI are verified, errors are shown on www and the browser goes nowhere. The authorization endpoint redirects nowhere else, and the way back to consent after signing in takes only a path on www.                                                                                                                                                                                                                                                                                                                       |
| Code interception and injection            | PKCE S256 for every client; a code lasts 60 seconds, works once, and is bound to client, redirect URI, challenge and resource. A replay revokes what the first exchange issued. `iss` on every response stops mix-up (RFC 9207).                                                                                                                                                                                                                                                                                                                      |
| Refresh-token theft                        | Rotation on every use. Reuse revokes the family and emails the person. 30-day idle expiry. Hashed at rest; the prefix lets scanners find leaks.                                                                                                                                                                                                                                                                                                                                                                                                       |
| Access-token theft                         | An hour at most. Hashed at rest, never logged. Revocation is immediate. Bound to one resource.                                                                                                                                                                                                                                                                                                                                                                                                                                                        |
| Confused deputy and token passthrough      | Tokens are audience-bound and checked at the edge. The MCP server never forwards a client's token. Tool calls run in-process as the proved principal, and app tools get a request Harbinger signs. There's no proxying to third-party authorization servers, so the spec's per-client consent for proxies doesn't arise.                                                                                                                                                                                                                              |
| Cross-tenant access                        | The tenant is only ever the membership's workspace, narrowed by the grant (or the installation's row), resolved at the edge, and enforced by row-level security in `database.InTenant`. Another workspace is 404. Every test uses two workspaces and an OAuth token granted one of them.                                                                                                                                                                                                                                                              |
| Scope escalation                           | A refresh can't widen. Re-consent shows only what's new. A registered app can't ask beyond its manifest. A third-party version's extra scopes wait for acceptance; Harbinger's own were reviewed in their pull request. Account management is session-only. User-to-server tokens are the intersection.                                                                                                                                                                                                                                               |
| SSRF fetching metadata documents           | One guarded fetcher, used for metadata documents and later webhooks and JWKS: `https` on port 443 only. It resolves the name itself and refuses special-use addresses (RFC 6890), IPv4-mapped IPv6 and Fly's private `fdaa::/16`, then connects to the address it checked. No redirects, 5 KB, 5 seconds, `Accept: application/json`, no cookies. Fetches are cached and rate-limited per host. No `logo_uri` fetched.                                                                                                                                |
| A changed document we can't fetch          | A document's host that refuses us keeps its last good copy standing in, so a redirect URI it has since dropped still works for up to 7 days past that copy's fetch, never longer; a `404`, `410` or invalid document ends the copy at once, and suspending the app ends it outright. Every refusal is logged with its status and whether it was a bot challenge, so a host refusing us for days is seen. A copy an operator imported has no time limit: they vouch for it, any live answer replaces or ends it, and each time it stands in is logged. |
| Webhook forgery and replay                 | HMAC-SHA256 over id, timestamp and body, per endpoint secret, two during rotation. Receivers are told to reject timestamps over 5 minutes off and dedupe by `webhook-id`. Delivery uses the guarded fetcher, so a webhook URL can't reach our network.                                                                                                                                                                                                                                                                                                |
| An app's private key leaks                 | Several keys at a time, so one can be revoked without downtime. JWTs last at most 10 minutes, and each `jti` works once. Installation tokens last an hour.                                                                                                                                                                                                                                                                                                                                                                                            |
| Abuse and floods                           | Per client network and per client ID limits on `/oauth/authorize` and `/oauth/token`, by the generic cell rate algorithm, in Postgres. Per host limits on metadata fetches. The general limit per person covers every credential. Apps can be suspended in the registry, killing their tokens at once.                                                                                                                                                                                                                                                |
| Clickjacking (hosted UI)                   | The product keeps `frame-ancestors 'none'`. Extension frames sit in host chrome, can't navigate the top window, can't open modals or popups, and are confined to their slot.                                                                                                                                                                                                                                                                                                                                                                          |
| Data exfiltration (hosted UI)              | The frame holds no token. The bridge allows only tool operations within the extension's and installation's scopes, in the frame's workspace. A hosted bundle's `connect-src` is its declared origins, shown at install.                                                                                                                                                                                                                                                                                                                               |
| Phishing inside a frame                    | Host chrome names the app and its owner. Frames are on a domain password managers don't fill for us. The product never asks for credentials in a frame. Apps that abuse it are suspended.                                                                                                                                                                                                                                                                                                                                                             |
| Bridge spoofing, cross-extension tampering | A per-frame `MessageChannel` with a nonce, the sender checked as the frame's window, an opaque origin per hosted bundle, an origin per app, and the domain on the Public Suffix List. Messages are schema-validated data, never rendered as HTML.                                                                                                                                                                                                                                                                                                     |

## Seams the first PRs lay

So installable apps and hosted UI extensions arrive as additions:

| Seam                                              | Laid in phase 1                                                                                                                       | What it saves later                                                       |
| ------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------- |
| Every client is an app with versions              | `apps`, `app_versions` and a manifest for every client, metadata-document clients included.                                           | Installable apps are apps with an `installation` section, not new tables. |
| The manifest's schema, versioned                  | `manifest_version` 1 defines `installation`, `tools`, `extensions` and `connect_origins` now, even though phase 1 reads only `oauth`. | No manifest version bump for phases 2 and 3.                              |
| Grants record the version accepted                | `authorizations.app_version_id`.                                                                                                      | Re-consent on upgrade is a diff, the same for installations.              |
| One vocabulary, with levels and kinds             | Scope levels, and `Kinds` per scope, with `oauth_access_token` added.                                                                 | Installation permissions are scopes held by `installation_token`.         |
| Credentials route by prefix                       | The `auth.Credentials` router in `cmd/harbinger`.                                                                                     | `hbi_` is one more route.                                                 |
| The principal says how it reaches workspaces      | `Principal.InWorkspace`, failing closed for unknown kinds; access tokens with a nullable `installation_id`.                           | Installation and user-to-server reach are new cases, not a new check.     |
| A principal with no user                          | Laid by workspace access tokens: `Principal.Workspace` and `Role`, `AsWorkspace`, `auth.Workspace(scopes...)`, the log's token actor. | An installation token is one more kind of it, not a new check.            |
| Tools are operations, dispatched through the edge | `httpapi.Tool()` and the in-process dispatcher.                                                                                       | App tools and the hosted UI bridge reuse the same dispatch and checks.    |
| Registries for app contributions                  | The scope catalog becomes a registry with namespaced names; the guarded fetcher; the security log.                                    | App scopes, events and extension points; webhooks and JWKS fetching.      |

## Delivery plan

Each is one pull request, with its tests against real Postgres, two workspaces wherever there's
a tenant.

**Phase 1: OAuth and MCP**

1. `docs(engineering): design apps, authorization and the mcp server`: this page.
2. `feat(scope)`: scope levels, the `oauth_access_token` kind and prefix (`hba_`, `hbr_`, `hbc_`),
   `Principal.InWorkspace`, the third `auth.User` alternative, the edge's workspace check and resource check. Tests:
   the edge with a fake credential granted one of two workspaces.
3. `feat(apps)`: the service, and the manifest package (`manifest_version` 1's schema, parse and validate), with no
   tables yet. Tests: valid and invalid manifests.
4. `feat(apps)`: `apps`, `app_versions`, `clients`, `redirect_uris`, seeding a first-party client. Tests: migrations,
   uniqueness, immutability of a published version.
5. `feat(apps)`: `authorizations` and `authorization_workspaces`, with row-level security by user and by tenant.
   Tests: two people, two workspaces, each seeing only their side.
6. `feat(apps)`: the guarded fetcher and Client ID Metadata Documents, with their cache. Tests: blocked addresses,
   redirects, size and time limits, cache rules, a changed document as a new version.
7. `feat(apps)`: the metadata endpoints (RFC 8414, RFC 9728), and `resource_metadata` on every 401. Tests: documents
   built from `PUBLIC_URL` and `MCP_PUBLIC_URL`, never `Host`.
8. `feat(securitylog)`: the platform package, its schema and its two tables. Tests: row-level security across two
   workspaces.
9. `feat(apps)`: authorization requests and decisions, codes, consent's step-up, the email and log entries. Tests:
   PKCE, exact redirect matching, loopback ports, re-consent, a write scope from a stale session.
10. `feat(apps)`: the token endpoint for codes, `hba_` and `hbr_`, the credential router, the edge proving `hba_`
    through apps' internal endpoint and its client.
    Tests: code replay, wrong verifier, wrong resource, a token at the wrong resource.
11. `feat(apps)`: refresh rotation, reuse detection, revocation (RFC 7009). Tests: a reused refresh token revokes its
    family and leaves another family alone.
12. `feat(apps)`: Settings' authorized-apps operations and the workspace's apps with access. Tests: narrowing applies
    to live tokens; an admin of one workspace sees nothing of another's. Built, with item 14.
13. `feat(www)`: the `/oauth/authorize` consent page, and its return through sign-in.
14. `feat(app)`: Settings › Applications and a workspace's Apps. Built, with item 12.
15. `feat(mcp)`: the MCP endpoint: versions, header validation, `Origin`, 405s, 401 discovery, an empty
    `tools/list`. Tests: each refusal.
16. `feat(mcp)`: tools from operations (`httpapi.Tool()`), and in-process dispatch through the edge. Tests: scope 403
    with its challenge, another workspace as a tool error, the rate limit counting tool calls, the access log line.
17. `feat(mcp)`: the first tools (the person, their workspaces), and a public docs page on connecting an MCP client.

**Phase 2: installable apps**

18. The developer surface: registering apps, versions, redirect URIs, client secrets (`hbk_`). Built.
19. App keys and the app's JWT (RFC 7523), with `private_key_jwt` at the token endpoint. `client_secret_basic` is
    built.
20. Installations: schema with row-level security, installing (owner or admin), upgrade requests for third-party
    apps, and Harbinger's own kept on their current version. Built.
21. Installation tokens (`hbi_`), the edge's installation principal, and per-installation rate limits. Built: the
    tokens, minted by the client credentials grant with a client secret, and the principal; the rate limit counts an
    installation as one caller. Left: minting with the app's JWT (item 19).
22. User-to-server tokens: the intersection at the edge.
23. The event catalog, the outbox, and the webhooks service's delivery and signing.
24. Installation subscriptions, Workspace settings › Installed apps, and Developer settings › Apps in www. The pages
    are built; subscriptions wait on 23.

**Phase 3: extending the inside**

25. App-registered scopes, events and extension points.
26. Hosted bundles: upload with a version, serving on `ext.harbingerusercontent.*` with their CSP.
27. The bridge SDK and the host's frames, starting with `workspace.sidebar.page`.
28. Tools an app adds to the MCP server, called with signed requests. Built ([tools apps add](#tools-apps-add)).

## Decided, and when to revisit

Each open question has an answer. Most wait on something, and the last column says what would reopen it: when that
happens, change the answer here.

| Question                                                                      | Decision                                                                        | Revisit when                                                                                                                                         |
| ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Support Dynamic Client Registration?                                          | No. It's deprecated, and it fills the registry with clients nobody vouches for. | A client we need supports neither metadata documents nor pre-registration, or the MCP spec drops the deprecation.                                    |
| Accept personal access tokens for MCP?                                        | Not in phase 1.                                                                 | People ask to configure an MCP client with a header, or a client we need can't do OAuth. Then only a token made with the MCP server as its resource. |
| Let a person untick single scopes at consent?                                 | No: all or nothing. Narrowing afterwards is in Settings.                        | People decline consent because an app asks for too much, or the clients we support handle a partial grant.                                           |
| Offer "all my workspaces, including future ones"?                             | Yes, never preselected, behind a recent sign-in.                                | Workspace admins ask to forbid it: the control arrives with phase 2's admin approval.                                                                |
| Ask for a recent sign-in for write scopes as well as "all workspaces"?        | Both.                                                                           | The security log shows many consents abandoned at the sign-in step, or passkeys make the step cheap enough to ask more often.                        |
| A grace window for racing refreshes?                                          | None: two refreshes with the same token are reuse.                              | The security log shows real clients' refresh families revoked by a race rather than by theft.                                                        |
| Give each app its own share of a person's 5,000 requests an hour?             | Not yet. The person's limit already stops an app buying more.                   | Rate-limit logs show one app spending a person's whole budget.                                                                                       |
| Let a workspace require admin approval before members authorize apps?         | Yes, in phase 2.                                                                | Phase 2 starts: build it then.                                                                                                                       |
| `ext.harbingerusercontent.*` on the Public Suffix List, or a separate domain? | The list. An opaque origin protects us until it's listed.                       | Before hosted UI extensions ship: submit it early, since a listing takes weeks, and add the step to [Before real users](go-live.md).                 |
| A grant unused for a year: revoke it?                                         | Yes, and tell the person.                                                       | The first grants near a year old: check the job and its email run as designed.                                                                       |

## Specifications read

Read on 2026-12-08, and designed to these versions:

| Specification                                                                                                                                      | Version read                                         | What we take from it                                                                                                      |
| -------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| [MCP: Authorization](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization)                                                 | 2026-07-28 (latest)                                  | RFC 9728 required; RFC 8707 `resource` required of clients; audience validation; no passthrough; scope challenges; `iss`. |
| [MCP: Client registration](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/client-registration)                       | 2026-07-28                                           | Client ID Metadata Documents **SHOULD**; pre-registration; Dynamic Client Registration **MAY** and deprecated.            |
| [MCP: Authorization server discovery](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/authorization-server-discovery) | 2026-07-28                                           | `resource_metadata` in `WWW-Authenticate`, or the well-known paths; RFC 8414 first.                                       |
| [MCP: Security considerations](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations)               | 2026-07-28                                           | PKCE S256 and `code_challenge_methods_supported`; refresh rotation for public clients; redirect hostname shown; SSRF.     |
| [MCP: Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http)                                  | 2026-07-28                                           | POST only, no sessions, header mirroring and `HeaderMismatch`, `Origin` validation.                                       |
| [MCP: Transports](https://modelcontextprotocol.io/specification/2025-11-25/basic/transports)                                                       | 2025-11-25                                           | Sessions optional and GET may be 405, so older clients are served statelessly.                                            |
| [OAuth 2.1](https://datatracker.ietf.org/doc/draft-ietf-oauth-v2-1/)                                                                               | draft-ietf-oauth-v2-1-17 (2026-10-31); MCP cites -13 | Exact redirects with loopback ports; code once and short-lived; rotation with reuse detection.                            |
| [OAuth Client ID Metadata Document](https://datatracker.ietf.org/doc/draft-ietf-oauth-client-id-metadata-document/)                                | draft-03 (2026-11-02); MCP cites -00                 | No shared secrets; no redirects followed; special-use addresses refused; 5 KB; cache rules.                               |
| [RFC 8414: Authorization Server Metadata](https://datatracker.ietf.org/doc/html/rfc8414)                                                           | RFC                                                  | The metadata document.                                                                                                    |
| [RFC 9728: Protected Resource Metadata](https://datatracker.ietf.org/doc/html/rfc9728)                                                             | RFC                                                  | Resource metadata and `resource_metadata`.                                                                                |
| [RFC 8707: Resource Indicators](https://www.rfc-editor.org/rfc/rfc8707.html)                                                                       | RFC                                                  | One resource per token; `invalid_target`.                                                                                 |
| [RFC 7009: Token Revocation](https://www.rfc-editor.org/rfc/rfc7009.html)                                                                          | RFC                                                  | `token`, `token_type_hint`; 200 for an unknown token; a refresh token's revocation cascades.                              |
| [RFC 9207: Issuer Identification](https://datatracker.ietf.org/doc/html/rfc9207)                                                                   | RFC                                                  | `iss` on authorization responses.                                                                                         |
| [RFC 7636: PKCE](https://datatracker.ietf.org/doc/html/rfc7636)                                                                                    | RFC                                                  | S256.                                                                                                                     |
| [RFC 7523: JWT bearer assertions](https://datatracker.ietf.org/doc/html/rfc7523)                                                                   | RFC                                                  | Installable apps' JWTs and `private_key_jwt` (phase 2).                                                                   |
| [RFC 6890: Special-purpose addresses](https://datatracker.ietf.org/doc/html/rfc6890)                                                               | RFC                                                  | The addresses the guarded fetcher refuses.                                                                                |
| [Standard Webhooks](https://github.com/standard-webhooks/standard-webhooks/blob/main/spec/standard-webhooks.md)                                    | main, read 2026-12-08                                | `webhook-id`, `webhook-timestamp`, `webhook-signature` (`v1`, HMAC-SHA256), `whsec_`.                                     |
