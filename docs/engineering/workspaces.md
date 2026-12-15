---
title: Workspaces and their members
description: >-
  How a workspace works for a team: its roles, inviting people, managing members, its teams, its settings, and where
  what comes later fits.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

A workspace is a tenant, as people see it: a business's data, and the people who work in it. It's modeled on how
organizations work on code-hosting platforms: a person has one account and belongs to as many workspaces as they're
invited to, each membership carrying a role; owners run the workspace, and nobody is ever added without accepting.

Everything here is the `tenants` service's ([`services/tenants`](../../services/tenants/README.md)): workspaces,
memberships, invitations, teams and the old addresses a workspace keeps. It knows people only by their IDs, and asks
identity for their names and addresses over HTTP, through identity's client
([how services talk](architecture.md#how-services-talk-to-each-other)). Tenancy doesn't change: the edge makes a
workspace the request's tenant only through the caller's membership, another workspace is 404, and every test uses
two.

## Roles

Three roles, each a set of permissions. The code asks whether a membership has a permission (`can(role, permission)`
in `services/tenants`), never which role it is, so roles can later be defined by a workspace without the operations
changing.

| Permission                                                           | Owner | Admin | Member |
| -------------------------------------------------------------------- | :---: | :---: | :----: |
| See the workspace and its members                                    |   ✓   |   ✓   |   ✓    |
| Leave it                                                             |   ✓   |   ✓   |   ✓    |
| See, send, resend and revoke invitations, as admin or member         |   ✓   |   ✓   |        |
| Change a member's role between admin and member; remove either       |   ✓   |   ✓   |        |
| Rename the workspace                                                 |   ✓   |   ✓   |        |
| Invite an owner, make anyone an owner, demote or remove an owner     |   ✓   |       |        |
| Change the workspace's slug                                          |   ✓   |       |        |
| Delete the workspace                                                 |   ✓   |       |        |
| Manage apps with access and installed apps ([apps](apps.md))         |   ✓   |   ✓   |        |
| Create, change and delete any team, and choose who's in it           |   ✓   |   ✓   |        |
| See the workspace's domains ([verified domains](single-sign-on.md))  |   ✓   |   ✓   |        |
| Add, verify and remove its domains                                   |   ✓   |       |        |
| Make, see and revoke the workspace's [access tokens](#access-tokens) |   ✓   |   ✓   |        |

**Why admin.** A team of more than a few people needs someone who can add and remove colleagues without also
being able to delete the workspace or take it from its owners. That's the split code-hosting organizations draw
between owners and those who manage people, and [Apps, authorization and MCP](apps.md) already speaks of "owners and
admins".

**The guarantees.**

- **There's always an owner.** The last owner can't leave, be removed or be demoted: 422, saying to make someone else
  an owner first. Every change to a workspace's memberships takes the workspace's lock first (a transaction-scoped
  advisory lock), so two owners stepping down at once can't both succeed; and a constraint trigger checks, at commit,
  that a workspace that still exists still has an owner, so a code path that forgets can't leave one ownerless.
- **Nobody acts above their role.** An admin can't make an owner, change an owner's role or remove one. Anyone may
  lower their own role or leave, the last owner excepted.
- **A role is decided at every request.** The edge reads the membership afresh for each request, so a change takes
  effect on the caller's next request.

**App-defined permissions, later.** An app will register its permissions the way it registers its scopes
(`crm.deals:write`), and a workspace will define roles of its own as sets of permissions, the built-in three staying
as they are. Then a membership's `role` names a role rather than one of three words, and `can` reads the role's set.
Nothing built now has to change for it: operations already ask for a permission, not a role.

## Members

A member is a person in a workspace, addressed by their user ID: `/workspaces/{workspaceId}/members/{memberId}`.

- **Listing** shows each member's name, primary address and avatar (from identity), their role and when they joined,
  oldest first. Every member sees the list: they work together, and need to know who can see what they write.
- **Changing a role** is a merge patch of `role`, within the rules above.
- **Removing** someone deletes their membership. **Leaving** is removing yourself.

**What removal revokes.** The edge asks for the membership on every request under a workspace, and an OAuth access
token reaches a workspace only where its person is a member ([the edge](apps.md#the-edge)). So the moment the
membership is gone:

- every request the person makes under the workspace is 404, by whichever credential; their sessions keep working
  everywhere else, in their account and their other workspaces;
- every app token they granted that reaches the workspace is 404 there too, and keeps working in their other
  workspaces. A test proves both, with an app's token granted the workspace, before and after.

Tenants tells `apps` of the departure through its client (`POST /departures`), which takes the workspace from every
grant of theirs that picked it ([consent](apps.md#consent)), so joining again revives none. A grant to every workspace
of theirs reaches it again if they rejoin, as they chose; the workspace's Apps page shows it, and an owner or admin can
remove it.

## Invitations

Nobody is added to a workspace without accepting. Owners and admins invite; the invited person accepts.

- **By email, or by account.** An invitation names an address (`email`) or an existing person (`user_id`, as a
  members list elsewhere shows them), with the role they'll have. Admins invite admins and members; owners invite
  anyone.
- **It's emailed** to the address, or to the person's primary address, through `internal/mail`, as identity sends its
  mail. The email says who invited them, to which workspace, as what, and until when, and links to
  `/invitations/{invitationId}` on the app, beside the API, in the same layout as every other email.
- **Accepting needs the right account.** The invitation is shown to, and accepted by, only someone signed in as the
  person invited: for an address, an account that has verified it; for an account, that account. Someone without an
  account signs up with the address, which proves it, and comes back to the invitation. Nothing in the link is a
  secret: knowing an invitation's ID gets nobody anything, since proving the address is what lets them in.
- **Seven days.** An invitation expires seven days after it was last sent. Expired ones stay listed, marked, so they
  can be resent.
- **Resent, revoked, declined.** Resending emails it again and starts its seven days over. Revoking withdraws it, and
  declining is the invited person's revoking; either deletes it, and so does accepting.
- **Listed as pending** on the workspace's Invitations page, for owners and admins: the address or person, the role, who invited
  them, when it was sent and when it expires.
- **One at a time.** An address or a person has at most one invitation to a workspace: inviting again is 422, saying
  to resend the one there is. A person who's already a member can't be invited by account. By address nobody can tell,
  so it's invited as any other, and accepting it as a member changes nothing.
- **It never says whether an address has an account.** Inviting an address answers the same, and sends the same
  email, whether or not an account has it. Only the invited person learns anything, by signing in.

**Rate limits**, in Postgres by the generic cell rate algorithm, as identity's are (`tenants.invitation_limits`, keyed
by a hash, never the address):

| Limit                                                     | Past it                                                                 |
| --------------------------------------------------------- | ----------------------------------------------------------------------- |
| 50 invitations sent a day by a workspace, resends counted | 429 with `Retry-After`.                                                 |
| 5 sent a day to one address, from every workspace         | Nothing more is sent, and the answer is the same, as identity's codes'. |

An address at a domain the workspace has [verified](single-sign-on.md#verified-domains), or a name under it, isn't held
to the second: the workspace owns it.

The second keeps workspaces from flooding someone's inbox, and answers alike so it can't tell one workspace about
another's invitations.

**How it's isolated.** An invitation is the workspace's row (`tenant_id`, row-level security forced), seen from its
workspace, or by the person invited: its policy also matches `user_id` to `app.user_id`, and `email` to one of
`app.user_emails`, the caller's verified addresses, which tenants asks identity for and sets for the transaction.
Accepting then adds the membership in the workspace's own tenant, found from the invitation the caller could see.
That's the one way a person becomes a member, and the one way a request reaches a workspace's tenant without already
being in it.

**The accept page** (`/invitations/{invitationId}` on the app) shows who invited you, to which workspace, as what, and
until when, with Accept and Decline. Signed out, it asks you to sign in or sign up with the invited address, and
brings you back. Signed in as someone the invitation isn't for, it says so, names the account you're signed in as,
and offers to switch, without saying anything of the invitation. Signed in, it's in your account's sidebar, beside
your settings; signed out, in the account pages' look.

**Your invitations** wait for you on Your workspaces (`/settings/workspaces`), each with the way to its page, and a
line under the form on `/new` points to them, so someone removed from their only workspace, or invited before they
had one, finds them where they land.

## Teams

A team is a workspace's named group of its members: Design, Support, the people on one account. Each has a name (1 to
100 characters), an address in the workspace (`/<slug>/teams/<team>`, its slug: lowercase letters and digits in words
joined by single hyphens, made from its name unless one is given, unique in the workspace) and, optionally, a
description of up to 500 characters. It's addressed in the API by its ID: `/workspaces/{workspaceId}/teams/{teamId}`.

- **Everyone sees every team.** Any member lists the workspace's teams and who's in each, as they list its members:
  there are no hidden teams.
- **Two roles in a team.** Someone in a team is its **maintainer** or a **member** of it. A team's maintainers change
  its name, address and description, add the workspace's members to it, change their roles in it and take them out of
  it. Owners and admins (anyone with `teams:manage`) do all of that for every team, and they alone create and delete
  teams, set what a team grants and put one team in another. Anyone in a team may leave it.
- **A team holds only the workspace's members.** Adding someone who isn't a member of the workspace is 422, and says
  nothing of whether they have an account. Removing someone from the workspace, or their leaving it, takes them out of
  its teams in the same statement: `team_members` references the membership, `ON DELETE CASCADE`. The log has that as
  the member's removal, not as a removal from each team. Deleting a team leaves everyone in it in the workspace.
- **A team grants.** It grants permissions, each at a reach, as a role does
  (`PUT /workspaces/{workspaceId}/teams/{teamId}/grants`), and its members hold them beside what their role grants,
  each at the widest reach either gives ([teams](permissions.md#teams)). A membership stays the one thing that lets
  anyone into a workspace: a team holds only members.
- **Teams within teams.** A team may be in another (`parent_id`), up to 8 teams deep and never in itself. What a team
  grants reaches the members of every team in it, to any depth; the teams a member reaches at team level are theirs
  and those in them. Deleting a team moves its teams to its parent.

**How it's isolated.** `tenants.teams`, `tenants.team_members`, `tenants.team_grants` and `tenants.team_ancestors`
(the closure of the teams' tree) are the workspace's rows (`tenant_id` leading every
index, row-level security forced), seen and written only from the workspace (`database.InTenant`). Another workspace's
team is 404 by its own path or the caller's; a member without the role for a change gets 403.

## Workspace settings

- **Rename** (owners and admins): 1 to 100 characters.
- **Change the slug** (owners): the same rules as at creation. **The old slug keeps working for 90 days** for the
  workspace's own members: the app finds a workspace by its slug in the caller's own list (`GET /workspaces?slug=`),
  which also matches a slug the workspace had in the last 90 days, and the app redirects to the current one. **An old
  slug is held while it redirects**: no other workspace may take it for those 90 days (`tenants.held_slugs`, a global
  table of slugs and when they're free, never whose they were), so none receives the traffic meant for the one that
  had it. The workspace itself may take it back, and deleting a workspace frees its slug and its old ones at once.
- **Delete** (owners): only from a session signed in within the last 10 minutes
  ([confirming it's you](architecture.md#requests)), and only with the slug typed out (`?confirm=<slug>`, 422
  otherwise). It deletes the workspace, its memberships, its invitations and its old slugs at once, and the slug is
  free. Every other service's rows for it become unreachable that moment, since nobody is a member any more. The same
  transaction records `workspace.deleted`, and every service purges the workspace from its schema
  ([events](events.md#what-changes-where)). There's no grace period to restore it from, yet.
- **Transfer ownership** is two steps, each an ordinary role change: make another member an owner, then lower your own
  role or leave. The app does both from one dialog.
- **Maximum token lifetime** (owners): how long a token may be made to work and still reach the workspace
  ([below](#maximum-token-lifetime)).

## Access tokens

A workspace access token (`hbw_`) is the workspace's own credential, for a script or a service that works for the
workspace rather than for anyone in it. It acts as the workspace itself: no person is behind it, so it survives
anyone leaving, its maker included. A person's own tokens (`hbp_`, identity's) stay as they are, for acting as them.

- **Who.** Owners and admins make, list and revoke them (`access-tokens:manage`), from a session alone, and making one
  asks for a recent sign-in, as a personal access token does. A member is told who to ask (403); anyone else, 404.
- **What it holds.** A name, its scopes, an expiry, when it was last used, and who made it, for the record alone: it
  never acts as them. Its scopes are workspace scopes a workspace access token may hold (`scope.Holds`): never a user
  scope, nor one whose operations name the person who did them, so `invitations:write` isn't one (an invitation says
  who sent it). Today: `members:read`, `members:write`, `invitations:read`.
- **It expires when its maker chooses,** at most 366 days after it's made, or never: `expires_at` is required, and
  `null`, sent explicitly, is a token that works until it's revoked. Nobody's account ends one, and nobody leaving
  does, so the form starts at 90 days, offers "No expiration" last, and warns against it; one that never expires is
  marked "Never expires" wherever it's shown. Revoking ends any at once. Where the workspace has a
  [maximum token lifetime](#maximum-token-lifetime), it must expire within it: the form offers only what the policy
  allows, and the API refuses the rest (422).
- **Its owners are told.** Making or revoking one emails each of the workspace's owners, whoever did it among them:
  who did it, the token's name, its scopes, its expiry ("Never" when it has none, with a warning), and a link to it.
  Tenants sends it through identity's `POST /messages` (identity's client), as only identity knows their addresses.
  The token is made or revoked whether or not the email goes.
- **Where it reaches.** Its own workspace alone: any other is 404, as if it didn't exist. Only operations declaring
  `auth.Workspace(scopes...)` take it; everything a person does (`auth.User`) or only a session may
  (`auth.SessionOnly`) is 403. Where an operation checks a member's role, it acts as an admin, never as an owner, so
  no token takes the workspace from its owners, nor does more than an admin who made it could.
- **Shown once,** checksummed, hashed at rest, its last four characters kept as its hint, like every token
  ([credentials](apps.md#credentials)). At most 50 of a workspace's work at once.
- **Counted per workspace.** Its requests count against the general rate limit as the workspace's
  (`workspace:<id>`), every token of a workspace's together, so making more buys no more, as a person's tokens all
  count as theirs.

**How it's isolated.** A token is its workspace's row (`tenants.workspace_access_tokens`, `tenant_id`, row-level
security forced), listed, read and revoked in the workspace's tenant alone. The edge must find a token by its hash
before anyone knows whose it is, so the table's policy also shows a row to a transaction holding that token
(`app.token_hash`, its SHA-256): that row alone, whatever its workspace, and only to someone who has the token. It's
how the edge proves one (`POST /authenticate`, tenants' internal endpoint, through its client) and marks it used, in
its workspace's tenant; nothing can be listed or guessed that way. With neither set, a query errors.

## Single-workspace mode

An install runs as many workspaces as people make, unless `WORKSPACE_MODE=single` says it runs one: for a business
hosting Harbinger for itself alone ([self-hosting](../../web/docs/content/docs/get-started/self-hosting/index.mdx#single-workspace-mode)). It's read as the
API, the app and the site start, `multi` when unset, and any other word stops them (`internal/config`'s
`LoadWorkspaceMode`, `@harbinger/config`'s `workspaceMode`). Everything else stays as it is: tenancy, roles,
invitations, and the paths, `/<slug>/...`.

- **Making a workspace** (`POST /workspaces`) is refused, 403, once the install has one. No transaction sees every
  workspace, so the install keeps its own count, `tenants.workspace_tally`: a row for each workspace made (+1) and
  deleted (-1), added by a trigger on `tenants.workspaces` in every mode, so an install that turns the mode on later
  counts what it already has. Install-wide, as `held_slugs` is, and holding nothing of a tenant's. In single mode,
  making one takes an advisory lock on the count first, so two people at once take turns and only the first makes it.
- **Signing up is by invitation** once there's a workspace. A code makes an account only where tenants says one may
  be (`/sign-up-checks`, internal, through its client's `SignUpOpen`): while there's no workspace yet, or for
  an address with an invitation that still works, in any workspace. Tenants reads the invitations as that address
  would (`app.user_emails`, under the invitations' policy), so the question sees nothing else of anyone's. Identity
  asks for every code it's given, right or wrong, account or not, so how long an answer takes says nothing; a right
  code for an address it may not make an account for is 403, and makes nothing. Asking for a code
  (`POST /sign-ups`, `POST /sign-in-codes`) answers as ever, since a different answer would say an address has no
  account.
- **The app** shows one workspace: the switcher is its name and your role, the way to it; Settings › Workspaces and
  every link to it or to making another are gone; `/settings/workspaces` is a 404; and `/new` is for the first person
  alone, sending anyone with the workspace to it (`web/app/lib/workspace-mode.ts`). Home and signing in go straight
  to the workspace, never to choosing one, and `/workspaces` sends you there too.
- **The site** has no pages: every one goes to the app's home (307), but while it's coming soon, when its coming-soon
  page stays.

## Maximum token lifetime

An organization policy, as requiring single sign-on is: how long a token may be made to work and still reach the
workspace. Its owners set it, in whole days from 1 to 366, or lift it; a workspace starts with none
(`tenants.workspaces.max_token_lifetime`, an interval of whole days, null for none; `max_token_lifetime_days` on the
workspace, `PATCH /workspaces/{workspaceId}`). Changing it writes `workspace.token_lifetime_changed` to the workspace's
log.

- **What it holds.** Every token acting in the workspace: its own access tokens (`hbw_`), and its members' personal
  access tokens (`hbp_`) and apps' grants (`hba_`). A session isn't a token, and is never held to it.
- **The rule.** A token keeps to it when it was made to stop working at most that many days after it was made
  (`auth.Principal.WithinLifetime`, against the credential's creation and expiry times, which `auth.Principal`
  carries). One that never expires never keeps to one. An app's access token works an hour and is refreshed, so what's
  held to the policy is its line's age: made is when its family began, the code exchange when the person last
  authorized the app, and once its refreshed tokens reach past the policy the person authorizes it again.
- **Refused there, and only there.** The edge checks it with the membership (`auth.Membership.MaxTokenLifetime`, from
  tenants; a workspace access token's own principal carries its workspace's), and a token past it is 403 in the
  workspace, the message naming the policy. It works everywhere else its holder reaches. Nothing is revoked: lifting
  or lengthening the policy lets it back in.
- **The forms keep to it.** The workspace's own token form offers only the expirations within it, the policy's own
  length last, and never "No expiration"; a personal access token's form names the person's workspaces a longer one
  won't reach. The settings page is Third-party access › Token lifetime, beside Access tokens.

## Where what comes later fits

None of this is built but verified domains. The model leaves room for each:

| Later                 | Where it fits                                                                                                                                                                                                                            |
| --------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Permissions by team   | Permissions granted to a [team](#teams) add to its members' roles; a membership stays the one thing that lets anyone in.                                                                                                                 |
| Single sign-on        | Designed in [Verified domains and single sign-on](single-sign-on.md#single-sign-on): identity proves the person, tenants keeps the workspace's setting, and the edge asks for a session from that provider before the membership counts. |
| Domain verification   | Built ([verified domains](single-sign-on.md#verified-domains)): addresses at a verified domain are invited without the 5-a-day limit. Joining without an invitation, and requiring single sign-on of them, come later.                   |
| Billing managers      | A role with one permission, billing, and none of the members' rights to read the workspace's data: the first role defined by permissions alone.                                                                                          |
| Outside collaborators | Someone with access to some of a workspace's records without being a member: a grant on the records an app owns, never a membership, so the edge's rule stays "members only" for the workspace itself.                                   |
| Audit log access      | Anyone given its permission reads the workspace's [security log](#the-security-log), which its owners alone read now.                                                                                                                    |
| Custom and app roles  | [Roles](#roles): permissions are already what's asked for.                                                                                                                                                                               |

## The API

Under `/workspaces/{workspaceId}`, so the edge has found the caller's membership before any of them runs. Each is a
Huma operation with a summary, a description and examples.

| Operation                                                            | Security                     | Who                                     | MCP tool, later |
| -------------------------------------------------------------------- | ---------------------------- | --------------------------------------- | --------------- |
| `GET /workspaces/{workspaceId}/members`                              | `members:read`               | Any member; its token                   | Yes             |
| `PATCH /workspaces/{workspaceId}/members/{memberId}`                 | `members:write`              | Owners, admins; its token               | No              |
| `DELETE /workspaces/{workspaceId}/members/{memberId}`                | `members:write`              | Owners, admins; oneself; its token      | No              |
| `GET /workspaces/{workspaceId}/invitations`                          | `invitations:read`           | Owners, admins; its token               | Yes             |
| `POST /workspaces/{workspaceId}/invitations`                         | `invitations:write`          | Owners, admins                          | No              |
| `POST /workspaces/{workspaceId}/invitations/{invitationId}/sends`    | `invitations:write`          | Owners, admins                          | No              |
| `DELETE /workspaces/{workspaceId}/invitations/{invitationId}`        | `invitations:write`          | Owners, admins                          | No              |
| `GET /workspaces/{workspaceId}/teams`                                | `teams:read`                 | Any member                              | Yes             |
| `POST /workspaces/{workspaceId}/teams`                               | `teams:write`                | Owners, admins                          | No              |
| `GET /workspaces/{workspaceId}/teams/{teamId}`                       | `teams:read`                 | Any member                              | Yes             |
| `PATCH /workspaces/{workspaceId}/teams/{teamId}`                     | `teams:write`                | Owners, admins; maintainers             | No              |
| `DELETE /workspaces/{workspaceId}/teams/{teamId}`                    | `teams:write`                | Owners, admins                          | No              |
| `GET /workspaces/{workspaceId}/teams/{teamId}/members`               | `teams:read`                 | Any member                              | Yes             |
| `POST /workspaces/{workspaceId}/teams/{teamId}/members`              | `teams:write`                | Owners, admins; maintainers             | No              |
| `PATCH /workspaces/{workspaceId}/teams/{teamId}/members/{memberId}`  | `teams:write`                | Owners, admins; maintainers             | No              |
| `DELETE /workspaces/{workspaceId}/teams/{teamId}/members/{memberId}` | `teams:write`                | Owners, admins; maintainers; oneself    | No              |
| `GET /workspaces/{workspaceId}/domains`                              | session only                 | Owners, admins                          | No              |
| `POST /workspaces/{workspaceId}/domains`, `.../verifications`        | session only                 | Owners                                  | No              |
| `DELETE /workspaces/{workspaceId}/domains/{domainId}`                | session only                 | Owners                                  | No              |
| `PATCH /workspaces/{workspaceId}`                                    | session only                 | Owners, admins (slug, lifetime: owners) | No              |
| `DELETE /workspaces/{workspaceId}`                                   | session only, recent sign-in | Owners                                  | No              |
| `GET /workspaces/{workspaceId}/security-events`                      | `security-events:read`       | Owners                                  | Yes             |
| `GET /workspaces/{workspaceId}/access-tokens`                        | session only                 | Owners, admins                          | No              |
| `POST /workspaces/{workspaceId}/access-tokens`                       | session only, recent sign-in | Owners, admins                          | No              |
| `GET /workspaces/{workspaceId}/access-tokens/{accessTokenId}`        | session only                 | Owners, admins                          | No              |
| `DELETE /workspaces/{workspaceId}/access-tokens/{accessTokenId}`     | session only                 | Owners, admins                          | No              |

"Its token" is the workspace's own [access token](#access-tokens), holding the scope: those operations declare
`auth.Workspace`, and every other is 403 to it.

And the invited person's, outside any workspace, since they aren't in it yet:

| Operation                                      | Security     | Does                                                                      |
| ---------------------------------------------- | ------------ | ------------------------------------------------------------------------- |
| `GET /invitations`                             | session only | The caller's pending invitations, to their account or a verified address. |
| `GET /invitations/{invitationId}`              | session only | One of them: the workspace, who invited them, the role, when it expires.  |
| `POST /invitations/{invitationId}/acceptances` | session only | Accepts: the caller becomes a member, with the invitation's role.         |
| `DELETE /invitations/{invitationId}`           | session only | Declines it.                                                              |

**Scopes.** `members:read`, `members:write`, `invitations:read`, `invitations:write`, `teams:read`, `teams:write` and
`security-events:read` are workspace-level
(`<resource>:<action>`, the resource as its collection is named in the path), so an app's token holding one reaches
only the workspaces its grant does. A person's own invitations and a workspace's settings take a session alone: an
app shouldn't join workspaces, rename them or delete them as someone, whatever it was granted. A member without the
role for an operation gets 403 in their own workspace, which they know exists; anyone else, 404.

**MCP tools.** The reads (members, invitations, teams) become tools first. The writes wait: an agent sending email to
strangers, or removing people, is the kind of power a workspace should approve per app, which arrives with
[admin approval](apps.md#decided-and-when-to-revisit). Session-only operations never become tools.

**Retries.** Every POST takes an `Idempotency-Key`: a retried invitation or resend isn't sent twice, and a retried
team or addition to one isn't made twice.

## The security log

Each change writes the workspace's log ([the security log](apps.md#the-security-log), `internal/securitylog`) in the
change's own transaction, so the change and its entries are written together, or none of them:

| Action                                                                   | Written when                                                                                                                   | Log                                   |
| ------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------- |
| `workspace.invitation.created`, `.sent`, `.revoked`                      | An invitation is sent, resent or revoked.                                                                                      | The workspace's                       |
| `workspace.invitation.accepted`, `.declined`                             | The invited person answers.                                                                                                    | The workspace's; the person's         |
| `workspace.member.added`                                                 | Someone joins, by accepting an invitation or at a verified domain.                                                             | The workspace's                       |
| `workspace.member.joined`                                                | Someone joins at a verified domain, without an invitation ([joining](single-sign-on.md#joining-at-a-verified-domain)).         | The workspace's; the person's         |
| `workspace.member.role_changed`, `.removed`, `.left`                     | A role changes; someone is removed or leaves.                                                                                  | The workspace's; the member's         |
| `workspace.ownership.granted`                                            | Someone is made an owner: transferring ownership's first step.                                                                 | The workspace's; the new owner's      |
| `workspace.renamed`, `workspace.slug_changed`                            | Settings change.                                                                                                               | The workspace's                       |
| `workspace.token_lifetime_changed`                                       | An owner sets, changes or lifts its maximum token lifetime.                                                                    | The workspace's                       |
| `workspace.domain.added`, `.verified`, `.removed`                        | An owner adds, verifies or removes a domain.                                                                                   | The workspace's                       |
| `workspace.domain.check_failed`, `.unverified`                           | A check doesn't find a verified domain's record; it stops being verified ([checking again](single-sign-on.md#checking-again)). | The workspace's                       |
| `workspace.domain.joining_enabled`, `.joining_disabled`                  | An owner lets people at a verified domain join on their own, or stops it.                                                      | The workspace's                       |
| `workspace.deleted`                                                      | An owner deletes it. Its log outlives it, but no one can read it.                                                              | The workspace's; the deleting owner's |
| `workspace.team.created`, `.renamed`, `.deleted`                         | A team is made, its name or address changes, or it's deleted.                                                                  | The workspace's                       |
| `workspace.team.member_added`, `.member_removed`, `.member_role_changed` | Someone is added to a team, taken out of it or leaves it, or their role in it changes.                                         | The workspace's                       |
| `workspace.access_token.created`, `.revoked`                             | An owner or admin makes or revokes an access token.                                                                            | The workspace's                       |

Each entry holds who acted, the IDs of what they acted on, and any details that say what changed: never an address or
a name. Who acted is a person
(`actor_user_id`), or, when the workspace's own access token did it, that token (`actor_workspace_access_token_id`),
with no person; tenants names it for the log's readers (`POST /access-token-names`, through its client). When a
workflow did it, it's the workflow, its run and its owner (`actor_workflow_id`, `actor_workflow_run_id`,
`actor_workflow_owner_id`), no person as who acted, and the owner named beside it. Someone
leaving or being removed also takes the workspace from their app grants for good ([only their workspaces](apps.md#consent)), which
apps logs as `oauth.authorization.workspace_removed`.

The workspace's owners read its log (`GET /workspaces/{workspaceId}/security-events`), newest first and filtered by
action and time, with who acted and the members it was done to named; admins and members are 403, since what it shows
includes what was done to owners. Each person reads their own (`GET /users/me/security-events`). How both are read:
[the security log](apps.md#the-security-log).

## The app's surface

A workspace's people are its own pages, in its sidebar and header, beside its other places: who's in a workspace is
something its members work with, not something they configure.

| Page        | Path                          | Who            | Shows                                                                                                                                                                              |
| ----------- | ----------------------------- | -------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Members     | `/<slug>/members`             | Any member     | Members with role and joined date; changing roles, removing.                                                                                                                       |
| Invitations | `/<slug>/members/invitations` | Owners, admins | Pending invitations; inviting, resending, revoking. Others are told who to ask.                                                                                                    |
| Teams       | `/<slug>/teams`               | Any member     | Every team, by name, with a filter; making one, for owners and admins.                                                                                                             |
| A team      | `/<slug>/teams/<team>`        | Any member     | Who's in it, with their role in it; adding, changing, removing and leaving; its name, address and description; deleting it, for owners and admins. Others are told who changes it. |

`/<slug>/settings/members` and `/<slug>/settings/invitations` redirect to them, permanently, with anything under
them and the query kept (`movedFromSettings`, in `web/app/lib/workspaces.ts`).

Workspace settings are under `/<slug>/settings`, which lands on General, with a sidebar of their own beside the page,
in place of the workspace's. They hold everything that configures the workspace, grouped as an organization's settings
usually are, and every page's address says where it sits in them: a list, its new, one of its items and that item's own
pages are all under the list's, so the sidebar marks the list however deep the page is
([`web/app/lib/settings-nav.ts`](../../web/app/lib/settings-nav.ts)):

| Group              | Page                    | Path                              | Who            | Shows                                                                                                                                                                                                                                                                                                                                             |
| ------------------ | ----------------------- | --------------------------------- | -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
|                    | General                 | `/<slug>/settings/profile`        | Any member     | The name and slug (editable by those who may), and the danger zone.                                                                                                                                                                                                                                                                               |
| Access             | Billing and plans       | `/<slug>/settings/billing`        | Any member     | Its plan and what it allows; for owners, its card, to add, replace or remove. Only where the install bills ([Billing](billing.md)): elsewhere the group isn't listed, and the page is a 404.                                                                                                                                                      |
| Automation         | Webhooks                | `/<slug>/settings/webhooks`       | Owners, admins | Its webhooks, newest first: where each goes, whether it's on; adding one (`.../new`), and each one's page (`.../<webhookId>`): its settings, secret and deliveries. Others are told who manages them.                                                                                                                                             |
| Security           | Authentication security | `/<slug>/settings/security`       | Owners, admins | How members sign in: single sign-on, what it needs and whether the workspace has a verified domain yet ([single sign-on](single-sign-on.md)). Others are told who sets it up.                                                                                                                                                                     |
| Security           | Verified domains        | `/<slug>/settings/domains`        | Owners, admins | Its domains, verified or with the record to publish ([single sign-on](single-sign-on.md)). Others are told who handles them.                                                                                                                                                                                                                      |
| Security           | Directory sync          | `/<slug>/settings/directory-sync` | Owners, admins | Its SCIM endpoint, to copy; what it syncs (members, at its verified domains) and what it doesn't yet (groups, as teams); its tokens, which owners make (shown once) and revoke, with when each was last used; testing it, step by step; and its recent requests ([directory sync](single-sign-on.md#directory-sync)). Others are told who to ask. |
| Third-party access | Authorized apps         | `/<slug>/settings/installations`  | Owners, admins | The apps reaching the workspace, a section each kind: those members authorized ([apps](apps.md#settings-and-admin-surfaces)), to remove from it. Others are told who to ask.                                                                                                                                                                      |
| Third-party access | Installed apps          | `/<slug>/settings/installed-apps` | Any member     | The apps installed on the workspace, and what's waiting for an owner or admin ([apps](apps.md#settings-and-admin-surfaces)); owners and admins answer, suspend and uninstall.                                                                                                                                                                     |
| Third-party access | Access tokens           | `/<slug>/settings/access-tokens`  | Owners, admins | The workspace's tokens, with who made each, its scopes, when last used and when it expires; making one (`.../new`: name, scopes, expiry within the workspace's maximum token lifetime, the token shown once) and revoking one (`.../<accessTokenId>`). Others are told who to ask.                                                                |
| Third-party access | Token lifetime          | `/<slug>/settings/token-lifetime` | Any member     | The workspace's [maximum token lifetime](#maximum-token-lifetime): set, changed or lifted by its owners; others read it.                                                                                                                                                                                                                          |
| Third-party access | Agents and MCP          | `/<slug>/settings/agents`         | Any member     | The MCP server's address, to copy, and how to connect a client to it, by OAuth; for owners and admins, the agents members connected to the workspace, by app, with who, scopes and when last used, to remove from it ([apps](apps.md#settings-and-admin-surfaces)). Others are told who to ask.                                                   |
| Archive            | Security log            | `/<slug>/settings/security-log`   | Owners         | Who did what, newest first, filtered by action and days; exporting it as JSON or CSV (`.../security-log/export`). Others are told who can.                                                                                                                                                                                                        |
| Developer settings | Apps                    | `/<slug>/settings/apps`           | Owners, admins | The apps the workspace has registered, each with its own page (`.../<appId>`): its versions, client and secrets; registering one (`.../new`) ([apps](apps.md#registered-apps)). Others are told who to ask.                                                                                                                                       |

The danger zone holds transferring ownership, leaving, and deleting, which asks for the slug typed out and, if the
session is older than 10 minutes, for the person to confirm it's them, the way personal access tokens do.

The accept page is `/invitations/{invitationId}`, outside any workspace.

**Where you land** once signed in, and at home (`/`), depends on how many workspaces you're in (`landing`, in
`web/app/lib/session.ts`): in none, making one (`/new`); in one, that workspace; in several, **choosing one**
(`/workspaces`), never whichever happens to come first. A sign-in that was sent from a page (its return path) goes
back to that page instead. Choosing a workspace is a page of its own in the same focused frame as making one: each
workspace you're in is a link into it, with its address and your role there, the one you were last in (the
`last_workspace` cookie) first and marked Last opened, and making another under them. With fewer than two there's
nothing to choose, so it goes where home would. Your settings' way back goes there too when there's no workspace
you were last in.
`workspaces` is a reserved slug, so no workspace can take the address.

**Making a workspace** is one page, `/new`, outside every sidebar: one task, start to finish. Its frame holds only the
wordmark, the way out (back to the workspace you came from, or to Your workspaces) and your account menu, with the
install's fine print at the foot. The form is the name, the address under it, and, only where the install bills its
workspaces, the plan, as cards to choose between; one you can't choose (Free, when you own a Free workspace already)
is shown, disabled, saying why. `?plan=free` or `?plan=pay-as-you-go` chooses one to start, where it's open to you.
Free, or no plan, makes the workspace and lands in it. Pay as you go makes it, then goes to the payment provider's
hosted page to add a card; back in the workspace, a notice says the card is being confirmed, and that the workspace
starts once it is. Until then it has just enough to add a card: its owner alone, and nothing metered. Your first
workspace is welcomed as the step after signing up, and an invitation waiting
for you is under the form.

While a workspace waits for its card (Pay as you go, pending), every page of it says so over the page: add a card to
start, with the way to Billing for its owners. Inviting someone to it is refused, saying the same.

A workspace's own sidebar lists the core's places, the same in every workspace before any app is installed
(`web/app/app/[workspace]/nav.ts`): Overview and Marketplace, where its apps are found and installed;
People (Members, Invitations, Teams); and, at its foot, Settings. What's built links to its page; what isn't is listed
with Soon, not a link, and read as "coming soon", in the sidebar and in its settings alike. An installed app adds its own group,
in its own words, between the first group and People.

Every page of a workspace, its settings' included, has Search in its header, opening the
[command palette](assistant.md#the-command-palette): the pages here that the person may open, by the Who column above
and the sidebar's own rule for Billing and plans, their recent ones, the workspace's apps and teams, and Ask.

**Settings drill in from the sidebar.** Following Settings, the sidebar's top and pages slide a little to the start and
fade, as the settings' come in from the end, its foot (the resources, the collapse button) and your account in the header staying as they
was; the way back at the settings' top (Settings, over the workspace's name) does the reverse
([`web/app/app/_shell/sidebar-swap.tsx`](../../web/app/app/_shell/sidebar-swap.tsx)). It's driven by the address, so a
link, back and forward and a reload each land on the side they should. Both sides stay drawn, one over the other: the
one shown holds its place, so nothing moves around it, and the other is inert, out of reach of a keyboard, a pointer
and a screen reader, so only one nav is there at a time, named for what it lists (Workspace, or Workspace settings).
Someone who went in or out from the sidebar lands in the side now shown, on the page they're on or the Settings link
they went in by. On a phone, going in or out keeps the sheet open, the other side's pages coming in it. Asked for less
motion, it swaps at once. Your own settings, a frame of their own, come in from the end the same way when you arrive
from a workspace, and the workspace's pages from the start when you go back.

**A workspace and a person's own settings never mix.** The workspace's sidebar and its settings' link only to pages
under the workspace's address: never to a person's own settings (`/settings`, which lands on their profile: their
emails, security, sessions, apps, personal access tokens), which belong to them across every workspace, not to one. Nor do a
person's settings hold anything of a workspace's. The account menu, on every page, is the way from one to the other.
A sidebar entry can only name a workspace page (`NavDestination`, in `web/app/lib/nav.ts`), and the
a11y suite checks every link in both workspace navs stays in the workspace, and every link in your settings' stays in
yours.
