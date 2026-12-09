---
title: "0005. Apps, OAuth and the MCP server"
description:
  "One app registry with versioned manifests, our own OAuth 2.1 authorization server with opaque audience-bound tokens,
  and an MCP server in the API's binary."
kind: reference
owner: "@syntaqx"
reviewed: 2026-12-08
---

Status: Accepted (2026-12-08). The open questions were decided as recommended; each has a condition for revisiting it,
below.

## Context

People need to reach their data from other software, in the workspaces they choose. MCP clients are the first such
software. Later, other companies will build apps on Harbinger: apps a workspace installs, that act as themselves,
receive events, and put their own UI inside the product. Today a caller proves who they are with a session (`hbs_`)
or a personal access token (`hbp_`). The edge turns `/workspaces/{workspaceId}` into the tenant only through the
caller's membership, and every query runs in `database.InTenant`.

The MCP authorization spec (2026-07-28) builds on OAuth 2.1, and requires Protected Resource Metadata (RFC 9728) and
audience-bound tokens through Resource Indicators (RFC 8707). It recommends Client ID Metadata Documents for clients
with no prior relationship, and deprecates Dynamic Client Registration (RFC 7591). The design is in
[Apps, authorization and MCP](../apps.md). This record holds the decisions.

## Decision

1. **One registry, two kinds of app, versioned manifests.** Every client is an app with versions, and every version
   is a manifest: OAuth apps first, installable apps later, and even clients we know only from a metadata document.
   The manifest's schema (`manifest_version` 1) defines `oauth`, `installation`, `tools`, `extensions` and
   `connect_origins` from the start, and every grant and installation records the version it accepted. It's a new
   service, `apps`.
2. **Our own authorization server, in the API.** The issuer is the API's origin. The authorization endpoint is a www
   page, since only www holds the person's session. The token and revocation endpoints are the API's. We don't adopt
   a hosted identity provider: grants are tied to workspaces, memberships and our scope catalog, which only we know.
3. **Opaque, checksummed tokens, not JWTs.** `hba_` access tokens (an hour), `hbr_` refresh tokens (rotated on every
   use, reuse revoking the family), `hbc_` codes (60 seconds, once). Later, `hbi_` installation tokens. Each is made
   by `credential.New` and stored as a hash with a hint, like `hbp_`. This follows the playbook. The issuer and the
   resource servers share a process and a database, so a lookup is local; in exchange, revocation and narrowing take
   effect at once.
4. **PKCE S256 for every client; exact redirect URIs**, loopback's port excepted; `iss` on every authorization
   response (RFC 9207).
5. **Client ID Metadata Documents and pre-registration; no Dynamic Client Registration.** The spec says the first
   **SHOULD** be supported, and deprecates the last. Documents are fetched through one guarded fetcher (special-use
   addresses refused, no redirects, 5 KB). We never fetch a client's logo.
6. **One resource per token.** The REST API (`https://api.useharbinger.com`) and the MCP server
   (`https://api.useharbinger.com/mcp`) are separate audiences, and the edge refuses a token at the other. Sessions
   and personal access tokens aren't accepted at `/mcp`.
7. **Grants narrow, membership decides.** A person picks workspaces at consent: some, or all, including future ones.
   The edge requires the membership **and** the grant. Either missing is 404, and the tenant is still only ever the
   membership's workspace. A token never decides a tenant. Write scopes and "all workspaces" ask for a recent sign-in.
8. **One vocabulary.** An installable app's permissions are scopes, the same `<resource>:<action>` strings. Scopes
   gain a level (`user` or `workspace`) and the kinds that may hold them. Scopes, events, MCP tools and extension
   points become registries the core owns, which modules write to under their own namespace.
9. **The MCP server is in the API's binary**, at `/mcp`, on Streamable HTTP 2026-07-28 with no sessions. Clients on
   2025-11-25 are served statelessly too. Its tools are generated from the Huma operations that opt in. Each tool call
   is dispatched in-process through the API's router and edge, with the principal already proved, so scopes,
   workspaces, rate limits and logs are the API's own. There's no token passthrough.
10. **OAuth and MCP endpoints sit outside the house rules.** They speak their specifications' wire formats
    (form-encoded requests, `{"error": …}`, JSON-RPC), so they're plain handlers, like the probes. The operations
    www calls to run consent follow every house rule.
11. **Hosted UI extensions, when they come**, run in sandboxed frames on `ext.harbingerusercontent.*`, an origin per
    app, hosted bundles first, and talk to the product only through a `postMessage` bridge. The frame never holds a
    token.
12. **A security log, as a platform package** (`internal/securitylog`, its own schema), since what it records comes
    from every service.

## Consequences

- Phase 1 ships OAuth apps, consent, Settings › Applications and the MCP server. Installable apps and hosted UI
  extensions add tables, kinds and routes, without reworking phase 1's ([the seams](../apps.md#seams-the-first-prs-lay)).
- Every request with an `hba_` costs a lookup, as sessions and personal access tokens already do. If a service is
  split out, it introspects tokens through the API rather than verifying them.
- A client that supports only Dynamic Client Registration can't connect until we add it.
- An MCP client and a REST client of the same app need a token each, one per resource.
- Two refreshes racing with the same refresh token look like theft, and revoke the family. Clients must serialize
  refreshes.
- `/oauth/*` and `/mcp` don't appear in the OpenAPI document. They're documented in their metadata and in prose.
- Every cross-workspace list must filter by the grant (`Principal.InWorkspace`), and its tests must prove it with two
  workspaces.
- www's Content-Security-Policy gains one reviewed `frame-src` entry when hosted UI extensions arrive, and no
  per-app origins.

## Decided, and when to revisit

Each question was decided as recommended on 2026-12-08. A decision that waits on something says what would reopen
it: when that happens, revisit it here, with a new ADR if the answer changes.

| Question                                                                      | Decision                                                                        | Revisit when                                                                                                                                         |
| ----------------------------------------------------------------------------- | ------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| Support Dynamic Client Registration?                                          | No. It's deprecated, and it fills the registry with clients nobody vouches for. | A client we need supports neither metadata documents nor pre-registration, or the MCP spec drops the deprecation.                                    |
| Accept personal access tokens at `/mcp`?                                      | Not in phase 1.                                                                 | People ask to configure an MCP client with a header, or a client we need can't do OAuth. Then only a token made with the MCP server as its resource. |
| Let a person untick single scopes at consent?                                 | No: all or nothing. Narrowing afterwards is in Settings.                        | People decline consent because an app asks for too much, or the clients we support handle a partial grant.                                           |
| Offer "all my workspaces, including future ones"?                             | Yes, never preselected, behind a recent sign-in.                                | Workspace admins ask to forbid it: the control arrives with phase 2's admin approval.                                                                |
| Ask for a recent sign-in for write scopes as well as "all workspaces"?        | Both.                                                                           | The security log shows many consents abandoned at the sign-in step, or passkeys make the step cheap enough to ask more often.                        |
| A grace window for racing refreshes?                                          | None: two refreshes with the same token are reuse.                              | The security log shows real clients' refresh families revoked by a race rather than by theft.                                                        |
| Give each app its own share of a person's 5,000 requests an hour?             | Not yet. The person's limit already stops an app buying more.                   | Rate-limit logs show one app spending a person's whole budget.                                                                                       |
| Let a workspace require admin approval before members authorize apps?         | Yes, in phase 2.                                                                | Phase 2 starts: build it then.                                                                                                                       |
| `ext.harbingerusercontent.*` on the Public Suffix List, or a separate domain? | The list. An opaque origin protects us until it's listed.                       | Before hosted UI extensions ship: submit it early, since a listing takes weeks, and add the step to [Before real users](../go-live.md).              |
| A grant unused for a year: revoke it?                                         | Yes, and tell the person.                                                       | The first grants near a year old: check the job and its email run as designed.                                                                       |
