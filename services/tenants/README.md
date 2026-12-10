# tenants

The control plane. People call a tenant a **workspace**: each one, and who belongs to it with what role (owner, admin,
member). A person can belong to several and switch between them. It's the one service whose central table isn't
tenant-owned: a workspace is the thing the others are owned by, and its ID is their `tenant_id`.

- **Its tables** (`migrations/`): `workspaces` and `memberships`, both under forced row-level security. A membership is
  seen from its workspace (`database.InTenant`) or by its own member across workspaces (`database.AsUser`), which is how
  someone lists the workspaces they can switch to. A workspace is seen from itself or by its members.
- **The edge's question** (`auth.Workspaces`): whether a user may act in a workspace, by its ID. No such workspace and
  someone else's are one answer, so nobody learns which workspaces exist.
- **Its operations**: create a workspace (its creator is its owner), list yours (filtered by slug, to find one by its
  address), get one by its ID; list its members, change their roles and remove them, or leave (`members.go`), each as
  the caller's role allows (`permissions.go`); invite people by address or account, and resend or revoke
  invitations (`invitations.go`, rate limited in `limits.go`); and, for the person invited, their invitations,
  accepting and declining (`invitee.go`); its teams, and who's in each as a maintainer or a member (`teams.go`, in
  `teams` and `team_members`, the workspace's rows alone); rename it, change its slug or delete it (`settings.go`). How it all works for a team: [Workspaces and their
  members](../../docs/engineering/workspaces.md).
- **Each workspace's plan** (`plans.go`), where the install bills: Free or Pay as you go, pending until a card is on
  file (its owner alone, nothing metered), and an operator's complimentary grant. The plans a person may choose
  (`GET /plans`), a workspace's entitlements, the one-Free-per-owner rule and Free's member cap; billing moves a plan
  through the internal `/plans` endpoint. Deleting a workspace tells billing first, through its client
  (`services/billing/client`), so nothing of it is billed again ([Billing and
  entitlements](../../docs/engineering/billing.md)).
- **Its verified domains** (`domains.go`): owners add a domain, publish its TXT record and verify it, looked up through
  a resolver (DNS, or a fake in tests). One workspace at a time verifies a domain or any name above or under it
  (`claimed_domains`, global, kept in step by a trigger); one whose record is found takes a domain over from a
  workspace whose record is gone. Each verified domain is checked again every day (`domainchecks.go`, a job in
  its own queue, `tenants.jobs`), and stops being verified once its record has been gone for 72 hours and 4 checks. Addresses at a
  verified domain, or under it, are invited without the 5-a-day limit on an address
  ([Verified domains and single sign-on](../../docs/engineering/single-sign-on.md)). Owners and admins check one now
  (`domaincheck.go`), told what was found.
- **Joining at a verified domain** (`joining.go`): owners open a verified domain to joining, and people with a
  verified address at it find the workspace (`/joinable-workspaces`) and join it as members without an invitation
  (`/workspace-joins`), found through their own addresses' domains alone (`app.join_domains`); identity joins an
  account single sign-on made through the internal `/domain-joins` endpoint
  ([Joining](../../docs/engineering/single-sign-on.md#joining-at-a-verified-domain)).
- **Each workspace's single sign-on** (`sso.go`, `oidc.go`, `saml.go`, `ssokeys.go`, `sso_connections`,
  `sso_recovery_codes`, `sso_assertions`): its connection to an identity provider by OpenID Connect or SAML 2.0, which
  takes a verified domain. By OpenID Connect it proves itself by a client secret or by a key of its own
  (`private_key_jwt`, its public half at `/sso-connections/{id}/keys`), either sealed with `internal/secretbox`
  (`ENCRYPTION_KEY`), re-sealed under a new key by the workspace's weekly job (`reseal.go`,
  [Secrets at rest](../../docs/engineering/secrets.md)), and never answered. It's tested by an owner before it can be
  required (`workspaces.sso_required`), and owners' recovery codes are kept as hashes. Identity proves the person
  through the internal `/sso-authorizations` and `/sso-exchanges` endpoints: tenants fetches the provider's discovery
  document and keys, exchanges the code with the secret or the key, which never leave it, and checks the ID token; or
  checks a SAML response against the certificates its owners entered, taking each assertion once
  ([Single sign-on](../../docs/engineering/single-sign-on.md#single-sign-on)). An owner's test is kept on the
  connection, check by check, with what to fix (`diagnosis.go`, `sso_connections.last_test`).
- **Each workspace's directory sync** (`scim.go`, `scim_tokens`, `scim_users`): the SCIM 2.0 endpoint its identity
  provider provisions and deprovisions members at, with the `hbd_` tokens its owners make, kept as hashes; a
  provisioned person with an account is a member at once, one without at their first single sign-on, which identity
  reports through the internal `/sso-provisions` endpoint
  ([Directory sync](../../docs/engineering/single-sign-on.md#directory-sync)). Owners and admins test it, Harbinger
  calling the endpoint with a read-only credential of a minute (`scimtests.go`, `scim_test_credentials`), and see its
  recent requests, never what they carried (`scim_requests`, the newest 50 from 30 days).
- **Each workspace's own access tokens** (`access_tokens.go`, `workspace_access_tokens`): `hbw_` tokens its owners and
  admins make, acting as the workspace itself with no person, in it alone. The edge proves one through the internal
  `/authenticate` endpoint, by its hash, which the table's policy lets a transaction holding the token see, and nothing
  else ([access tokens](../../docs/engineering/workspaces.md#access-tokens)).
- **Who people are** it asks identity, through identity's client (`services/identity/client`), over HTTP: never its
  tables or its Go package.
- **A deleted account** (`closures.go`): identity asks, through this service's client, what deleting someone's account
  would do to each of their workspaces (`/closure-plans`), then has it done (`/closures`): refused while they're the
  only owner of one with other members; a workspace where they're the only member is deleted, as its owner would;
  every other one they leave; and invitations to the account are deleted. Their memberships and invitations are part
  of their account's export (`/person-exports`).
- **Single-workspace mode** (`single.go`, `WORKSPACE_MODE=single`): the install runs one workspace. Making another is
  refused once it has one, counted in `workspace_tally` (install-wide, kept by a trigger in every mode), and identity
  asks the internal `/sign-up-checks` endpoint before a code makes an account: only while there's no workspace, or for
  an address with an invitation waiting ([single-workspace
  mode](../../docs/engineering/workspaces.md#single-workspace-mode)).
- **What changes** it records to the security log (`internal/securitylog`, through `log.go`), in each change's own
  transaction.

The API addresses a workspace by its ID: `/workspaces/{workspaceId}`, and every service's routes under it. Its slug is
a field, its address for people: `/<slug>` in www, and one day `<slug>.useharbinger.com`, so it's a DNS label, 3 to 40
lowercase letters, digits and single hyphens, unique, and never one of the platform's own names (`api`, `www`,
`sign-in`, ...). Its owners may change it: nothing in the API is addressed by it, and for 90 days the old one still
finds the workspace for its members (`slug_redirects`), and no other workspace may take it (`held_slugs`).
