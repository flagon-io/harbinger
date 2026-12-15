---
title: Permissions
description: >-
  Who may do what in a workspace: the permissions each service declares, the roles and teams that grant them, the
  object, record and field levels, and how the edge, the services and Postgres check them, for people, apps and agents.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-15
---

This is a design, built as far as its [delivery plan](#delivery-plan) says: the catalog and every operation's
permission are built, checked as the API starts, and the edge enforces them, for the built-in roles and a workspace's
own. It's the third of
[the foundation's designs](open-work.md#the-foundations-designs), and it follows
[how fine permissions go](../product/universal-capabilities.md#how-fine-permissions-go), the product's decision, and
[roles and permissions](../product/universal-capabilities.md#roles-and-permissions). Every rule in
[AGENTS.md](../../AGENTS.md) applies; tenancy above all. A workspace is still Postgres's hard boundary, and nothing
here loosens it: permissions decide what a member may do inside the one workspace the edge has already made the
tenant.

It builds on [objects and fields](objects-and-fields.md) (an object's key, a field's key and its
`restricted` flag) and on [the event spine](events.md), which carries every change to who may do what.

## The decisions

1. **A service declares its permissions; nothing infers them.** Each permission is a name, a description, the scope
   that bounds it for tokens, and what the built-in roles hold, declared in the service's client package beside its
   events, and registered at start ([declaring permissions](#declaring-permissions)). An app's are namespaced by its
   key. The process won't start with one declared twice or naming an unknown scope.
2. **Roles and teams only grant.** A member holds their role's permissions and those of every team they're in, and of
   those teams' parents. Nothing denies: a permission is held or it isn't, so there's never a conflict to resolve
   ([who holds what](#who-holds-what)).
3. **Four levels, each checked where it can't be skipped.** An object's actions and an app's own actions at the edge,
   before the operation runs; the record level in Postgres, as a second policy beside the tenant's; the field level in
   the owner's projection, through `internal/fields`, and in search, exports, filters and events alike
   ([the levels](#the-levels)).
4. **One answer per request.** Tenants compiles what a membership may do; the edge asks for it once, with the
   membership, and carries it in the request's context to the service, in process or split
   ([one answer per request](#one-answer-per-request)).
5. **The record level is a restrictive policy that reads the transaction's settings.** `database.InTenant` sets the
   caller's user, teams and reach with `set_config(..., true)` beside `app.tenant_id`, so it holds behind a
   transaction-mode pooler and ends with the transaction. A query that forgets them errors: it fails closed, as tenancy
   does ([the record level](#the-record-level)).
6. **Every credential is bounded twice.** A token's scopes bound what it may ask; the principal's permissions bound what
   it may do; both must allow it. An agent is never more than the person or installation it acts for
   ([tokens, apps and agents](#tokens-apps-and-agents)).
7. **Roles are configuration, versioned.** A custom role is a definition, immutable once published, exported and
   imported with the rest of a workspace's configuration
   ([configuration is versioned data](../product/universal-capabilities.md#configuration-is-versioned-data)).
8. **The hooks for what comes later are kept now:** conflicting permissions declared, for segregation of duties; a
   grant's scope, for roles scoped to part of the organization; nothing that assumes a grant covers the whole
   workspace ([what's kept for later](#whats-kept-for-later)).

What they cost: every query on an object with the record level turned on carries a second policy; every service's
transaction sets a few more settings; and a change to a role reaches a request up to the edge's cache later (15
seconds at most, [the cache](#the-cache)).

## Declaring permissions

A permission is `<resource>:<action>`, the same shape as a scope, so a person reads one vocabulary on a role, a
token, a consent screen and a log line ([one vocabulary](apps.md#one-vocabulary)). The resource is an object's key
(`crm.deal`, `custom.project`, [objects](objects-and-fields.md#objects)), already namespaced by its app, or a platform resource (`members`, `teams`); the action
is a verb.

```go
package access

type Permission struct {
    Name        string // "crm.deal:approve-discount"
    Description string // for a person choosing a role's permissions
    Scope       string // the scope a token needs for it: "crm.deals:write"
    Object      string // the object it acts on, when it's an object's: "crm.deal"; empty otherwise
    Action      Action // read, create, edit, delete, export, assign, share, or Custom
    Members     Reach  // what the built-in member role holds: None, Own, Team or All
    Admins      Reach  // what the built-in admin role holds; owners hold everything
    Conflicts   []string // permissions it shouldn't be held with (segregation of duties)
}

// Register adds a service's permissions to the catalog at start.
func Register(ps ...Permission)
```

Each service declares its own in its client package (`services/tenants/client/permissions.go`), as it declares its
events, and registers them as the package loads (`func init() { access.Register(Permissions()...) }`), so a service's
own tests hold the same catalog the API does. Start refuses a name declared twice, a malformed name, a scope not in
the catalog, a reach other than all or none on a permission with no object, and a conflict naming an unknown
permission. Still to come: refusing a name outside its declarer's namespace, and an object's permission for an
object the service doesn't register, once every service registers its objects.

The names follow one pattern: an object's actions are `<app>.<object>:<action>` (`invoicing.invoice:read`,
`routing.route_plan:apply`); a resource that isn't an object's, `<resource>:<action>` (`webhooks:manage`,
`invitations:see`), with `see` for reading what only some may see and `manage` for changing it. A permission's scope is
the one its operations' tokens need, so a read and a write of one thing are two permissions.

- **An object gets its actions for free.** Registering an object in `objects` declares its five standard
  permissions: `<object>:read`, `:create`, `:edit`, `:delete` and `:export`, and, for an object with
  [the record level](#the-record-level), `:assign` and `:share`. `read` and `export` are bounded by the object's read
  scope (an export is a read, in bulk), the rest by its write scope: an app's own objects' scopes are the app's
  (`crm.deals:read`), and custom and configured objects' are `records:read` and `records:write`. A custom object gets
  them when it's made, with its key.
- **An app declares its own actions** beside them: `crm.deal:approve-discount`, `billing.bill:approve`. A coded
  app declares them in its client package; an installable or configured app in its manifest's `permissions` section,
  checked the same way when a version is published, and listed on its install screen.
- **The platform's own** are today's in `services/tenants/permissions.go` (`members:manage`, `owners:manage`,
  `workspace:rename`, `workspace:administer`, `domains:see`, `domains:manage`, `teams:manage`,
  `access-tokens:manage`, `apps:manage`), moved into tenants' client package as declarations, plus
  `roles:manage` and `security-log:read`.
- **An operation names the permission it needs**, as it names its scopes: `httpapi.Permission("crm.deal:edit")`.
  Its Security is then the permission's scope, so the two can't disagree. Every operation under a workspace names one
  or says `httpapi.AnyMember()`, and the house rules refuse one that does neither, as they refuse an operation without
  a description. The OpenAPI document lists each operation's permission (`x-permission`), and the reference shows it.

`GET /permissions` serves the core's catalog; `GET /workspaces/{workspaceId}/permissions` adds the permissions of the
apps installed and on there, each naming its app (`app`), so the role editor shows what can be granted there. Still to
come: a custom object's standard actions and its restricted fields' permissions, which live in objects and would cost
the listing a call to it.

An installable app's manifest declares its permissions in `permissions`: each a name under the app's own slug
(`<slug>:<action>` or `<slug>.<resource>:<action>`), a description, the scope that bounds it, one of the app's
installation scopes, and whether the built-in admin and member roles hold it (`admins`, `members`; owners hold all).
Publishing a version refuses a name that's malformed, outside the app's slug, or in the core's catalog, a duplicate, a
scope the installation doesn't hold, and more than 50 (`access.CheckAppPermission`). They're registered per
workspace, not at start: where the app is installed and on, roles and teams may grant them, a member's access holds
them, and its installation's token holds those whose scope it holds; anywhere else, granting one is 422 as for any
unknown name. Uninstalled, they're gone from the listing, and a grant of one left on a role no longer compiles into
anyone's access.

## Who holds what

### Roles

A membership has one role. The three built-in roles stay, and a workspace adds its own.

| Role              | What it holds                                                                                                                                                                                                            |
| ----------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Owner             | Every permission, at every reach. Fixed.                                                                                                                                                                                 |
| Admin             | Each permission's `Admins` reach, which is `All` unless its declaration says otherwise (today: all but `owners:manage`, `workspace:administer` and `domains:manage`, as [the table](workspaces.md#roles) has it). Fixed. |
| Member            | Each permission's `Members` reach. For an object's standard actions, unless it declares otherwise: read, create and edit `All`, delete `Own`, export `None`. Fixed.                                                      |
| A workspace's own | What its owners or anyone with `roles:manage` grant it, permission by permission, each with its reach; nothing else. Starts as a copy of a built-in role, or empty.                                                      |

- **A custom role is a definition**: a key (fixed once made, as a field's is), a name and a description, and versions,
  each immutable once published. Members get the published version; editing makes a draft, and publishing it changes
  what every member with the role may do, on their next request. Exported and imported with the workspace's other
  definitions, so a bundle can bring roles with it.
- **Keys don't collide with the built-in roles'**: `owner`, `admin` and `member` are reserved, as are `billing` and
  `guest`, kept for built-in roles to come (a billing manager, [where what comes later fits](workspaces.md#where-what-comes-later-fits)).
- **A membership's `role` names a role key**, built-in or custom. The guarantees stay: there's always an owner, and
  nobody acts above their role, now read as "nobody grants what they don't hold": a member with `roles:manage` can't
  grant `owners:manage`, nor give anyone a role holding a permission or a reach they don't hold themselves.
- **Deleting a role** that members hold is refused (422, naming how many) until they're moved to another.
- **`can` asks the compiled set,** not a role: `can(role, p)` becomes `access.Can(ctx, p)`, and every check in
  tenants keeps its shape.

### Teams

A team grants too. Its owners and admins, or anyone with `teams:manage`, give it **grants**: permissions, each with
its reach, the same as a role's. A member holds the union of their role's grants and those of every team they're in.
A team's maintainers manage who's in it, never what it grants, since that would let them grant what they don't hold.

**Teams within teams.** A team may have a parent (`tenants.teams.parent_id`, nullable), and:

- **Grants flow down.** A parent team's grants reach the members of its teams, and theirs, to any depth: a grant to
  Sales reaches everyone in Sales East and Sales West.
- **Records flow up.** A record owned by a team is reached at team level by members of that team and of every team
  above it: Sales sees what Sales East owns, and Sales East doesn't see Sales West's. That's how a manager sees their
  reports' records ([the hard question](../product/universal-capabilities.md#roles-and-permissions)), without a role
  per manager.
- **No cycles, and not too deep.** A closure table keeps every ancestor of every team
  (`tenants.team_ancestors (tenant_id, team_id, ancestor_id, depth)`), written in the same transaction as the parent
  changes, under the workspace's lock. A parent that's the team or one of its descendants is 422; so is a depth past 8.
  Deleting a team gives its children its parent.
- **Nobody grants through a team what they don't hold.** Setting a team's grants asks that the caller holds what it
  would grant and what it grants now; putting a team in another, that they hold what the new parent and the teams
  above it grant, which the moved team's members would hold.
- **Membership is still the door.** A team holds only the workspace's members, as now, so nothing granted through a
  team reaches anyone outside the workspace.

### What a membership compiles to

Tenants keeps, per role version and per team, its grants; and answers, per membership, the compiled set:

```go
type Access struct {
    User    uuid.UUID
    Teams   []uuid.UUID           // the teams whose records they reach at team level: theirs and those below them
    Grants  map[string]Reach       // every permission held, at the widest reach any grant gives it
    Fields  FieldLevel             // the restricted fields held beyond those granted by name
    Version int64                  // the workspace's access version, for the cache
}
```

The widest reach wins: a role's `Own` and a team's `All` on `crm.deal:read` is `All`. A permission without an object
has reach `All` or nothing, and so has a restricted field's ([the field level](#the-field-level)), which a role or a
team grants by name in `Grants`. `Fields` is the built-in roles': `AllFields` for an owner, `AdminFields` for an admin
(every restricted field not kept for owners), `NoFields` for a member and for a workspace's own role.

## The levels

### Object and action

An operation's permission is checked at the edge once the workspace is known, against the compiled set: missing is
403, since the member knows the workspace exists ([errForbidden](../../services/tenants/permissions.go)), saying which
permission it needs. An app's own actions (`crm.deal:approve-discount`) are checked the same way, by the operation that
performs them. Code that decides something finer asks `access.Can(ctx, "crm.deal:approve-discount")`, which reads
the same set.

### The record level

An object turns the record level on when its service registers it (`access.ProtectRecords`, naming its table), and
its table then has:

- `owner_id uuid`, a member, and `team_id uuid`, a team, either null;
- a restrictive policy for each of `SELECT`, `INSERT`, `UPDATE` and `DELETE`, beside the tenant's permissive one, so
  both must pass;
- shares, in the service's own `<schema>.record_shares`: a record shared with a person or a team, to read or to edit.

What a transaction may reach is set by `database.InTenant` from the request's access, in the same statement as the
tenant:

| Setting         | What                                                                                                          |
| --------------- | ------------------------------------------------------------------------------------------------------------- |
| `app.member_id` | The member, or empty for a principal with no person                                                           |
| `app.team_ids`  | Their teams and those below them, as a Postgres array                                                         |
| `app.reach`     | Per action, the service's objects at each reach: `{"read": {"all": [...], "team": [...], "own": [...]}, ...}` |

`app.member_id` is its own setting, apart from `database.AsUser`'s `app.user_id`, so a policy that lets a person see
their own rows across workspaces never widens inside one. Each is set with `set_config(name, value, true)`, in the
same statement as `app.tenant_id`, local to the transaction, so it never stays on a pooled connection
for the next caller and needs no session: the same reasoning as `app.tenant_id`
([behind a transaction-mode pooler](events.md#behind-a-transaction-mode-pooler)). Only protected objects go in
`app.reach`, and only the actions the policies ask about (read, edit, delete and assign), so it stays small however
many objects a workspace has: a service whose tables hold copies of other objects' records (search, and
[a record's life](records-life.md#who-may-see-it)'s `activity`, `tasks` and `files`) reads the same setting.

Each service's schema gets, from a migration source `internal/recordaccess` provides (`recordaccess.Migrations`, a
component, as `internal/jobs` provides its queue), functions that read those settings and error when `app.reach` isn't
set, so a transaction begun without the request's access fails closed, and a procedure that protects a table:

```sql
-- In a service's migration, once its table exists:
CALL crm.protect_records('crm.deals', 'crm.deal');

-- which makes, for SELECT (and the same for UPDATE and DELETE with their actions):
CREATE POLICY record_read ON crm.deals AS RESTRICTIVE FOR SELECT USING (
  (SELECT crm.is_system())
  OR 'crm.deal' = ANY ((SELECT crm.objects_at('read', 'all'))::text[])
  OR (owner_id = (SELECT crm.current_member_id())
      AND 'crm.deal' = ANY ((SELECT crm.objects_at('read', 'own'))::text[]))
  OR (team_id = ANY ((SELECT crm.current_team_ids())::uuid[])
      AND 'crm.deal' = ANY ((SELECT crm.objects_at('read', 'team'))::text[]))
  OR EXISTS (
    SELECT 1 FROM crm.record_shares s
    WHERE s.tenant_id = deals.tenant_id AND s.object = 'crm.deal' AND s.record_id = deals.id
      AND s.access = ANY ('{read,edit}'::text[])
      AND (s.user_id = (SELECT crm.current_member_id()) OR s.team_id = ANY ((SELECT crm.current_team_ids())::uuid[]))
  )
);
```

- **Each setting is read once a statement.** The functions are `STABLE`, and each call is wrapped in a scalar
  subquery, so Postgres evaluates it once, as an init plan, rather than once a row. The subquery is cast to its array
  type (`::text[]`): without the cast, `x = ANY ((SELECT ...))` is a comparison with the subquery's rows, not with the
  array's elements. `objects_at(action, 'own')` answers the objects at own reach or wider, so a team's reach includes
  the caller's own records.
- **The generic table works the same.** Custom objects' records share one table in `records`, its object key a
  column; the policy compares that column rather than a constant, `object_key = ANY (...)`, which is why `app.reach`
  lists objects rather than naming one.
- **Writes stay in reach.** `UPDATE`'s new row is checked against edit's reach too, so a member who edits their own
  records can't hand one to someone else and keep editing it, unless they hold `<object>:assign`, which the policy's
  `WITH CHECK` also accepts. `INSERT` is checked at the edge (`:create`), and its `WITH CHECK` asks only that the new
  row be in the caller's read reach, so `RETURNING` can't fail after the insert. A share gives read, or read and edit;
  never delete.
- **The work nobody asked for runs as the system.** An event's handler, a job or a sweep reaches every record of its
  workspace with `access.AsSystem(ctx)`, which sets `app.reach` to the system's, every protected object at `All`. It's
  explicit and greppable: internal/service's boundaries test lists the files that call it (a workspace's purge, today),
  and fails on any other.
- **`harbinger migrate` checks it**, as it checks tenancy: a table registered with the record level whose four
  policies are missing stops the migration (`database.UnprotectedRecords`).
- **Indexes**: `(tenant_id, owner_id)` and `(tenant_id, team_id)` on the table; `(tenant_id, object, record_id)` and
  `(tenant_id, user_id)` and `(tenant_id, team_id)` on its shares. A list filtered to "mine" or "my team's" is then an
  index scan the policy agrees with.

**Sharing** is the owning service's operation, made for every object with the record level by `internal/recordaccess`
(`recordaccess.For(pool, object)`: its operations, described once, and their handlers' work): a record's `.../shares`
beside its own path (for `records`', `POST /workspaces/{workspaceId}/objects/{objectId}/records/{recordId}/shares`,
with a person or a team, `read` or `edit`), listed and removed beside it. Listing needs the record readable; sharing
and taking a share back need `<object>:share` and edit's reach on the record, which locking it for update asks the
policy. Sharing with the same person or team again changes what they may do. The `record.shared` and
`record.unshared` events, which search follows, come with search.

**The readable check.** A service that keeps something under another service's record (a comment, a file, a task)
asks the owner whether the caller may read it, and never keeps an answer of its own: `internal/access` gives every
owner an internal operation, made as sharing is, that takes a set of record IDs and answers those the caller may
read, run in the owner's `database.InTenant` with the caller's access, so it's the record level's own answer. Its
callers are listed in [who may see it](records-life.md#who-may-see-it).

An object without the record level is reached at the object level alone: read means every record. Most objects start
there; it's turned on for objects where it's the point (deals in a sales team, visits in the field), since it costs a
policy on every query.

### The field level

A field marked `restricted` in its definition has two permissions of its own, `<object>.<field>:read` and `:edit`
(`crm.deal.cost_price:read`), held by owners and, unless the field is `owners_only`, by admins. A workspace makes
fields as it goes, so these aren't declared at start as an object's actions are: `internal/access` knows them by their
shape (an object's key, a field's key, `read` or `edit`), and a workspace's own role or a team grants them by name, at
all (`access.FieldPermission`). Without the grant, and without an owner's or an admin's role, there's no read.
Everywhere the field goes, the caller's access decides:

| Where                  | Without read                                                                                                                                                                                                    |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| A response             | The field is absent, not null: `internal/fields`' projection drops it from the record and from its schema.                                                                                                      |
| A write                | Setting it without edit is 422 on that field. Leaving it out leaves it as it was.                                                                                                                               |
| A filter or a sort     | 422, as a field that can't be filtered: otherwise its value could be learned one guess at a time.                                                                                                               |
| Search, reports and AI | Never indexed, aggregated or embedded ([search](../product/universal-capabilities.md#global-search)), whoever asks.                                                                                             |
| Exports                | Left out of the file's columns.                                                                                                                                                                                 |
| Public events          | A webhook or installed app without it gets the change as `{"field": …, "redacted": true}`, as [change events](objects-and-fields.md#change-events) carry a sensitive field; the core's followers get the value. |
| History                | Its before and after are shown only to whoever may read it now.                                                                                                                                                 |

Postgres doesn't enforce this one: column privileges belong to a database role, and every request is the same role.
So it's the projection, in one helper every owner uses (`fields.Project(ctx, object, record)`), with
`fields.Visible` for an object's definition and schema, `fields.Readable` for a filter or a sort, and the check
`fields.Store.Write` makes of every write (`fields.Editable`); and a house rule test
(`TestRestrictedFieldsNeverComeBack`) sends each object's operations, read from the API's document, as a member
without its restricted fields, and fails on any that comes back.

- **A field the caller can't read isn't there for them**: a write setting it is 422 as for a key the object doesn't
  have, so a write can't learn it exists; one they read but can't edit is 422 as restricted.
- **A record's name is never restricted**: an object's display field can't be a restricted field
  (`fields.Conform`), since a record's name is shown wherever it's referred to.
- **Nobody grants a field they don't hold**: an owner holds every one, anyone else those granted by name. An admin's
  level doesn't count toward granting, since the field may be kept for owners; nor does it carry into a workflow acting
  within its owner's role (`access.Within`).

## One answer per request

The edge already reads the membership afresh each request, through tenants' client. The membership it gets back now
carries the compiled `Access`, read in the same call: one query in tenants, from the membership's role version's
grants, its teams' grants and the team closure, with the compiled grants of each role version and team cached in
tenants' own tables when they're published.

- **Order at the edge**: who, how much, where (the membership and its access), then what (the operation's scopes and
  its permission). The permission check needs the workspace, so it comes after it.
- **In the context**: `access.FromContext(ctx)`, beside `auth.MembershipFrom`. `database.InTenant` reads it, so a
  service doesn't pass it along by hand.
- **Split**: the service token carries the access as it carries the membership (`servicetoken.Memberships`), so a
  service in its own process checks the same set without asking again.
- **Explained**: `GET /workspaces/{workspaceId}/members/{userId}/access` answers what a member holds and from where
  (their role, which team, through which parent), for owners and anyone with `roles:manage`; the settings page draws
  it.

### The cache

The edge's membership cache ([the event spine's](events.md#delivery-plan)) carries the access with it: 15 seconds at
most, and evicted by tenants' events. Every change that alters what someone may do records one, in its transaction:
`workspace.member.role_changed`, `workspace.role.published`, `workspace.role.deleted`, `workspace.team.grants_changed`,
`workspace.team.parent_changed`, `workspace.team.member_added` and `.member_removed`. An eviction by role or team
evicts every member of the workspace, since that's cheaper to get right than finding who holds the role. A record's
owner, team or shares changing needs no eviction: they're read by the policy from the row.

## Tokens, apps and agents

Every credential is bounded by two things, both of which must allow an operation: its scopes, and the permissions of
whoever it acts as.

| Credential                       | Its permissions                                                                                                                                                                                                                |
| -------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| A session                        | The member's.                                                                                                                                                                                                                  |
| A personal access token (`hbp_`) | The member's, bounded by its scopes.                                                                                                                                                                                           |
| An OAuth token (`hba_`)          | The member's, bounded by the token's scopes and its grant's ([what a token may do](apps.md#what-a-token-may-do)); with an installation, by the installation's too.                                                             |
| A workspace token (`hbw_`)       | The admin role's, bounded by its scopes, never an owner's ([access tokens](workspaces.md#access-tokens)); at `All` reach, since it has no person or team; the record level's `app.user_id` is empty, so `Own` reaches nothing. |
| An installation token (`hbi_`)   | The permissions its scopes cover, each at `All`, never above the admin role (no owner-only permission); and its app's own declared permissions whose scope it holds. No restricted field: its field level is none.             |
| An agent                         | Whatever credential it holds: through MCP, an OAuth token's; in the product's assistant, the person's session, further bounded by the workspace's AI policy (the tools it may call without asking).                            |
| A workflow                       | Its own principal, with the role its publisher gave it, never more than the publisher's own ([who a workflow is](workflows.md#who-a-workflow-is)); at that role's reach, with no person, so `Own` reaches nothing.             |

- **A scope covers permissions; a permission never covers a scope.** `crm.deals:write` lets a token ask for
  create, edit, delete and the app's own write actions; whether it may do each is the person's permissions. A
  restricted field's permissions are bounded by the object's scopes, so a token can't reach a field its person
  couldn't.
- **An agent is in the record's history as itself, for the person.** The actor is the app or installation, with the
  person beside it ([the envelope](events.md#the-envelope)); nothing about its permissions is its own.
- **Retrieval for agents goes through search,** which filters by the same access ([search](../product/universal-capabilities.md#global-search)), so a model is
  never handed a record its person couldn't open.
- **A token's permission check fails the same way as a person's.** A member's token without the permission is 403;
  without the scope, 403 with its `insufficient_scope` challenge. A record outside reach is 404 for both.

## The data model

All in `tenants`, tenant-owned, row-level security forced, `tenant_id` leading every index:

```sql
CREATE TABLE tenants.roles (
  tenant_id uuid NOT NULL, id uuid NOT NULL DEFAULT uuidv7(),
  key text NOT NULL, name text NOT NULL, description text,
  published_version integer,                 -- null until first published
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, id), UNIQUE (tenant_id, key)
);
CREATE TABLE tenants.role_versions (
  tenant_id uuid NOT NULL, role_id uuid NOT NULL, version integer NOT NULL,
  grants jsonb NOT NULL,                     -- [{"permission": "crm.deal:read", "reach": "team", "scope": null}]
  published_at timestamptz, published_by uuid,
  PRIMARY KEY (tenant_id, role_id, version)
);
CREATE TABLE tenants.team_grants (
  tenant_id uuid NOT NULL, team_id uuid NOT NULL,
  permission text NOT NULL, reach text NOT NULL,
  scope jsonb,                               -- always null for now: see what's kept for later
  PRIMARY KEY (tenant_id, team_id, permission)
);
CREATE TABLE tenants.team_ancestors (
  tenant_id uuid NOT NULL, team_id uuid NOT NULL, ancestor_id uuid NOT NULL, depth smallint NOT NULL,
  PRIMARY KEY (tenant_id, team_id, ancestor_id)
);
```

`tenants.memberships.role` keeps naming a built-in role, and gains `role_id` for a custom one: one or the other, by a
check. `tenants.teams` gains `parent_id`. Each service with the record level gets `<schema>.record_shares` from
`internal/access`' migration source, under the same row-level security as its other tables.

## The API

| Operation                                                                                       | Who                                          |
| ----------------------------------------------------------------------------------------------- | -------------------------------------------- |
| `GET /permissions`, `GET /workspaces/{workspaceId}/permissions`                                 | Anyone; any member                           |
| `GET /workspaces/{workspaceId}/roles`, `GET .../roles/{roleKey}`                                | Any member                                   |
| `POST .../roles`, `PATCH .../roles/{roleKey}`, `POST .../roles/{roleKey}/publish`, `DELETE ...` | `roles:manage`                               |
| `PUT /workspaces/{workspaceId}/teams/{teamId}/grants`                                           | `teams:manage` and holding every grant given |
| `PATCH .../teams/{teamId}` with `parent_id`                                                     | `teams:manage` and holding what it grants    |
| `GET /workspaces/{workspaceId}/members/{userId}/access`                                         | `roles:manage`, or the member themselves     |
| `GET`, `POST`, `DELETE` a record's `.../shares`                                                 | `<object>:share`, with edit's reach on it    |

Each change is in the security log (`workspace.role.created`, `.published`, `.deleted`, `workspace.team.grants_changed`,
`record.shared`), and the events above. Making or publishing a role, and changing a team's grants, ask for a recent
sign-in, as making a token does.

## What's kept for later

[Not now, never precluded](../product/core-and-apps.md#not-now-never-precluded) asks for these hooks, and each is in
the model from the first pull request:

- **Segregation of duties.** A permission declares what it conflicts with (`billing.bill:create` with
  `billing.bill:approve`). `access.Conflicts(set)` answers the conflicting pairs a compiled set holds, and the role
  editor and `GET .../members/{userId}/access` show them now, as a warning. In wave 7, a workspace's policy turns the
  warning into a refusal when a role or a team's grants are saved, or a role given, with an exception recorded by
  whoever may approve it.
- **Scoped roles.** Every grant has a `scope`, null today, meaning the whole workspace. A role scoped to part of
  [the organization](../product/universal-capabilities.md#the-organization) or an entity is a grant with a scope, and
  the record policy then compares the record's unit or entity too: a new setting beside `app.team_ids`, not a new
  model.
- **Groups by intersection** ("the managers in one entity") are a team whose members are computed: a team kind, later,
  that grants the same way.
- **Restrictions by field on top of a role** are field permissions with a reach: a restricted field's grant is at
  all today, and the grant's reach is there for it.
- **Outside collaborators and external accounts** are shares and portal roles, never memberships: a share to someone
  who isn't a member is a different principal's, designed with the portal.

## Proof

Every test against real Postgres through the pooler in transaction mode, with two workspaces, as the rest of the suite
runs.

| Test                           | Shows                                                                                                                                                                                        |
| ------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Every operation says no        | Generated from the route list: each workspace operation, called by a member without its permission, is 403; by a token without its scope, 403 with its challenge; by another workspace, 404. |
| The record level               | For own, team and all, and a share to a person and to a team: each list and read returns exactly what's in reach, and a record out of reach is 404, by its ID, through every operation.      |
| Fails closed                   | A transaction in a tenant without the access settings errors on a protected table; `AsSystem` from a request's handler fails the boundaries test.                                            |
| The pooler                     | Two requests with different access on one pooled connection, back to back: neither sees the other's settings.                                                                                |
| Teams within teams             | Grants reach the members of child teams; records reach the members of parent teams; a cycle and a depth past 8 are 422; deleting a team keeps its children under its parent.                 |
| Fields                         | Every object's operations, as a member without a restricted field's read: the field is absent from responses, schemas, exports, search and public events; a filter or sort on it is 422.     |
| Nobody grants above themselves | A member with `roles:manage` can't publish a role, or grant a team, a permission or reach they don't hold; there's always an owner.                                                          |
| Tokens and agents              | Each credential's bounds in [the table](#tokens-apps-and-agents): never more than its scopes, never more than its principal.                                                                 |
| The cache                      | A role's change takes effect within 15 seconds without the event, at once with it.                                                                                                           |
| Cost                           | A list of 50 records over a table of 5 million in one workspace, with the record level on and 50 teams in reach: within 20% of the same list without it, at p95.                             |

## Delivery plan

Each is one pull request, with its tests.

1. `docs(engineering): design permissions`: this page.
2. `feat(access)`: `internal/access`: the catalog and `Register`, `Permission`, `Reach`, `Access` and `Can`,
   conflicts; `httpapi.Permission` and `AnyMember`, and the house rule; every service's permissions declared and every
   workspace operation naming one, and tenants' `can` reading the compiled set of the three built-in roles. No
   behavior changes. Done.
3. `feat(server)`: the edge compiling each request's access from the membership it reads (the built-in role's, until
   custom roles), carrying it in the context (`access.FromContext`), and refusing an operation whose permission it
   doesn't hold: 403 naming the permission (`access.Refusal`). A split service's edge compiles the same set from the
   membership its service token carries, and a role's change takes effect as the membership's does, so there's no
   cache of its own to evict yet. The handlers whose one operation does what two permissions name ask for the second
   with `access.Require`: `create-route-plan` applying at once (`routing.route_plan:apply`), a batch of invoices
   issuing (`invoicing.invoice:issue`, which voiding and writing off already need as the status change's own), and
   `create-record-batch`, each write by its own operation's permission. Done.
4. `feat(tenants)`: custom roles: definitions, versions, publishing, the API, the security log, "nobody grants above
   themselves", and the member's access explained. A membership's `role` is its role's key, built-in or custom, with
   `role_id` naming a custom one; tenants reads the published grants with the membership, `auth.Membership.Grants`
   carries them, the service token too, and `access.Compile` makes the request's access from them. A workflow whose
   owner holds a custom role acts with what its role and theirs both grant (`access.Within`). There's still no
   membership cache, so there's nothing to evict: a version published takes effect on each member's next request.
   Roles' paths name a role by its ID, or a built-in role by its key. Done. Left for later: invitations and directory
   sync give built-in roles alone; roles aren't yet exported and imported with the workspace's definitions;
   and `GET /workspaces/{workspaceId}/permissions` lists installed apps' permissions but not yet custom objects'
   (step 8). Reporting's default
   dashboard is changed with `reports.dashboard:manage-default`, which owners and admins hold.
5. `feat(tenants)`: team grants and teams within teams: `parent_id`, the closure, its checks, and the events. A team's
   grants are set whole (`PUT .../teams/{teamId}/grants`, asking for a recent sign-in) by someone who holds what it
   grants now and what it would; a team is put in another (`PATCH .../teams/{teamId}` with `parent_id`) by someone with
   `teams:manage` who holds what the new parent and the teams above it grant, since the team's members would. The
   closure, `tenants.team_ancestors`, is written beside each move under the workspace's teams lock, and a trigger
   writes each new team's own row; a cycle, and a team more than 8 deep, are 422, and the closure's check refuses the
   depth too. Tenants reads a member's team grants, and the teams they reach (theirs and those in them), with the
   membership: `auth.Membership.TeamGrants` and `Teams` carry them, the service token too, and `access.Compile` widens
   the role's grants by them. A member's access names each grant's team. `workspace.team.grants_changed` and
   `.parent_changed` are in the security log and the events. Done. Left for later: teams are exported and imported
   without their grants and parent.
6. `feat(database)`: the record level: `InTenant` setting the access, `AsSystem`, the migration source with its
   functions, `protect_records` and `record_shares`, share operations, and the `harbinger migrate` check; the example
   service's notes turning it on as the reference. The platform's half is done: `access.ProtectRecords` and
   `Settings`, `InTenant` setting them, `AsSystem` with the boundaries test listing its callers,
   `internal/recordaccess` (its component, its policies, its shares) and `database.UnprotectedRecords` in
   `harbinger migrate`; the example's notes carry their owner and team. Then, a deploy apart since a policy can't run
   beside code that sets no reach, notes call `protect_records`, are registered as protected, and serve their shares
   (`.../notes/{noteId}/shares`, shared and removed with `example.note:share`). A note out of read reach is 404; one
   read but out of reach to change or delete is 403. Done.
7. `feat(fields)`: the field level in `internal/fields`' projection, filters, exports and public events, and its house
   rule test. With objects and fields' first object. Done for what exists: `access.FieldPermission` and the built-in
   roles' `FieldLevel`, a field's `owners_only`, and grants of a field's permission by name; `fields.Project`,
   `Visible`, `Readable` and `Editable`, used by the example's notes and by the records service's custom objects in
   every answer (one, a list, a create's and an update's, the changes feed, a batch's results), by a dated field's
   periods (404 without read, 422 without edit), by the objects service's definitions and schemas, and by filters and
   sorts; a restricted display field refused; and `TestRestrictedFieldsNeverComeBack` over every operation of the
   objects, records and notes. Left for later, each with what it waits on: public events' `{"redacted": true}` with
   the `record.*` events ([objects and fields' step 4](objects-and-fields.md#delivery-plan)); exports' columns with an
   object's export (a workspace's export is its owners', who hold every field); search, reports and AI never indexing
   a restricted field, with search; history's before and after with the change events; field permissions in the
   catalog the role editor reads (`GET .../permissions`); and a configuration revision's definitions, which still
   name a restricted field to any member, though never its value.
8. `feat(apps)`: installation tokens' permissions from their scopes, and apps' declared permissions in the manifest.
   Done: installation tokens (`hbi_`, [installable apps](apps.md#installable-apps)), whose access is
   `access.Installation`: the permissions their scopes cover at `All`, capped at the admin role's as a workspace
   token is, with no restricted field (the design is silent on an installation's field level, so it fails closed); a
   manifest's `permissions`, checked on publishing; `GET /workspaces/{workspaceId}/permissions` with them; and roles,
   team grants and a member's access taking them in the workspaces where their app is installed. Left for later: a
   person's own requests at the edge compile without apps' permissions, since nothing at the edge checks one yet and
   fetching them would cost every request a call to apps (a service checking an app's permission compiles them
   itself); the listing's custom objects' and restricted fields' permissions; an upgrade adding permissions isn't
   asked about as an upgrade adding scopes is; and minting by the app's signed key, which waits for app keys.
9. `feat(app)`: the settings pages: roles and their editor, a team's grants and parent, a member's access. A
   workspace's settings list Roles under Access (`/<slug>/settings/roles`): the built-in roles, shown as they are, and
   the workspace's own, each made from nothing or from another role, its draft edited a permission at a time and saved,
   then published, with a recent sign-in, and deleted once nobody holds it. A team's page says which teams are above
   and in it, and moves it (`parent_id`, the API's 422 on the field); its permissions page sets what it grants, whole,
   with a recent sign-in, and lists the teams above it, whose grants reach its members too. A member's page
   (`/<slug>/members/<memberId>`) lists every permission they hold, at its widest reach, with each grant's source: their
   role, or a team. One editor serves roles and teams: the catalog grouped by object, each permission's reach a select,
   and the API's refusals on the rows they're about. What a page offers is what the caller holds, as their own access
   says (`roles:manage`, `teams:manage`); the API refuses the rest. Done. The editor reads
   `GET /workspaces/{workspaceId}/permissions`, so an installed app's own permissions are granted there too. Left for
   later: a custom object's permissions and restricted fields' can't be granted from it yet (one already granted is
   shown and kept); conflicting permissions aren't warned of; there's no operation for one member, so
   a member's page finds them in the list; and invitations still offer the built-in roles alone.

## Decided, and when to revisit

| Question                            | Decision                                                                                          | Revisit when                                                                                       |
| ----------------------------------- | ------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| Deny rules?                         | None: grants only add.                                                                            | A business needs "everyone but these" that a narrower role can't say.                              |
| Where the record level is enforced? | Postgres, a restrictive policy reading transaction settings.                                      | The policy measurably slows large lists: then shares denormalized onto the row as a readers array. |
| How teams nest?                     | Grants flow down to child teams; team-owned records reach up to parent teams. A closure, depth 8. | A business needs records to reach down, or sideways between siblings.                              |
| The built-in member role's reach?   | Read, create and edit all; delete own; export none, unless an object declares otherwise.          | Workspaces mostly make a custom role to narrow members: then a narrower default.                   |
| What an installed app reaches?      | Its scopes' permissions, at all reach.                                                            | A workspace needs to narrow an app below its scopes: then an installation takes a role.            |
| The field level in Postgres?        | No: in the projection, one helper, and a test over every operation.                               | Never cheaply, unless each request gets a database role of its own.                                |
| Custom roles' versions?             | Definitions, immutable once published, as every configuration is.                                 | Never: decided with configuration as versioned data.                                               |

## What we follow

From the playbook, read on 2026-12-10: authorization in one policy layer every handler calls, fetching through the
scope so a forgotten check returns nothing, deny by default, 404 for what can't be seen and 403 for what can be seen
but not changed, least privilege on tokens, no cached decision without a short life and eviction on change, and a
denial test for every endpoint; and from API security, that a property a caller may not see is absent, not hidden, and
can't be filtered on.
