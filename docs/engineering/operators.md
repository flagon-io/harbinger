---
title: Operators and the console
description: >-
  Who runs an install, and the console they run it from: operators and their roles, the sudo app on its own origin,
  passkeys and confirming each action, what they may see and do, complimentary capacity, and the audit trail.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This is a design, built in part: [the delivery plan](#delivery-plan) says which parts. Every rule in [AGENTS.md](../../AGENTS.md) applies; this page says who
runs an install, what they may do to the workspaces and people on it, and how each of those is kept narrow, confirmed
and on the record. Custom terms for a workspace, deals, are [billing's](billing.md#deals), set from the console
described here.

## The decisions

1. **An operator runs the install, never a workspace.** Being one is a fact about a person's account on this install,
   kept by identity, and no workspace role grants it or is granted by it. An owner of every workspace is still no
   operator, and an operator is nobody in a workspace they haven't joined.
2. **Operators are rows, made by a command first.** `harbinger operators grant` on a Machine beside the database makes
   the first; after that, an admin operator may make others in the console. No setting names operators, and nothing
   makes one on its own: an install with no rows has no console.
3. **The console is its own app, on its own origin**: `web/sudo`, at `sudo.<domain>`, deployed, scaled and gated
   apart from the product. It talks only to the API, as every web app does, through operations only an operator's
   session may call.
4. **Its session is its own.** Signed in only with a passkey or a security key, on a host-only cookie no other host
   sees, with a 15-minute idle timeout and an 8-hour limit. Every action asks for the key again, bound to that action.
5. **Least privilege, by role.** Support, billing and admin, each a set of operations; an operator has the roles they
   were given and no more, and never gives themselves one.
6. **Tenancy stays Postgres's.** An operator reaches a workspace's rows the way a member does: the edge makes the
   workspace the tenant, through the operator's role and, for its content, an access the workspace's owners can see.
   No table gains a policy for operators, and nothing reads across workspaces but a directory that finds them.
7. **Nothing secret is ever shown**: no password or its hash, no token, sign-in code, recovery code, second factor's
   secret, webhook signing secret or the provider's keys, to any role.
8. **Everything is on the record twice**: in the operator log, which says who did what and why, and in the security
   log of the workspace or person it was done to.

![An operator's browser reaches the sudo app at the install's sudo host through the install's gate, and the sudo app calls the API's operator operations on Flycast; the API makes the workspace the tenant through the operator's role and access, and writes the operator log and the workspace's security log in Postgres](diagrams/operators.svg)

## Operators

An install's **operators** are the people who run it: on Harbinger Cloud, Flagon's staff; on a self-hosted install,
whoever runs it for their company. They're who answers when someone can't sign in, who gives a workspace capacity
without a bill, who applies a deal, and who watches the install's health.

### Where they're kept

`identity.operators`, one row an operator, global (not tenant-owned, as accounts aren't):

| Column       | What                                                                                                |
| ------------ | --------------------------------------------------------------------------------------------------- |
| `user_id`    | The account. A person is an operator only while the row stands and the account is active.           |
| `roles`      | Some of `support`, `billing`, `admin`, at least one.                                                |
| `granted_by` | The operator who made it, or null when the command did.                                             |
| `reason`     | Why, required: "on-call support", "runs our install".                                               |
| `created_at` | When.                                                                                               |
| `expires_at` | Optional: an operator for a contract or an incident ends on their own. Past it, the row is ignored. |

Identity keeps it because being an operator is about the account, and the edge already asks identity who a
credential belongs to: one more fact on that answer, never a second lookup in another service. Removing an operator
deletes the row and ends every operator session of theirs in the same transaction.

### How one is made

As self-hosted platforms do with their site administrators, the first is made beside the database, and after that
operators make operators:

```sh
harbinger operators grant <email> --role admin --reason "runs our install"
harbinger operators revoke <email> --reason "left the team"
harbinger operators list
```

- **The command** runs on a Machine with the environment's database, like `harbinger migrate` and
  `harbinger complimentary`: someone who can run it can already read the database, so it grants nothing they don't have. It
  needs an account with a verified primary address at that email, refuses an unverified one, and prints the
  operator's ID and roles, never anything else about the account. It's the way back in when every admin is locked out.
- **In the console**, an admin grants or revokes an operator, and changes roles, confirmed with their key, and, where
  the install asks for two people ([approvals](#two-people)), approved by a second admin. Nobody changes their own row,
  and the last admin can't be removed there: only the command does that.

**Why rows, not a setting.** A list of addresses in a setting looks simpler, and fails three ways: revoking someone
in an incident would wait on a deploy; an address names whoever holds it today, so an address changed or reused hands
the console to its next holder; and a setting holds no reason, no history and no end date. A table seeded from a
setting has both problems, plus a question of which wins when they differ. Rows made by a command, then by operators,
keep revocation instant and every change on the record.

**Why not the first person to sign up.** Some self-hosted platforms make the first account their administrator. On an
install reachable from the internet, that's a race anyone can win between deploying and signing up. Here no account
becomes an operator without the command or another operator.

**It fails closed.** No rows, no operators: the API's operator operations answer as they do to anyone without the
credential, and the console signs no one in. An operator whose account is locked, deleted or past `expires_at` is no
operator. An operator with no passkey can't sign in to the console at all.

### Roles

Three, each a set of operations, checked by the edge from the operation's declaration
(`auth.Operator(role, …)`), as scopes are. An operation names the roles that may call it; admin may call every one.

| Role      | Reads                                                                                                                             | Does                                                                                                                               |
| --------- | --------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| `support` | People and workspaces: profile, sessions, second factors' status, members, plan, entitlements, the security logs, email delivery. | Revoke a person's sessions, resend an account email, lock an account, open an access to a workspace's content.                     |
| `billing` | What support reads, and usage, meters, invoices, spend caps, grants, deals and credits.                                           | Grant or end complimentary capacity, apply or end a deal, grant a credit, change a spend cap at an owner's request.                |
| `admin`   | Everything above, the operator log, and the install's health.                                                                     | Unlock an account, reset a second factor, suspend or restore a workspace, operators and their roles, deal templates, dead letters. |

### Two people

Some actions move money, take over an account or can't be undone. On an install that asks for two people, each of
these is requested by one operator and approved by another, enforced in the data (`approved_by` is never
`requested_by`), the approval bound to the action's exact parameters, so changing an amount asks again:

- resetting a person's second factor;
- granting an operator or a role;
- publishing a deal template, or applying a deal or a credit over the install's threshold;
- suspending a workspace for longer than a day.

`OPERATOR_APPROVALS` says which: `two-people` or `one-person`, required outside local, with no default, so an install
never runs one way because nobody said. Cloud sets `two-people`. A self-hosted install with one operator sets
`one-person`, and each of those actions then waits 24 hours before it takes effect, cancellable by its operator, with
the person or workspace it touches told at the start, so even one person can't do them quietly.

## The console

### Its own app

The console is `web/sudo`, a Next.js app beside the others (App Router, TypeScript, Tailwind, `@harbinger/ui`), with
its own target in `.docker/web.Dockerfile`, its own Fly app in each environment (`harbinger-<env>-sudo`), its own
budgets and its own accessibility checks. It's at `sudo.` on each environment's domain, beside `app.`, and locally at
`http://localhost:3003` (`make dev-sudo`, or `make dev` with everything else). Its pages are search, a person, a
workspace and the operator log, each shown only to the roles that may use it ([roles](#roles)); its README says how
it's laid out (`web/sudo/README.md`). The accessibility checks scan its sign-in page and its gate's refusal; the pages
past sign-in need a passkey, which WebAuthn won't make for the checks' `127.0.0.1`, so they're checked by hand for now.
Like the docs and the public site, it's optional: an install that doesn't run it has the commands, and nothing in the
product depends on it. A self-hosted install runs the same app on its own `sudo.` host; there's no second console for
Cloud.

**Why its own app, not a route group of the product's.** The product's app could serve `/sudo` on a second host, and
share its components. Its own app is better on every count that matters here:

- **Its own origin and cookie by construction.** A product page can't script the console, and the console's session
  never rides along on a product request, because they're different apps on different hosts, not one app careful about
  its paths.
- **Its own gate.** An install can put the console behind its access gate or an allow list
  ([the gate](#the-gate)) without touching how its customers reach the product.
- **Its own Content-Security-Policy and dependencies.** The product grows rich editors, embeds and, later, other
  people's UI extensions; the console needs none of them, so none of them can reach it.
- **Its own deploys and scale.** A few operators, not every customer; it can ship and roll back on its own.
- **The product stays the product.** Nothing in the product's bundle, routes or tests knows operators exist.

It shares what the web apps share: `@harbinger/ui` for its components and `@harbinger/config` for the boot check and
the headers.

### Its settings

Checked at boot, as every web app's are; anything missing or unknown stops it:

| Setting                                                        | What it takes                                                                                                     |
| -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `APP_ENV`                                                      | As everywhere.                                                                                                    |
| `API_ORIGIN`                                                   | The API, on the private network where there is one.                                                               |
| `SUDO_PUBLIC_URL`                                              | Its own address, `https://sudo.<domain>`, under `WEBAUTHN_RP_ID`: the cookie's host. Never `none` here.           |
| `APP_PUBLIC_URL`                                               | The app, where someone without a key is sent to add one (its settings' Security).                                 |
| `SUDO_GATE`                                                    | `none`, `networks` or `proxy` ([the gate](#the-gate)). Required outside local.                                    |
| `SUDO_ALLOWED_NETWORKS`                                        | With `networks`: the networks allowed, as CIDRs. Required with it, and refused when any doesn't parse.            |
| `SUDO_GATE_ISSUER`, `SUDO_GATE_AUDIENCE`, `SUDO_GATE_KEYS_URL` | With `proxy`: whose signed assertion to believe, for which application, and where its keys are.                   |
| `SUDO_GATE_HEADER`                                             | With `proxy`: the header the proxy puts its assertion in. The console passes it on as `Harbinger-Gate-Assertion`. |
| `CLIENT_IP_HEADER`, `TRUSTED_PROXIES`                          | Where the client's address comes from, as the app's: what `networks` checks, and what it forwards to the API.     |
| `ORIGIN_LOCK`, `ORIGIN_SECRET`, `ORIGIN_LOCK_HEADER`           | The origin lock, as every web app's.                                                                              |
| `INTERNAL_TOKEN`                                               | The token its calls carry the operator's address to the API with, as the app's. A secret.                         |

The API takes `SUDO_PUBLIC_URL` and `SUDO_GATE` too (`none` where the install runs no console), and checks the gate
again for every operator operation, so going around the console to the API meets the same gate. Our environments run
both with `networks` and one network reserved for documentation (`192.0.2.0/32`), which nobody connects from: the
console answers its probes and nothing else until the identity-aware proxy is in front of it.

### The gate

Who may even reach the console's sign-in, decided by each install, before anything of the console's runs:

- `proxy`: an identity-aware proxy in front of the host signs each request with a short-lived assertion, in the header
  `SUDO_GATE_HEADER` names; the console checks its signature against the keys at `SUDO_GATE_KEYS_URL`, its issuer,
  audience and expiry, refuses a request without one, 403, and passes it on to the API as `Harbinger-Gate-Assertion`,
  where it's checked again. Cloud is to run this, with our edge's access gate in front of `sudo.` on both environments.
- `networks`: only requests from the allowed networks, by the client address the edge already finds
  ([the client's address](architecture.md#requests)), never by a header from anyone else.
- `none`: anyone who reaches the host reaches the sign-in, which still needs an operator's key.

It fails closed: unset outside local, a network that doesn't parse, `proxy` missing any of its three, or keys that
can't be fetched, and the console doesn't start, or, for keys that stop answering later, refuses every request until
they answer. Locally, unset is `none`. Outside the gate, every page is the same plain one, with no script and nothing of
the console's: 403, saying the console isn't open here, or 503 while the keys can't be checked. Only the probes
(`/livez`, `/readyz`) answer past it, for the platform's health checks.

### Signing in

The console has its own sign-in, and its own session, apart from the product's:

1. The operator signs in with a **passkey or a security key** (WebAuthn, user verification required), made for the
   install's domain (`WEBAUTHN_RP_ID`, such as `useharbinger.com`) as the relying party, which the app and `sudo.` are
   both under: the key a person adds in the app's account settings is the one they sign in to the console with. A
   password, an emailed code or a one-time code from an app never signs in here: each can be phished, and the console
   is the most valuable thing to phish. An operator without a key is told to add one in their account settings.
2. Identity issues an **operator session**, a credential kind of its own: it's the only credential an operator
   operation takes, and it's taken by nothing else. A personal access token, an app's token and the product's session
   are all refused by the console's operations, and the operator session is refused by every other operation.
3. The cookie is `__Host-harbinger-sudo`: `Secure`, `HttpOnly`, `SameSite=Strict`, host-only, no `Domain`, so it never
   reaches the product, the site or the docs. It expires when the session does. Only locally, over plain HTTP, is it
   `harbinger-sudo`, since a `__Host-` cookie needs HTTPS.
4. It ends after **15 minutes idle** and **8 hours** whatever happens, on the server, not by a timer in the browser;
   and at once when the operator is revoked, their account is locked, or they sign out.

The operator's product session is untouched: signing in to the console doesn't sign them in to the product, or out.

### Confirming each action

Reading needs the session. Every action, anything that changes something, needs the key again, **bound to that
action**: the console asks the API for a challenge naming the operation and a digest of its parameters, the operator's
key signs it, and the API checks that the assertion is fresh (two minutes), used once, signed by the session's
operator, and over exactly the request it came with. A changed amount, workspace or end date is a different digest,
and asks again. It's stricter than a recent sign-in's window: one confirmation covers one action, so a session left
open, or a page tricked into a request, can't act.

### Rate limits

Operator operations count per operator, apart from the general limit: 600 reads and 60 actions an hour, and 120
searches. Past them, 429 with `Retry-After`, and an entry in the operator log, since an operator reading that much is
worth a look. The sign-in counts as identity's sign-ins do, per address and per network.

## What operators see and do

Everything below is an operation of the service that owns it, under `/operator/` ([the API](#the-api)), and every one
writes the operator log.

### Finding someone

One search box: a person by ID or exact email, a workspace by ID, slug, name or a verified domain. A person's
workspaces come from tenants' client, as the apps service asks for them (`POST /user-workspaces`). An email is matched exactly, never by prefix, so the search can't list
people; results show a person's name and a masked address (`j•••@example.com`), and showing the whole address is its
own logged step. The operator log keeps what kind of search it was and the IDs it found, never what was typed.

### A person

| Shows                                                                                                | Does                                                                             | Role                   |
| ---------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- | ---------------------- |
| Their name, masked addresses and which are verified, when they joined, their workspaces and roles.   | Reveal an address.                                                               | support                |
| Sessions: device, network's region, started, last seen. Never a token.                               | Revoke one, or all.                                                              | support                |
| Sign-ins: when, how (password, code, passkey, single sign-on), succeeded or not.                     |                                                                                  | support                |
| Second factors: which kinds they have, how many, when added and last used. Never a secret or a code. | [Reset them](#resetting-a-second-factor).                                        | admin, with two people |
| Their security log.                                                                                  |                                                                                  | support                |
| Account email sent to them: what kind, when, and whether it was delivered, bounced or complained.    | Resend a sign-in code's or a verification's email, to an address already theirs. | support                |
| Locked or not.                                                                                       | Lock (support), unlock (admin).                                                  | support, admin         |

**Locking** an account ends its sessions and tokens and refuses every sign-in, with a message to contact the install;
nothing is deleted, and its workspaces carry on without it. It's for an account taken over or abusing the install.
The person is emailed at every verified address, and it's in their security log.

**No operator changes a person's sign-in.** No operation sets a password, adds an address, makes one primary, adds a
key or signs in as someone. A person whose address is gone recovers through the product's own recovery; one who has
lost every second factor, through the reset below.

#### Resetting a second factor

The one way an operator helps someone back into an account, made so a caller pretending to be the person gets nothing:

1. The person asks, in the product's "lost my second factor" flow, which emails a link to their **primary verified
   address**. Following it opens a request: proof they hold the address, on record.
2. An admin finds the request in the console, checks it against whatever else the install asks (Cloud: a reply from the
   same address, and the workspaces' owners for a workspace that requires two factors), and requests the reset.
3. A second admin approves it, where the install asks for two people.
4. The reset waits **72 hours**, while every verified address and every workspace owner whose workspace requires two
   factors is told, and the person can cancel it from any signed-in session. Then their second factors are removed,
   their sessions ended, and they set new ones at their next sign-in.

An operator never sees, sets or reads out a factor or a code at any step.

### A workspace

| Shows                                                                                    | Does                                                                  | Role    |
| ---------------------------------------------------------------------------------------- | --------------------------------------------------------------------- | ------- |
| Name, slug, created, owners, members and their roles, teams, verified domains.           |                                                                       | support |
| Plan, its status, its entitlements, and how much of each limit is used.                  |                                                                       | support |
| Usage this period by meter, against the allowance; spend cap; invoices with their state. | Change the spend cap, when an owner asks, with the ask as the reason. | billing |
| What its AI cost this month, its own work apart from setup and help, by model.           |                                                                       | billing |
| [Complimentary capacity](#complimentary-capacity), its history.                          | Grant, change its end, end it.                                        | billing |
| [Its deal](billing.md#deals), its history, credits.                                      | Apply, change, end a deal; grant a credit.                            | billing |
| Its security log.                                                                        |                                                                       | support |
| Suspended or not.                                                                        | Suspend, restore.                                                     | admin   |
| Its content, as its members see it.                                                      | [Open an access](#viewing-a-workspace).                               | support |

**Suspending** a workspace stops everything in it, for abuse or a court's order: every request in it answers 403 with
a message to contact the install, its automations and deliveries pause, its owners are emailed, and nothing is
deleted. Restoring it undoes exactly that. Both are in its security log, with the reason's kind; the words of the
reason stay in the operator log.

### Viewing a workspace

Some questions are answered only by seeing what its members see: why a page shows what it shows, what an automation
did. That's an **access**, opened for one workspace, read-only, for a stated reason and a set time, and visible to
the workspace's owners while it's open and after.

- **Delegation, never impersonation.** The operator is never a member, and never any member: requests carry the
  operator as who acted. They may call the workspace's read operations, the `GET`s that take `workspaces:read` and
  its content's read scopes, and nothing else; a write is refused, whatever the console sends.
- **With a reason, and an end.** A reason from a short list (`customer_request`, `incident`, `abuse`, `legal`), the
  support case's reference, and a length: an hour by default, at most four. Extending is a new access.
- **With the owners' consent.** Opening one asks the workspace's owners first: each gets an email and a notice in the
  app naming the operator, the reason and the length, and one owner approves or declines. An unanswered request ends
  after four days. Only an admin may open one without consent, for `incident`, `abuse` or `legal`, and then every
  owner is told at once, and every such access is reviewed.
- **On the record.** Opening, approving, declining, extending and ending, each in the workspace's security log and
  the operator log, and every read during it in the operator log.
- **Seen in the console as theirs.** The console shows the workspace in a frame that says whose it is, read-only, with
  the time left, so an operator never mistakes it for their own.

**Why consent.** What's in a workspace is its business's own data: its customers, its deals, its people. A workspace's
plan, usage, members and logs are the install's to run it, and operators see them without asking; its content isn't,
and an owner deciding who sees it is the promise the product makes everywhere else. The exceptions are the cases where
asking first would do harm, and they're the admin's alone, told at once and reviewed.

### Domains, apps and the install

Later, each as the feature it belongs to arrives:

- **Domains**: a verified domain a workspace no longer proves, released; a dispute, two workspaces claiming one
  domain, settled by verifying again ([checking again](single-sign-on.md#checking-again)).
- **Apps**: reviewing a registered app, marking one verified, suspending one, and importing a client's document
  ([importing a document](apps.md#importing-a-document)), from the console rather than a Machine.
- **The install's health**: the outbox's age, each subscription's lag, halted subscriptions and dead letters, and
  jobs, from [the event spine](events.md#observability); replaying or discarding a dead letter, as the runbooks do by
  command. The counts come from the platform's own packages (`internal/outbox`, `internal/events`, `internal/jobs`),
  the only callers of the worker's path; a dead letter's payload is a workspace's data, so it's shown only within an
  access to that workspace.

### Never

Whatever their role: a password or its hash, a session's or any token's value, a sign-in or recovery code, a second
factor's secret, a webhook's signing secret, a client secret, the provider's keys, a card's number (we never have
one). No operator response type carries a field for any of them, and a test walks every operator operation's schema
and fails on a field the deny list names.

## Complimentary capacity

A workspace given capacity without a bill, for a reason, for as long as it's meant to last: Flagon's own workspace on
Cloud, a partner, a charity, someone testing an app for us; on a self-hosted install that bills, any workspace its
operators choose not to charge. Where the install doesn't bill, there's nothing to grant: every workspace is unlimited
already.

### A grant

`tenants.complimentary_grants`, tenant-owned, under row-level security like every tenant table (`compgrant_` IDs):

| Column                 | What                                                                                                   |
| ---------------------- | ------------------------------------------------------------------------------------------------------ |
| `tenant_id`, `id`      | The workspace, and the grant (UUIDv7).                                                                 |
| `kind`                 | `pay_as_you_go`: Pay as you go's capacity with nothing billed. `unlimited`: no limits at all.          |
| `reason`               | Why, required, up to 500 characters, for operators: "Flagon's own workspace", "partner, through June". |
| `granted_by`           | The operator, or null from the command.                                                                |
| `starts_at`, `ends_at` | When it started, and, optionally, when it lapses on its own.                                           |
| `ended_at`             | When it stopped standing: ended by an operator, replaced, or lapsed. Null while it stands.             |

A workspace has at most one standing grant; granting another ends the one before in the same transaction, and every
grant is kept. Who ended one and why is in [the operator log](#the-operator-log). `tenants.workspaces` keeps the
standing grant's kind and end beside the plan (`complimentary`, `complimentary_ends_at`), written in the same
transaction as the grant's row, so what a workspace is entitled to is read with the workspace.

**It lapses by the clock, not by a job.** Entitlements count a grant only until its end, so a grant ends on time even
when nothing runs at that moment. A job on tenants' runner (`tenants.complimentary_lapse`, queued for the end) does
what a lapse sets off: ends the grant, clears the workspace's columns, writes `workspace.complimentary_lapsed`, and
checks the one-Free rule as a move to Free does, moving it to Pay as you go pending where an owner has another Free
workspace, as taking a grant back does. It's keyed by the grant and its end, so a changed end queues its own; one that
finds its grant ended, or its end moved later, does nothing, and running it twice ends the grant once.

**With billing.** While a grant stands, billing's preview and standing carry it, with its end; nothing is billed, and
usage is still metered, so operators see what it would have cost. Billing's standing carries the reason too, for
operators; the owners' preview never does. Still to come, with the subscription: a grant starting on a Pay as you go
workspace ending its period, a workspace with a card starting a new period when its grant ends, and emailing its owners
fourteen and three days before a grant with an end lapses.

### In the console

On a workspace's page, for the billing role: the standing grant, if any, and every grant before it. Granting asks for
the kind, the reason and an optional end; changing the end, or ending it now, asks for a reason. Each is confirmed
with the operator's key.

### What the owners see

On their Billing page, a plain note under the plan: "Unlimited, complimentary from this install's operators, until 30
June 2027. Nothing is billed while it lasts." or "with no end date". The operator's reason and name stay in the
operator log: the reason is often about Flagon's own relationship with them, and the workspace's security log already
says an operator did it. Members who aren't owners see the plan's capacity.

### Where billing is off

There's nothing to grant: the console's grant is 422. Grants made while billing was on are kept, and apply again if it
comes back on, as a workspace's plan does.

### The command

`harbinger complimentary` stays, for an install without the console and for when the console can't be reached, and
takes the same terms:

```sh
harbinger complimentary <workspace ID> pay-as-you-go|unlimited|none --reason "<why>" [--until 2027-06-30]
```

`--reason` is required, and `--until` is a date, the grant lapsing at its start, in UTC. Its grants have no operator:
the security log says the installation did it, and the operator log has it with no operator.

## The record

### The operator log

`securitylog.operator_events`, a platform table, global, append-only (its policies let a row be added and read, never
changed or removed), read in the console by admins, and by each operator for their own:

| Column        | What                                                                                                                                             |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| `operator_id` | Who: the operator's account, or null for the command.                                                                                            |
| `action`      | What, from a fixed list: `operator.search`, `operator.person.viewed`, `operator.address.revealed`, `operator.workspace.complimentary_granted`, … |
| `subjects`    | What it was done to, by type and ID: never a name or an address.                                                                                 |
| `reason`      | The reason's kind and, for actions, the operator's words, kept here and nowhere a customer reads.                                                |
| `approval_id` | The approval it used, where it needed two people.                                                                                                |
| `access_id`   | The access it was read under, for a workspace's content.                                                                                         |
| `request_id`  | The request's `Request-Id`, to find its log lines.                                                                                               |
| `created_at`  | When.                                                                                                                                            |

Reads are on it as well as writes: which person or workspace was opened, which address revealed, which content read
during an access. A read is where abuse of access usually starts.

### The security logs

The workspace's or person's log gets its own entry, in the same transaction as the change, with the operator as who
acted: a new kind of actor, `operator`, beside a person and an app (the event spine's envelope has it already,
[the envelope](events.md#the-envelope)). Owners reading their workspace's log see "An operator of this install"
and the operator's display name, the action and the reason's kind, never the operator's words.

| Action                                                                                             | Written when                                                                                            | Log                           |
| -------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- | ----------------------------- |
| `workspace.complimentary_granted`, `_changed`, `_removed`, `_lapsed`                               | A grant is made, its end changes, it's ended early, or it lapses.                                       | The workspace's               |
| `workspace.deal_applied`, `_accepted`, `_changed`, `_ended`, `_lapsed`; `workspace.credit_granted` | A deal is offered, accepted, changed, ended or lapses; a credit is granted ([deals](billing.md#deals)). | The workspace's               |
| `workspace.spend_cap_changed`                                                                      | An operator changes it at an owner's request.                                                           | The workspace's               |
| `workspace.suspended`, `.restored`                                                                 | An admin suspends or restores it.                                                                       | The workspace's; each owner's |
| `workspace.access.requested`, `.approved`, `.declined`, `.opened`, `.ended`                        | An operator asks to view it, an owner answers, it opens, it ends.                                       | The workspace's               |
| `user.sessions_revoked`, `user.locked`, `user.unlocked`                                            | An operator ends sessions, locks or unlocks an account.                                                 | The person's                  |
| `user.second_factor_reset.requested`, `.cancelled`, `.completed`                                   | The reset's steps.                                                                                      | The person's                  |
| `operator.granted`, `operator.roles_changed`, `operator.revoked`                                   | Someone is made an operator, their roles change, or they stop being one.                                | The person's                  |

**No personal data in the logs.** The service's log lines carry the route's template and the request's ID, as every
line does; the operator log keeps IDs, never what was searched for or shown.

## The API

Operator operations live under `/operator/`, in the service that owns what they read or change, each declaring
`auth.Operator(roles…)` and documented like every operation, in the reference under Operators. The segment names whose
authority they need, as `/users/me` names whose account: a test checks that every operation under it declares an
operator's roles and no operation outside it does.

| Operation                                                                                   | Service     | Roles               |
| ------------------------------------------------------------------------------------------- | ----------- | ------------------- |
| `POST /operator-sessions`, `DELETE /operator-sessions/current`                              | identity    | Any operator        |
| `POST /operator/confirmations`                                                              | identity    | Any operator        |
| `GET /operator/people`, `GET /operator/people/{userId}`                                     | identity    | support             |
| `GET`, `DELETE /operator/people/{userId}/sessions`, `DELETE …/sessions/{sessionId}`         | identity    | support             |
| `POST /operator/people/{userId}/locks`, `DELETE /operator/people/{userId}/locks/current`    | identity    | support, admin      |
| `GET /operator/workspaces`, `GET /operator/workspaces/{workspaceId}`                        | tenants     | support, billing    |
| `GET`, `POST /operator/workspaces/{workspaceId}/complimentary-grants`                       | tenants     | billing             |
| `PATCH /operator/workspaces/{workspaceId}/complimentary-grants/{grantId}`                   | tenants     | billing             |
| `POST /operator/workspaces/{workspaceId}/accesses`                                          | tenants     | support             |
| `GET /operator/ai-costs`, `GET /operator/workspaces/{workspaceId}/ai-usage-periods/current` | ai          | billing             |
| `GET /operator/operators`, `POST`, `PATCH`, `DELETE /operator/operators/{userId}`           | identity    | admin               |
| `GET /operator/operator-events`                                                             | securitylog | admin, or one's own |

Later, with their features: deals, credits and invoices (billing), suspensions, second-factor resets, approvals, email
deliveries, domains, apps and the install's health.

- **The tenant, from the operator.** For a path with `{workspaceId}`, the edge makes the workspace the tenant only for
  an operator session whose roles the operation allows, and, for the workspace's own read operations during an access,
  only while that access is open. The service's queries run in `database.InTenant` as a member's do; no policy changes.
  A workspace that doesn't exist is 404, as always.
- **Finding reads only what's global.** Identity's accounts and addresses are global already, as is
  `tenants.claimed_domains`. `tenants.workspaces` isn't: it's seen from the workspace or by its members. So tenants
  keeps a **directory**, `tenants.workspace_directory`, global, holding only what finds a workspace (its ID, slug and
  name, and when it was made), written in the transaction that makes, renames, re-addresses or deletes the workspace,
  as `claimed_domains` is, and read only by the operator search. A report across workspaces reads an aggregate its
  service publishes, global and holding only numbers: the ai service's `ai.monthly_costs`, each workspace's AI cost a
  month ([what it costs](assistant.md#what-it-costs)). Nothing reads across workspaces' tenant-owned rows.
- **Ending a grant is a change to it.** `PATCH` with `ends_at` and a `reason`: an end in the past ends it now, one in
  the future changes when it lapses. Every change needs a reason; one missing is 422.
- **Each action takes its confirmation** in `Harbinger-Confirmation`, from `POST /operator/confirmations`; without a
  fresh one, signed over this request, it's 401 with `error="insufficient_user_authentication"`, and the console asks
  for the key and retries.
- **Answers as every operation's.** Bare JSON, snake_case, times in UTC, the one error shape; operator responses carry
  masked addresses unless revealed.

**Why not a path across workspaces for operators.** The worker's way across workspaces ([the worker](events.md#the-worker-reads-across-workspaces))
exists because the relay and the sweeps work across workspaces by nature, and it's held to the platform tables and
three packages. Giving operators a policy branch on every tenant table would put every workspace behind one check in
the console's code: one mistake there, and every workspace is open. Going through `InTenant`, a workspace at a time,
means an operator's request reaches one workspace, through the same policies a member's does, and the edge decides it
from a row someone can audit. It costs a call per workspace for anything that spans many, and operators don't need
that: finding a workspace reads the directory, and everything else is one workspace's.

## Tests

Every one with two workspaces, A and B, and with operators of each role and someone who isn't one, against real
Postgres:

- An operator session reaches A's operator operations, and B's only by B's ID: a grant to A changes nothing of B, and
  A's grant history never lists B's.
- Without operator rows, every operator operation answers as to anyone without the credential, and the console's
  sign-in refuses everyone; an expired, revoked or locked operator likewise.
- A personal access token, an app's token and the product's session are refused by every operator operation; an
  operator session is refused by every other operation. The test calls every operation of each kind.
- Each role reaches exactly the operations it's named on; a support operator granting capacity is 403.
- An action without a confirmation, with one over different parameters, with one used before or older than two minutes,
  is refused.
- The idle and absolute limits end a session; revoking an operator ends their sessions in the same transaction.
- A grant lapses at `ends_at` with no job run (entitlements read it); the job then writes the entry, moves the plan
  under the one-Free rule, and runs twice to the same result.
- An access lets an operator read A's content and write nothing; after it ends, or before an owner approves it, A's
  content is 404 to them; B's is 404 throughout.
- The directory stays in step: making, renaming, re-addressing and deleting A each change its row, and never B's.
- No operator response schema has a field the deny list names.
- The gate: each `SUDO_GATE` refuses what it should, and a misconfigured one stops boot.
- Every action writes the operator log and the subject's security log in its own transaction, or neither.
- The console's pages pass the accessibility checks (`make a11y`), like every app's.

## Delivery plan

Each a pull request, with its tests, in this order; the open-work items are
[the rest of the console](open-work.md#the-rest-of-the-operators-console), then [deals](open-work.md#deals).

Built: passkeys and security keys for every account; `identity.operators`, `harbinger operators`, the operator
session, confirmations and `auth.Operator`; the `operator` actor and the operator log; and `web/sudo` behind its gate,
with tenants' workspace directory, finding people and workspaces, their pages, revoking sessions, and locking and
unlocking accounts; and complimentary grants, their lapse job, the console's controls, the owners' note, and the
command's `--reason` and `--until`. Next:

1. `feat(tenants)`: accesses, the owners' consent, and viewing a workspace.
2. Then, each with its feature: approvals and `OPERATOR_APPROVALS`, the second-factor reset, suspending, deals and
   credits ([deals](billing.md#deals)), email delivery, domains, apps, and the install's health.

## Decided, and when to revisit

| Question                               | Decision                                                                                      | Revisit when                                                                                               |
| -------------------------------------- | --------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| How are operators designated?          | Rows in identity: the first by command, then by admins in the console.                        | An install wants them from its identity provider's groups: then a mapping, never a list in a setting.      |
| Its own app, or a part of the product? | Its own app, `web/sudo`, at `sudo.`.                                                          | Never cheaply: the origin is the point.                                                                    |
| How do operators sign in?              | A passkey or a security key, nothing else.                                                    | Never weaker.                                                                                              |
| How long does a session last?          | 15 minutes idle, 8 hours at most; each action confirmed.                                      | Operators confirm so often it stops being read: then group a page's actions, never lengthen the window.    |
| How do operators reach a workspace?    | Through `InTenant`, a workspace at a time; no policy branch.                                  | A report across every workspace is needed: that's an aggregate the owning service publishes, not a reader. |
| Viewing a workspace's content?         | Read-only, an hour, with an owner's consent; without it only for an admin, told and reviewed. | Owners ask to let support in without asking each time: then a standing consent they set and can end.       |
| What owners see of a grant?            | Its kind and dates; not the reason, nor who.                                                  | Owners ask who to talk to: then the operator's name, as the security log has it.                           |
