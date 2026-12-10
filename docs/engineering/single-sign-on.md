---
title: Verified domains and single sign-on
description: >-
  How a workspace proves it owns a domain, what that unlocks, and the design for single sign-on by OpenID Connect
  built on it: the flow, requiring it, testing before requiring, and recovery; and what identity decides now for later.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

A workspace that proves it owns a domain can do more for the people at it: invite them freely, and, with single
sign-on, have them sign in through the business's own identity provider. Both are free on every plan
([Pricing](../product/pricing.md)). Verified domains are built, and checked again every day; so are joining at one
and single sign-on by OpenID Connect and SAML, with directory sync, as this page describes. What's left of it is
[open work](open-work.md#single-sign-on).

Both are the `tenants` service's ([`services/tenants`](../../services/tenants/README.md)), beside the workspace they
belong to. Single sign-on also needs identity, which proves who a person is: [the sign-in](#signing-in) says which
service does what.

## Verified domains

An owner adds a domain, publishes the TXT record they're given at the domain's DNS, and verifies it. The domain is then
the workspace's, until it's removed.

- **Adding** (`POST /workspaces/{workspaceId}/domains`) keeps the domain as DNS compares it: lowercase ASCII, without a
  trailing dot. People write an internationalized domain in Unicode (`bücher.example`); it's mapped by IDNA's lookup
  rules (`golang.org/x/net/idna`) and kept in its `xn--` form, the API answering both (`domain` and `unicode`). An IP
  address, a single label or a name IDNA refuses is 422. A workspace has up to 100 domains. It answers with the record
  to publish:

  | Type  | Name                            | Value                                         |
  | ----- | ------------------------------- | --------------------------------------------- |
  | `TXT` | `_harbinger-challenge.<domain>` | 32 random characters, this workspace's alone. |

  Any number of workspaces may add the same domain, each with a value of its own, so publishing one workspace's value
  proves nothing for another.

- **Verifying** (`POST .../domains/{domainId}/verifications`) looks the record up, through a small resolver interface
  (`tenants.Resolver`: DNS as the host resolves in production, a fake in tests), within 5 seconds, holding no
  transaction open while it waits. The value found anywhere among the name's TXT records verifies it. Not there is 422,
  saying DNS can take a while; DNS not answering is 503. A verified domain answers as it is.
- **Subdomains are covered.** A verified domain covers every name under it: `example.com` covers `mail.example.com`.
- **One workspace at a time, down the tree.** A domain verified by one workspace can't be verified by another, nor can
  a name under it or above it (short of a top-level domain): 409, saying it's verified elsewhere and has to be removed
  there first. A workspace may verify a name under one of its own. The check is Postgres's, not the code's:
  `tenants.domains` is each workspace's, under forced row-level security, and `tenants.claimed_domains` is global, one
  row per verified domain, holding only the domain, never whose it is (as `tenants.held_slugs` holds only a slug). A
  trigger on `domains` keeps the two in step, so no path can verify a domain without claiming it, or remove a verified
  one, or delete its workspace, and leave it claimed. Claiming locks each name the domain is under, and the domain, in
  a transaction-scoped advisory lock, shortest first, then refuses a claim overlapping another workspace's (a name
  above it by equality, a name under it through an index on the reversed domain), so two workspaces verifying
  `example.com` and `mail.example.com` at once can't both succeed. The 409 is only said once the caller's own record is
  found, so learning that a domain is verified elsewhere takes control of its DNS.
- **Taking over.** A workspace whose record is found, for a domain another workspace holds, has the holder's record
  looked up at once. If every overlapping holder's record is gone, they lose the domain (unverified, in their security
  log, their owners emailed) and the prover gets it; if any holder's record is still there, it's 409 as above. To find
  the holders, the verifying transaction names the domain it has just proven (`app.proven_domain`, a transaction-local
  setting), and a read-only policy on `tenants.domains` shows it the other workspaces' verified domains overlapping that
  one, and only those.
- **Removing** (`DELETE .../domains/{domainId}`) frees a verified domain for another workspace at once. Deleting the
  workspace does too.

**Who.** Owners add, verify and remove domains: who may sign in to the workspace will hang on them. Admins see them,
since they invite people, and see which addresses aren't limited. Members don't. Every operation takes a session
alone: no app changes who may sign in to a workspace, whatever it was granted.

**What it unlocks.**

| What                                                                             | Built                                                                                                                                                                                           |
| -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Inviting addresses at it without the 5-a-day limit on an address                 | Yes. An address at a verified domain, or a name under it, gets every invitation the workspace sends; the workspace's own 50 a day still counts them ([invitations](workspaces.md#invitations)). |
| Someone with a verified address at it joining without an invitation, as a member | Yes, once an owner turns it on for the domain: [below](#joining-at-a-verified-domain).                                                                                                          |
| Single sign-on, and requiring it                                                 | Yes: [below](#single-sign-on).                                                                                                                                                                  |
| Claiming the accounts at it, as managed accounts                                 | No: [decided below](#managed-accounts).                                                                                                                                                         |
| Signing its portal's external accounts in on it                                  | No: [decided below](#a-workspaces-own-issuer).                                                                                                                                                  |

**The security log.** `workspace.domain.added`, `workspace.domain.verified`, `workspace.domain.removed`,
`workspace.domain.check_failed` (a check didn't find its record), `workspace.domain.unverified` (it stopped being
verified, by checks or a takeover), and `workspace.domain.joining_enabled` and `.joining_disabled`, in the workspace's
log, each naming the domain's ID, never the domain.

**The page** is the workspace's Verified domains (`/<slug>/settings/domains`), in its settings' Security group: each
domain in Unicode (its `xn--` form beside it when they differ) with its Verified badge, or the record to publish, its
name both as most DNS providers ask for it (`_harbinger-challenge`) and in full, each with a copy button; Add a domain,
Verify and Remove for owners, and a switch on each verified one to let people at it join. A verified domain whose record the checks can't find says since when, and when it stops
being verified, with the record again. Single sign-on, on the workspace's Authentication security
(`/<slug>/settings/security`), says what it needs, and whether the workspace has a verified domain yet.

### Checking again

A domain stays verified only while its record does. Verifying one schedules a check of it, every 24 hours at the
domain's own time of day: a periodic job in tenants' own queue (`tenants.jobs`) ([background jobs](architecture.md#background-jobs)),
its payload the workspace's and the domain's IDs alone.

| When a check                                       | Then                                                                                                                                                          |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| finds the record                                   | Nothing to do: `checked_at` moves on, and any failures are forgotten.                                                                                         |
| doesn't find it, the first time                    | `failing_since` is set, `workspace.domain.check_failed` logged, its owners emailed when it stops being verified if it's still gone; checked again in 6 hours. |
| doesn't find it, again                             | Counted; checked again in 6 hours.                                                                                                                            |
| has failed 4 times in a row, over 72 hours or more | It stops being verified: unverified, released for other workspaces, `workspace.domain.unverified` logged, its owners emailed; no more checks.                 |
| finds DNS not answering                            | Counts nothing either way: retried, backing off from a minute to an hour.                                                                                     |

Both thresholds, so neither a burst of checks nor one long gap unverifies a domain: a record has to be gone for three
days, seen gone at least four times. Its owners have those three days to publish it again; verifying it again starts
over.

The owners' emails, the first missed check's and losing the domain (by checks or a takeover), are security mail: a
verified domain decides who joins the workspace and signs in to it. Tenants sends them through identity
(`POST /messages`, category `security`, naming the workspace), so they always go, to each owner's primary address,
whatever they've turned off or routed elsewhere, as word of the workspace's access tokens and recovery codes does.

### Check now

Owners and admins can check a verified domain's record at once (**Check now**, `POST
/workspaces/{workspaceId}/domains/{domainId}/checks`), as the daily check does, and are told what it found: the
record (any failing is over); not the record, with how many other TXT records are at its name, never their values; or
DNS not answering. A record not found counts nothing, so checking often never hurries a domain's unverifying: the
daily checks alone do that. Ten checks an hour for each domain; a domain not yet verified is verified instead
([every connection can be tested](architecture.md#every-connection-can-be-tested)).

### Joining at a verified domain

Someone with a verified address at a workspace's verified domain, or a name under it, may join the workspace as a
member without an invitation, once an owner lets them. It's off until an owner turns it on, per verified domain
(`PATCH .../domains/{domainId}` with `joining_enabled`; a domain that isn't verified is 422), and off again as soon as
the domain stops being verified. Each change is in the workspace's security log, and every owner is emailed, as for
the domain's other events. Turning it off removes nobody who joined.

- **Finding them.** `GET /joinable-workspaces` answers the workspaces the caller may join, by name, each with the
  domain that lets them, never one they're in already. It looks only through the caller's own verified addresses: the
  transaction names their domains (`app.join_domains`, a transaction-local setting), and read-only policies on
  `tenants.domains` and `tenants.workspaces` show it the verified domains open to joining at them, and those domains'
  workspaces, and nothing else. An address someone hasn't verified finds nothing, so nobody learns which workspaces
  hold a domain by typing one.
- **Joining** (`POST /workspace-joins`, with `workspace_id`, and an idempotency key) checks the same, then again in the
  workspace's own tenant as it adds the membership, under its members' lock and its headcount, so a domain closed a
  moment before isn't joined. A workspace the caller can't join is 404, as one that doesn't exist. Someone in it already
  gets their membership as it is. It's `workspace.member.joined` (and `.added`) in the workspace's log and the person's.
- **Where it's offered.** Your workspaces (`/settings/workspaces`) lists the workspaces you may join, each with Join;
  making a workspace after signing up (`/new`) points to them when there are any, beside the invitations.

## Single sign-on

A workspace connects its identity provider by OpenID Connect or SAML 2.0; people at its verified domains sign in
through it; and its owners may require it, having tested it first. Its provider may also provision and deprovision its
members by SCIM 2.0 ([directory sync](#directory-sync)). All of it is free on every plan.

### The connection

One per workspace, tenants' (`tenants.sso_connections`, tenant-owned, row-level security forced), at
`/workspaces/{workspaceId}/sso-connection`: its owners and admins see it, its owners change it. Saving one takes a
verified domain.

| Field                    | What                                                                                                                    |
| ------------------------ | ----------------------------------------------------------------------------------------------------------------------- |
| `protocol`               | `oidc` or `saml`. Switching keeps nothing of the other's settings.                                                      |
| `issuer`                 | OpenID Connect: the provider's issuer URL, `https` only; its discovery document says the rest. SAML: its entity ID.     |
| `client_id`              | OpenID Connect: the client the provider registered for Harbinger. Null for SAML.                                        |
| `client_authentication`  | OpenID Connect: how the client proves itself at the token endpoint, `client_secret` (the default) or `private_key_jwt`. |
| `client_secret`          | Its secret, for `client_secret`, encrypted at rest ([below](#the-client-secret)); write-only, never answered.           |
| `jwks_uri`               | For `private_key_jwt`, where its public key is published, to register at the provider ([below](#the-clients-key)).      |
| `saml`                   | SAML: the provider's single sign-on URL (`https`), its signing certificates (PEM, up to three), when the first expires. |
| `tested_at`, `tested_by` | When an owner last signed in through it successfully, with these settings. Changing any of them clears it.              |
| `required`               | Whether members must sign in through it, kept on the workspace (`sso_required`), so every membership answer has it.     |

The redirect URI is the install's own, one for every workspace (`<APP_PUBLIC_URL>/sso/callback`), shown on the page to
register at the provider. The discovery document and the provider's keys are fetched through
[`internal/fetch`](../../internal/fetch/fetch.go), as every URL someone else gives the API is: `https` only, public
addresses only, no redirects, size and time limits. The keys are cached by their `kid`, fetched again when an ID token
names one not cached, at most once a minute.

### The client secret

The one secret here Harbinger must read back, to send to the provider, so it can't be hashed as tokens are. It's
sealed as every secret kept for use is ([secrets at rest](secrets.md)): AES-256-GCM under the install's key
(`ENCRYPTION_KEY`, required outside `APP_ENV=local`, checked at boot, never printed), the row's workspace and
connection IDs as associated data so a sealed value can't be moved to another row, and the key's name in each value so
a new key can seal while the old ones still open. Each workspace's weekly `tenants.reseal` job seals it again under a
new key. The plaintext lives only in the request that exchanges a code.

### The client's key

Where a provider takes it, `private_key_jwt` (OpenID Connect Core §9, RFC 7523) keeps no secret of the provider's at
all: the client proves itself with a key of its own. Choosing it makes the connection an RSA 2048 key, once, kept as
the secret is (sealed by `internal/secretbox`, the workspace and connection IDs and the method as associated data, and
re-sealed by the same `tenants.reseal` job), and kept while the connection is, so switching back and forth never asks the provider to learn a new one.

- **Its public half** is published at `GET /sso-connections/{ssoConnectionId}/keys`, on the API, as a JWK set (`RS256`,
  `use` `sig`, `kid` the key's RFC 7638 thumbprint), cacheable for five minutes, and 404 for a connection that doesn't
  prove itself by its key. The connection answers that address (`jwks_uri`), and the page shows it with a copy button,
  to register at the provider. The address names the connection's ID alone, and the set says nothing else.
- **At the token endpoint**, the code is sent with `client_id`, `client_assertion_type`
  (`urn:ietf:params:oauth:client-assertion-type:jwt-bearer`) and `client_assertion`: a JWT signed `RS256`, `iss` and
  `sub` the client ID, `aud` the token endpoint, a random `jti`, and a minute to live. A provider whose discovery
  document doesn't list `private_key_jwt`, or lists signing algorithms without `RS256`, fails before anything is sent.
- **Changing methods** on a required connection waits for a test, as any change does ([below](#test-before-requiring)).
  A secret sent with `private_key_jwt` is 422; switching to `client_secret` keeps the secret saved, if any, and
  otherwise needs one.

### Signing in

Identity proves the person; tenants keeps the workspace's setting, and holds the secret.

1. **Where.** The sign-in page links to single sign-on (`/sso`), which takes an address: if its domain, or one it's
   under, is verified by exactly one workspace with a tested connection (tenants answers identity, through its client,
   by the domain alone), the sign-in goes there. A workspace's own sign-in link (`/sso/<slug>`) starts it directly. A
   connection no owner has tested isn't offered to anyone else.

   **Offered by the address.** As an address is typed on the sign-in page, the page asks
   (`POST /sso-discoveries`, a moment after typing stops, once per domain) whether it signs in through single sign-on,
   and offers it at once when it does, beside the password. The answer (`single_sign_on`, true or false) is the
   domain's alone: whatever comes before the @, whether anyone has an account with it or not, it's the same, so it
   says nothing about a person. It names no workspace, and says only what starting a sign-in with the address
   (`/sso`) already does: that some workspace has verified the domain and tested a connection there. Owning a domain is
   public in DNS anyway; who owns it isn't said. One network may ask 120 times in 15 minutes (429), so the answer can't
   be swept across many domains quickly.

2. **The request.** Identity starts the authorization code flow at the provider's authorization endpoint with PKCE
   (`S256`), a `state` and a `nonce`, each 256 random bits, kept for 10 minutes and once only, `state` bound to the
   browser by a cookie, so a callback can't be replayed or completed in another browser. Scope `openid email`.
3. **The callback** (`/sso/callback`): identity checks `state`, then asks tenants, through its client, to exchange the
   code (with the PKCE verifier) at the token endpoint, by the client secret or [the client's key](#the-clients-key),
   so neither leaves tenants. Tenants validates the ID
   token and answers only what it proves: the issuer, the subject, the address and whether the provider verified it.
   - its signature, by the provider's keys, with the algorithm its key says (never `none`, never a symmetric one);
   - `iss` exactly the connection's issuer; `aud` holding the client ID, and `azp` it when present;
   - `exp` in the future, `iat` recent, a minute's leeway; `nonce` the one sent.
4. **The person.** Identity takes it from there:
   - `email_verified` must be true, and the address's domain one of **that workspace's verified domains**. Anything
     else is refused, so a provider can't speak for an address it doesn't own.
   - A person already linked to this issuer and subject is that person, whatever their address now says.
   - Otherwise the address must be one of an account's verified addresses: that account is linked
     (`identity.external_identities`: user, connection, issuer, subject; one account per subject).
   - **Accounts on the provider's word.** An address with no account gets one, its address verified by the provider's
     word, only when the workspace's [directory sync](#directory-sync) provisioned it, with the name the directory
     sent, which tenants then makes a member; or when the workspace lets people at that domain
     [join](#joining-at-a-verified-domain): tenants says so with the exchange (`joining_enabled`, for the address's
     domain). The account is linked, `account.sso.created` is in its log, and it joins the workspace as a member, as
     joining does. Otherwise it's refused, as before: a workspace that hasn't opened its domain decides who comes in
     by invitation or by its directory. A test never makes one.
5. **The session.** Identity starts a session as any sign-in does, recording how: `method` `sso`, and the workspace
   whose connection it came through (`identity.sessions`' `sign_in_workspace_id`). Its `auth.Principal` carries both, so
   the edge can ask.

### SAML

The same steps, by SAML 2.0's web browser profile, SP-initiated
([`services/tenants/saml.go`](../../services/tenants/saml.go)):

- **Each workspace is a service provider.** Its entity ID, and its assertion consumer service, is
  `<APP_PUBLIC_URL>/sso/saml/<workspace ID>`, shown on the page to register at the provider, so an assertion made for
  one workspace is never another's audience, nor addressed to it.
- **The request** goes by the HTTP-Redirect binding, unsigned, its `RelayState` the sign-in's `state`. Its ID is kept
  as the sign-in's nonce: the response must answer it, so a response the provider starts on its own isn't taken.
- **The response** comes back by the HTTP-POST binding. That post is cross-site, so the browser sends no `Lax` cookie
  with it: the app's ACS route answers a page that posts the same fields on to `/sso/saml/finish`, same-origin, where
  the binding cookie arrives, and that finishes as `/sso/callback` does, with `saml_response` for `code`.
- **Its checks**, tenants', after a maintained library has parsed it and verified its XML signatures against the
  certificates the owners entered, never one the response carries:
  - the assertion signed itself (a signature on the response alone isn't enough), by a certificate that hasn't expired;
  - exactly one assertion, unencrypted;
  - issued by the connection's entity ID; a success; `InResponseTo` this sign-in's request, in the response and its
    subject confirmation;
  - `Destination` and `Recipient` the workspace's ACS, its audience restriction the workspace's entity ID;
  - current: `NotBefore`, `NotOnOrAfter` and `IssueInstant`, a minute's leeway;
  - never seen before: each assertion's ID is kept until it expires (`tenants.sso_assertions`), and taken once.
- **The address** comes from an email attribute, or a NameID in the `emailAddress` format. SAML has no
  `email_verified`, so the address counts as the provider's word, which the verified-domain check bounds as it does
  for OpenID Connect: only an address at one of the workspace's verified domains signs anyone in.

### Directory sync

A workspace's identity provider provisions and deprovisions its members by SCIM 2.0 (RFC 7643 and 7644), at
`<API_PUBLIC_URL>/workspaces/<workspace ID>/scim/v2` ([`services/tenants/scim.go`](../../services/tenants/scim.go)),
its Users resource served by a maintained library.

- **Tokens.** Its owners make up to five directory sync tokens (`hbd_`, at `/workspaces/{workspaceId}/scim-tokens`,
  with a recent sign-in), each shown once and kept only as a hash. A token works at its workspace's endpoint alone: any
  other, or a revoked one, is 401.
- **Users.** A provisioned person (`tenants.scim_users`) has a `userName` and an address, which must be at one of the
  workspace's verified domains. While active, they're a member: at once if they have an account, else at their first
  single sign-on, which makes their account. Deactivated or deleted, their membership goes, as removing a member does,
  except the last owner's (409). Members added by hand are left alone.
- **Groups** aren't served: teams wait on them ([what teams wait for](open-work.md#what-teams-wait-for)).
- **Testing it.** Owners and admins test directory sync (`POST /workspaces/{workspaceId}/scim-tests`): Harbinger calls
  the workspace's endpoint over HTTP at its public address, as a provider does, for its service provider
  configuration, its schemas and a page of users, then says whether anyone could be provisioned (a verified domain).
  It uses a credential of its own, never a token of the workspace's: kept as a hash, for a minute, and refused
  anything but reading (403). Ten tests an hour for each workspace.
- **The page.** It's the workspace's settings' Directory sync (`/<slug>/settings/directory-sync`), for owners and
  admins: the endpoint to copy, what it syncs, the tokens, the test and the recent activity
  ([the app's surface](workspaces.md#the-apps-surface)).
- **Recent activity.** The endpoint keeps each request it answered (`tenants.scim_requests`, at `GET
/workspaces/{workspaceId}/scim-requests` for owners and admins): when, the operation (create, replace, patch,
  deactivate, delete, list, get), the resource type, the status, and which token, or the test. Never a name, an
  address or an attribute. The newest 50 from the last 30 days; each request lets go of what's past that. A request
  refused for its token isn't any workspace's, and isn't kept. Each token shows when it last brought a request.

### Conformance

No conformance suite for either protocol runs in CI unattended, so the standards' requirements and the published
attacks run as vectors: a test provider in Go ([`services/tenants/samltest`](../../services/tenants/samltest)) builds
and signs responses as a provider does, and the tests check each refusal (signature wrapping, comment injection, a
response-only signature, another key, an expired certificate, another workspace's audience, recipient or destination,
another request, an expired or replayed assertion). The SCIM tests send RFC 7644's requests (create, filter by
`userName`, PATCH with and without a path, PUT, DELETE), as providers send them. Both run against real Postgres, with
two workspaces.

### Requiring it

With `required` on, the edge asks, before a membership counts, for a session that came through the workspace's
connection, within the last 24 hours. A member with any other session gets 403 in that workspace (they know it exists:
it's their membership), with an error saying to sign in through the workspace's single sign-on and where; their other
workspaces are as they were. A personal access token or an app's token reaches the workspace only while its person has
such a session, so one made before the requirement, or by someone who never signed in through it, stops there.

The requirement applies to every member, the domain's or not: a workspace that requires single sign-on wants nobody
in without its provider's word. The page lists the members who haven't signed in through it yet before an owner
turns it on, saying they'll lose access to the workspace until they do.

### Test before requiring

Saving a connection doesn't change who may sign in. **Test configuration** runs the whole flow for the owner, by
OpenID Connect or SAML alike, in the same browser and the session that started it, against the settings saved, and
never makes an account or starts a session. Its result is kept on the connection (`last_test`, for owners and admins)
and shown on the security page check by check, each passed, failed or not reached
([every connection can be tested](architecture.md#every-connection-can-be-tested)):

| Protocol       | Checks, in order                                                                                                                                                                                   |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| OpenID Connect | discovery, the code's exchange, the ID token's signature, issuer, audience, clock, request (its nonce), subject, the email claim, the address's domain, the account                                |
| SAML           | a current certificate, the signature, issuer, status, destination (the ACS URL), request (`InResponseTo`), audience (the entity ID), clock, subject (`NameID`), email, replay, domain, the account |

A failure says why in our words and what to fix, naming the value to register where one is wrong: the redirect URI or
ACS URL, the entity ID, the certificate to enter. Nothing the provider sent is kept or echoed. A check is passed only
when it was made: one never reached is "not checked". Success records `tested_at` and links the owner; a failure
leaves `tested_at` as it was. New settings clear the last test. Only then can **Require single sign-on for all members** be checked, its consequence spelled out beside it:
members who haven't signed in through it can't reach the workspace until they do. Leaving it unchecked lets members
try it first. A new issuer, client ID, method or secret on a required connection is kept aside (`pending`) while sign-ins go
on with the settings tested, and replaces them only when a test of it succeeds, so a typo can't lock everyone out. A
sign-in started before the settings changed doesn't finish: it starts again with them as they are.

### Recovery

If the provider is down, or misconfigured after all, owners need a way in. Requiring single sign-on gives each owner
ten recovery codes, shown once, kept only as hashes, each good once. An owner signed in by Harbinger's own means
(password or emailed code) who enters one gets a new session (`method` `recovery_code`) that satisfies the
requirement for an hour, in that workspace only, enough to fix or turn off the connection. Using one is in the security log and emailed to every owner.
New codes take a recent sign-in, and replace the old ones. Admins and members have none: an owner fixes it for them.

### The security log

`workspace.sso.connection_saved`, `.connection_tested`, `.connection_removed`, `.required`, `.unrequired`,
`.recovery_codes_generated` and `.recovery_code_used`, and directory sync's `workspace.scim.token_created`,
`.token_revoked`, `.member_added` and `.member_removed`, in the workspace's log; a person's single sign-on sign-in
(`account.sso.signed_in`), its refusals (`.refused`) and an account it made (`.created`), in theirs.

### Decided

- **Encryption at rest:** `internal/secretbox`, as [above](#the-client-secret) and [secrets at rest](secrets.md) say,
  its key's name in each sealed value, the first key sealing and the rest only opening.
- **Verifying ID tokens:** a maintained JOSE library parses the token and the provider's keys; the checks above are
  ours. Tests run the whole flow against a fake provider in Go, with two workspaces.
- **POST through `internal/fetch`:** the code exchange, and the provider's keys, fetched guarded as documents are.
- **The client's key, per connection:** published on the API by the connection's ID, so a provider fetches it without
  a session and it moves with nothing else.
- **Joining, off by default:** owners open each verified domain to it themselves; accounts on the provider's word
  follow the same switch.
- **Tokens under a requirement:** a token reaches the workspace only while its person has a recent single sign-on
  session there, as [above](#requiring-it), for every member.

## Identity as it grows

Decided now, built in the waves named in [Core and apps](../product/core-and-apps.md#sequencing), because each would be
expensive to change once anyone relies on it.

### Two populations

Identity keeps two kinds of people, and never merges them: **members**, identity's own accounts, who may belong to many
workspaces; and each workspace's **external accounts**, its customers and partners signing in to its portal, the
workspace's alone ([people outside the workspace](../product/universal-capabilities.md#people-outside-the-workspace)).
The same person may be both, as two accounts that know nothing of each other.

### A workspace's own issuer

Each workspace is an OpenID Connect issuer of its own: at its subdomain, or at a verified domain of its own once it
sets one, with its own signing keys, sealed at rest as [secrets at rest](secrets.md#sealing-a-new-kind-of-secret)
says, rotated on the issuer's key ring and published at its own JWKS address. Its
portal signs external accounts in under it, and, where a workspace chooses, its members sign in to its other tools
under it ([the identity provider for connected tools](#the-identity-provider-for-connected-tools)). It's decided before the first token is issued, since a relying party bakes the issuer in:
moving it later breaks every one. Apps' OAuth tokens are another thing, opaque, from
[the API's authorization server](apps.md#the-authorization-server).

Sign-in on a workspace's own hostname is served at the edge, which issues certificates for custom hostnames and puts
bot and rate-limit controls in front of every sign-in page, as it does for ours.

### Managed accounts

A workspace with a verified domain may claim the accounts at it and govern them, after the managed-users pattern: the
accounts are created and removed by its identity provider, sign in only through it, and the workspace's owners decide
what else they may do, such as joining other workspaces. Directory sync already creates the accounts and moves the
memberships; claiming the accounts themselves, so they sign in only through the provider and their owners govern the
rest, is [open work](open-work.md#managed-accounts).

### Protocols, by maintained libraries

OpenID Connect, SAML and SCIM go through maintained libraries, each checked in CI against the standard's vectors
([conformance](#conformance)); the checks above and the decisions about who may sign in stay ours. OpenID
Certification is the goal.

### Passkeys and step-up

Two-factor authentication's design includes passkeys and **step-up**: a workspace's policy may ask for a fresh second
factor before a given action (exporting everything, changing who may sign in, an agent's sensitive writes), answered
with RFC 9470's challenge as [confirming it's you](architecture.md#requests) already is.

### Pricing

External accounts count only through the meters they already move (records, requests), never a meter per person or
per monthly active user, and no connection, single sign-on or SCIM, costs anything
([Pricing](../product/pricing.md#our-promises)).

### The identity provider for connected tools

Sign-in goes either way, at the workspace's choice: its identity provider for Harbinger (above), or Harbinger as the
identity provider for its other tools. Neither is required, and being an identity provider isn't a goal in itself
([single sign-on and SCIM](../product/universal-capabilities.md#single-sign-on-and-scim)). The second is the core's,
optional, in wave 2, on the issuer above: an OpenID Connect and SAML provider, with SCIM out to the tools. A connector
offers it where the tool supports it, and none waits on it. Each person's last sign-in to each tool is exposed to apps,
for reclaiming unused seats and access reviews. Governing that access (requests, reviews and
certifications, birthright access, joiners, movers and leavers, joined to Employees) is **Access**, a first-party app
for wave 5. It isn't core.
