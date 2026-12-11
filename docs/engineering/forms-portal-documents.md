---
title: Forms, the portal and documents
description: >-
  How a workspace faces people outside it: public forms that make records through their owners' operations, the portal
  its customers sign in to once, documents made from templates, and Harbinger's own electronic signatures.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-11
---

This is a design. Of it, the `documents` service renders documents drawn in our document model into PDFs and keeps them
([`services/documents`](../../services/documents/README.md)); the rest isn't built yet. It covers four of the core's capabilities from
[Universal capabilities](../product/universal-capabilities.md): [public forms](../product/universal-capabilities.md#public-forms),
[the customer portal](../product/universal-capabilities.md#the-customer-portal),
[people outside the workspace](../product/universal-capabilities.md#people-outside-the-workspace) and
[documents](../product/universal-capabilities.md#documents), signing included. Every rule in [AGENTS.md](../../AGENTS.md)
applies; this page says how a workspace meets the people outside it, and why.

They're one design because they share one surface. A form, a portal page and a signing page are all public pages on a
workspace's own hosts, served to people who aren't members, acting through principals that aren't members, under the
consent manager for public pages. Designed apart, each would invent its own host, its own sign-in and its own way to
reach records.

## The decisions

1. **Public pages live on a domain of their own, never ours.** Each workspace's portal is at `<slug>.<portal domain>`
   (a registrable domain apart from `useharbinger.com`, on the Public Suffix List), or at a verified domain of its own.
   No cookie of ours ever reaches a portal, and no workspace's cookie reaches another's ([the hosts](#the-hosts)).
2. **A new deployable, the portal (`web/portal/`),** serves every public page: forms, the portal's shell and the pages
   apps add, and signing. It holds no data and calls only the API, as the app does ([the shape](#the-shape)).
3. **Three services carry it.** `portal` (new) keeps submissions, the portal's hosts and pages, and the grants that
   say what an external account may reach. `identity` keeps external accounts and signs them in, under the
   workspace's own issuer. `documents` (new) keeps documents and envelopes, and the signing provider contract. Forms
   and templates are definitions in `objects`, like every definition, and `files` stores every byte
   ([the services](#the-services)).
4. **A form makes records only through their owners' operations,** called through the edge as the form's own
   principal, with the permissions its owner gave it, never by writing another service's tables
   ([submitting](#submitting)). A submission is kept first and turned into records by a job, so a slow or refusing owner
   never loses what someone typed.
5. **Spam is held, never silently dropped.** Every submission passes a challenge at the edge, a honeypot, a minimum
   time to fill and rate limits; a doubtful one is held for review with its reasons ([spam](#spam-protection)).
6. **Consent on a form is the consent ledger's.** A form's consent box names a purpose and a version of its text, and
   a submission writes an entry with its evidence through `messaging`'s client; double opt-in is a message the contact
   gate sends ([consent](#consent-on-a-form)).
7. **External accounts sign in once,** at the workspace's own issuer, and that one sign-in covers the portal, every
   app's portal pages and every envelope they're asked to sign ([signing in once](#signing-in-once)).
8. **An external account reaches only operations that declare it, and only records linked to a subject it holds a
   grant on.** The grant is the core's; which roles exist and who holds them is the app's (Customers' roles on a
   customer), copied to `portal` from its events ([what an external account may reach](#what-an-external-account-may-reach)).
9. **Documents are drawn from our own document model,** compiled to PDF by an embedded typesetter in a sandboxed
   process, deterministic, tagged for accessibility. A template never runs code ([rendering](#rendering)).
10. **Signing is Harbinger's own provider on a provider contract,** with outside providers plugging into the same
    contract and Harbinger's own usable alone through the API: swappable both ways
    ([the provider seam](#the-provider-seam)).
11. **The audit trail is append-only and hash-chained, and the completed document is sealed** with the install's
    document-sealing key and a trusted timestamp, so any PDF reader shows it hasn't changed
    ([the completed document](#the-completed-document)).
12. **An envelope is metered once, when it's first sent,** by Harbinger's own provider only: 25 a month free, then
    $0.50 on pay as you go; on Free, sending pauses at the ceiling and everything signed stays readable
    ([the meter](#the-meter)).

## What it waits on

Other designs are being written beside this one. What this page needs from each, and by when:

| From                            | What this design needs                                                                                                                                                                                                                                                                                                                                    | Needed by               |
| ------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------- |
| Objects and fields              | Designed in [Objects and fields](objects-and-fields.md). Field definitions a form maps to, read by revision; `internal/fields`' validation and normalization usable outside the owner (to check a submission before it's kept); the `sensitive` flag; the `file` and `address` types; `form` and `document_template` as kinds of definition.              | Forms; templates        |
| Permissions, filters and search | A principal kind for external accounts and one for a form; operations declaring which principal kinds they accept; the record policy's clause for external principals, reading the subjects `database.InTenant` sets; field restrictions applied to what a template renders.                                                                              | The portal; forms       |
| Workflows and notifications     | Designed in [Workflows and automation](workflows.md). `form.submitted`, `documents.envelope.completed` and the rest as public event types its triggers follow; "send for signature" and "make a document" as workflow steps; reminders to signers on a schedule; approvals of a document before it's sent; notifications to members of a held submission. | Wave 0's workflows      |
| Time, place and money           | Money and quantities rendered by locale in templates; the workspace's and a signer's time zone for an envelope's dates; business-day calendars for expiries; the address type's formats on forms.                                                                                                                                                         | Templates; envelopes    |
| The event spine                 | The registry for `portal.*` and `documents.*` event types; change events from Customers (roles on a customer) for the grants' copy; the outbox for every side effect here (codes, messages, webhooks).                                                                                                                                                    | Everything here         |
| Compliance's rules engine       | The disclosure of consent to electronic records as a versioned rule text, by jurisdiction; retention minimums for signed documents and their audit trails; the agreements deadline engine reading `envelope.completed`; privacy requests fanned out to `portal`, `identity`'s external accounts and `documents`.                                          | Signing; retention      |
| Compliance's consent manager    | The banner, preference center and Global Privacy Control on every portal page and hosted form; the gated slot for third-party tags; the consent ledger's write operation for a form's consent, with its evidence.                                                                                                                                         | The portal's first page |

Where one of those designs settles something differently, this page changes to match it.

## The shape

![A visitor's browser reaches a workspace's portal host through the edge, which challenges bots and serves the host's certificate; the portal web app renders forms, the portal's pages and signing, and calls the API on the private network; in the API, the portal service keeps forms, submissions and grants, identity signs external accounts in under the workspace's issuer, and documents keeps templates and envelopes; a submission becomes records through an app's public operations, called through the edge as the form's principal.](diagrams/portal.svg)

### The services

| Service     | Owns                                                                                                                                  | New?                                                             |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| `portal`    | Submissions, held submissions, the portal's hosts and settings, the pages and navigation apps register, grants for external accounts. | New                                                              |
| `identity`  | External accounts, their sign-in codes, passkeys and sessions; the workspace's issuer, its keys and its clients.                      | Grows: a second population                                       |
| `documents` | Documents, envelopes, signers, fields, the audit trail, the signing provider contract and Harbinger's own provider.                   | New                                                              |
| `files`     | Every byte: uploads from forms, rendered documents, signed documents, sealed for keeping.                                             | New, in [A record's life](records-life.md#files-and-attachments) |
| `messaging` | Every message to someone outside: a form's double opt-in, an envelope's invitation, a signed copy delivered.                          | New, planned                                                     |

`portal` and `documents` follow [`services/example`](../../services/example/README.md): their own schema, their
migrations, their client, every table tenant-owned under forced row-level security. Neither imports another service:
each reaches `identity`, `files`, `messaging` and `billing` through its client, and apps' records only through the
edge.

**Why `documents` isn't part of `files`.** [Universal capabilities](../product/universal-capabilities.md#documents) put
document templates in `files`. Storage is a narrow, busy thing every capability uses; signing has a lifecycle of its
own (envelopes, signers, reminders, expiry), a meter, a legal record and a provider contract. Kept apart, `files` stays
small and `documents` can be split out on its own when rendering's load calls for it.

**Why external accounts are `identity`'s.** Universal capabilities names `portal` as their owner, and
[two populations](single-sign-on.md#two-populations) has identity keeping both. They're identity's: codes, passkeys,
sessions, rate limits on sign-in, an issuer's keys and the protocols are identity's machinery already, and two copies
of it would drift. What an external account may reach is access, not identity, so the grants are `portal`'s. The two
populations stay apart in identity's schema: `identity.external_accounts` is tenant-owned and never joins
`identity.users`.

## The hosts

### The portal domain

Every workspace's portal has an address on the **portal domain**, a registrable domain of its own for each environment
(`PORTAL_DOMAIN`; the owner names it, as [files on their own domain](go-live.md#files-on-their-own-domain) did for
files): `acme.<portal domain>`.

- **Apart from ours.** No cookie of `useharbinger.com` reaches a portal, and a page a workspace configures can never act
  on our origin.
- **On the Public Suffix List.** Browsers then treat each workspace's subdomain as a site of its own: `acme.` can't set
  a cookie for `globex.`, nor read one. That's tenancy in the browser, as Postgres is in the database. Listing takes
  weeks, so the domain is bought and submitted before the portal ships.
- **The slug is the address.** A slug is already kept clear of hosts the platform uses
  ([tenancy](architecture.md#tenancy)); the portal domain adds none, as it's a domain of its own. A slug that changes
  redirects from its old host for as long as tenants keeps the old slug.

### A workspace's own domain

A workspace may serve its portal at a [verified domain](single-sign-on.md#verified-domains) instead
(`portal.acme.com`), by a CNAME to the portal domain. The edge issues its certificate as a custom hostname, as
[a workspace's own issuer](single-sign-on.md#a-workspaces-own-issuer) already plans, and puts the same bot and rate
controls in front of it. Its address on the portal domain then redirects to it. Several of the workspace's hosts may
serve the portal (one per brand, later); one is primary.

### Finding the workspace from a public request

A member's request names its workspace in the path and proves membership ([tenancy](architecture.md#tenancy)). A
public request can't: its caller has no membership. It names a **public thing** instead (a host, a form's ID, a
signing link), and the edge finds the workspace from that thing alone:

- `portal.routes` is a platform table, not tenant-owned, mapping each portal host and each published form's ID to its
  workspace, kept by `portal` as hosts and forms change. It holds nothing else: no name, no setting.
- The edge looks the host or the ID up, and makes that workspace the request's tenant for **only** the operations
  declared public. The caller's principal is then the form's, the external account's or the signer's, never a
  member's, and everything after runs in `database.InTenant` as any request does.
- A host or ID that isn't there, or a form that's unpublished, is 404, exactly as another workspace's resource is.

That's the one way a request becomes a tenant without a membership, and it reaches only what the workspace published.

## Public forms

### A form

A form is a definition, kept with every other in `objects` (kind `form`) and versioned as all of them are
([configuration is versioned data](objects-and-fields.md#configuration-is-versioned-data)): a change is a
configuration revision, publishing makes a version, and a submission records the version it was made on. `portal`
reads its forms from `objects` by revision, as an owner reads its fields, and keeps only what's submitted.

| Part          | What it is                                                                                                                                                                                       |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Targets       | The objects it writes, in order (a person, then their request), each with how it matches an existing record (by a unique field or an external ID: update, or make a new one) and its references. |
| Questions     | Each mapped to a target's field by key, its label and help in each language the workspace serves, its validation from the field's definition, tightened never loosened.                          |
| Conditions    | When a question shows, in the one expression language, over earlier answers.                                                                                                                     |
| Hidden fields | Where it came from: the page, the referrer, UTM parameters, a value the embedding page sets. Mapped like questions; never trusted for anything but what they record.                             |
| Consent boxes | Each names a purpose, a channel and the version of its text ([below](#consent-on-a-form)).                                                                                                       |
| Uploads       | A `file` field: the kinds and size allowed, how many.                                                                                                                                            |
| After         | What the person sees (a message, or a page of the portal), whether it makes or invites an external account, and the workflows `form.submitted` starts.                                           |
| Its principal | What the form may do, given by whoever publishes it ([below](#the-forms-principal)).                                                                                                             |

A form is checked when it's published, not when it's submitted: every mapped field exists and accepts what the
question asks, every required field of a target is asked or defaulted, and the form's principal may create each
target. A target's field changing later (renamed, archived, made required) is caught by its change event: the form is
flagged, and if it can no longer make valid records, it's unpublished with the reason shown to its owner, never left
to fail every submission.

### Where a form is shown

- **Hosted** on the portal, at `/<host>/forms/<slug>`: the default, and the only kind with nothing to install.
- **Embedded** in a business's own site, as a frame of the hosted form, with a small script that sizes it. The form
  lists the origins that may frame it, and the portal sends them as `frame-ancestors`; any other origin gets a page that
  won't draw in a frame.
- **Headless**, for a business that draws its own markup: its page posts to the same public operation the hosted
  form uses, with the form's ID, and gets the same validation errors back. The challenge still applies, through a
  token its page fetches.

Every form is drawn from the design system's components, meets WCAG 2.2 AA in every language it's in
([accessibility checks](accessibility.md)), and loads nothing from another origin unless the consent manager allows
it.

### Submitting

`POST /forms/{formId}/submissions` is public, on the portal's hosts, and runs in three steps:

1. **Checked as it arrives.** The challenge token, the honeypot, the time to fill, the rate limits, then every answer
   against the form's version and the fields' definitions, through `internal/fields`, which normalizes as the owner
   will (a phone in E.164, an email lowercased). Anything wrong is 422 in the house's error shape, field by field, so
   the person can fix it at once.
2. **Kept, then 202.** The submission is written in `portal`'s schema, with the version, the answers, the uploads'
   file IDs, the consent given and its evidence (time, IP address, user agent, the page), in one transaction with a
   job to process it. The person sees the form's "after" at once.
3. **Made into records** by the job, `portal.submission_process`, as the form's principal through the edge, target by
   target: each an upsert by the target's match rule through its owner's public operation, with an idempotency key
   made of the submission's ID and the target, so a retry never makes a record twice. A later target's reference to an
   earlier one uses the ID the earlier call answered. Then the consent entries, through `messaging`; then the uploads,
   attached to the records they belong to through `files`; then `form.submitted`, with the records it made.

An owner refusing a write (a rule the form couldn't know, a duplicate it won't merge) doesn't lose the submission: it
waits as **needs attention**, with the owner's error, for a member to fix the answer and run it again, or discard it.
Notifications tell the form's owner. Retrying is safe at any step, because each call carries its key.

### Spam protection

In order, each cheap before the next:

1. **The edge's challenge**, invisible to most people, its token checked by the API through a provider adapter, so a
   self-hosted install can use another or none.
2. **A honeypot field** and **a minimum time to fill**, both from the form's own page.
3. **Rate limits** per form, per IP address and per email address, counted as the rate limiter counts.
4. **Content checks:** links in a name, a disposable email domain, the same answers repeated across many submissions.

A submission that fails 1 or 3 is refused, 429 or 422. One that only looks doubtful (2 or 4) is **held**: kept, never
made into records, listed for the form's owners with its reasons, released or deleted by a member. Held submissions are
deleted after 30 days. Nothing is silently dropped, because a business can't tell a missing lead from no lead.

### Consent on a form

A consent box names a purpose (service messages, or a marketing topic the workspace defines), a channel, and the
version of its text, which the form shows exactly as kept. Ticking it is never the default. A submission with a box
ticked writes a consent entry to the [consent ledger](../product/universal-capabilities.md#the-capabilities-that-carry-it)
through `messaging`'s client: the endpoint, the seller (the workspace's brand on the form), the purpose and channel, the
text's version, the form and its version, the time, the IP address and the user agent. Where the purpose asks for
double opt-in, the entry is pending, and `messaging` sends the confirmation through the contact gate; the reply
confirms it. A form never sends a message itself.

A box left unticked records nothing: an absence of consent isn't a refusal, and a submission never withdraws consent
given elsewhere.

### Uploads

A form's upload goes to `files` by a URL it presigns for the submission, and is checked and scanned as every upload is
([uploading](records-life.md#uploading)) before anything can read it. A file that fails the scan is removed and the
question says so. Files of a submission that's discarded, held and deleted, or never sent are removed by `files`' sweep
after a day. A file attached to a record follows the record's permissions from then on.

### The form's principal

Publishing a form gives it a principal of its own, the way an installation has a bot
([the principal with no user](apps.md#the-principal-with-no-user)): it may do exactly what the publisher chose, among
what the publisher may do themselves (create these objects, update by these match rules), and nothing else. Records it
makes are in their history as made by the form, published by that member. If the publisher leaves the workspace, the
form keeps working on its grants, and its owners are told to confirm or narrow them, as a workflow's are
([who a workflow is](workflows.md#who-a-workflow-is)).

## The portal

### The shell

The portal (`web/portal/`) is a Next.js app like the others, its own deployable and Fly app. It draws:

- **The frame:** the workspace's brand (its logo, colors and name, from tenants' settings), its languages, its
  navigation, the signed-in account's menu, and the consent manager's banner.
- **Pages apps add**, at extension points ([below](#pages-apps-add)).
- **Forms**, **signing**, and the **preference center**, which reads and writes the account's consent through
  `messaging`.

It holds no data and keeps nothing but its session cookie (`__Host-`, on the host it serves), calling the API on the
private network as the app does. Its Content-Security-Policy is the app's strict one: nonces, no inline script, no
framing except a form's listed origins; a third party's page, when hosted UI extensions arrive, loads only in a
sandboxed frame from its declared origin, named in the chrome ([hosted UI extensions](apps.md#hosted-ui-extensions)).
Every page sends `noindex` unless it's a published form or a page a workspace marks public.

### External accounts

A workspace's external accounts are `identity`'s, tenant-owned, apart from members for good: an email address
(verified), a name, a locale, a time zone, passkeys, sessions. The same person at two workspaces is two accounts that
know nothing of each other.

An account comes to be in one of four ways, each recorded with how:

- a member invites someone, from a record (a contact on a customer);
- an app or a workflow makes one, as a step ("invite the customer's billing contact");
- a form makes or invites one, where it says so;
- the person signs up at the portal, only where the workspace turns **self sign-up** on (off by default).

An account is never a member, and never becomes one: a person who's both has two accounts. An account that's suspended
or deleted ends its sessions at once.

### Signing in once

External accounts sign in at [the workspace's own issuer](single-sign-on.md#a-workspaces-own-issuer), an OpenID Connect
provider that `identity` runs for each workspace, its signing keys sealed at rest and rotated on its key ring. The
portal is the issuer's first client; every other surface that faces the workspace's customers (a booking page, a
knowledge base, a site, a third party's app for them) is another client of the same issuer. So a customer signs in
once, and every one of them knows who they are.

- **How they sign in:** a code by email, by default; a passkey, once they've added one; later, in wave 5, their own
  organization's single sign-on, where the workspace allows it. Codes are account email: always free, never metered.
  They're sent from the workspace's verified sending domain where it has one, and otherwise from the platform's,
  naming the workspace.
- **Who may:** an address with an account. Asking for a code answers the same whether there's one or not, so the page
  can't be used to find out who's a customer.
- **Abuse:** the edge's challenge and rate limits on every sign-in page; per address and per IP address limits on
  codes; codes that expire in 10 minutes and die after 5 wrong tries.
- **The issuer's identifier** is the workspace's primary portal host as it is when the first token is issued, and
  never moves after, since a client bakes it in. A workspace may choose its own domain before then; after, moving the
  portal to another host keeps the issuer where it was, its pages still in the workspace's brand, and the slug that
  names it stays the workspace's.
- **Sessions** are the issuer's, on its host, and each client's, on its own; signing out at one signs out at the
  issuer and, by back-channel logout, at the others.

Members never sign in here, and an external account never signs in to the app. The two sign-ins share code in
`identity`, never accounts or sessions.

### What an external account may reach

Two things must both allow a request, as a token's scopes and a person's permissions must for an app
([what a token may do](apps.md#what-a-token-may-do)):

1. **The operation declares external accounts.** An operation that external accounts may call says so when it's
   registered, with the grant roles it accepts; every other operation is 404 to them, as if it weren't there. The
   OpenAPI document shows which are which, and a test fails on an operation that declares them without saying what
   it reaches.
2. **The record is linked to a subject the account holds a grant on.** A **grant** is `portal`'s: an account, a
   subject (any record, by its object's key and ID), a role registered by an app (`customers.billing`), from when,
   until when, and on what authority (a document's file, for a power of attorney or a guardian's order). The edge reads
   the account's grants once per request into its principal, and `database.InTenant` sets the subjects for the record
   policy, so the second check is Postgres's: a record not linked to one of them isn't there.

**Who holds a role is the app's.** Customers owns the roles on a customer and who holds them
([Core and apps](../product/core-and-apps.md#foundation-apps)); `portal` keeps a copy of them, made from Customers'
events, as every projection of the core is, and never the other way round. A role that ends or is revoked removes the
grant within the event's lag; anything the account does under it is recorded as done on the subject's behalf.
Grants for subjects that aren't customers (a person on their own submissions, a supplier on its purchase orders) come
the same way, from the app that owns the subject.

What's linked to a subject is decided by the record policy's clause for external principals, in the permissions
design: a record whose reference, association or link object reaches the subject, as its object declares.

### Pages apps add

`portal` keeps the registry of the portal's extension points, `portal.*`, public from the day they exist:

| Extension point     | What an app adds                                                                                               |
| ------------------- | -------------------------------------------------------------------------------------------------------------- |
| `portal.page`       | A page at a path under its namespace, with the grant roles that see it and its navigation entry.               |
| `portal.record`     | A record page for one of its objects, drawn from the object's schema and the fields marked for the portal.     |
| `portal.list`       | A list of its records the account may see, from a saved view the workspace may change.                         |
| `portal.action`     | A button on a record (pay, book, approve, ask), calling one of its operations that declares external accounts. |
| `portal.home.panel` | A panel on the account's home page.                                                                            |

A first-party app's pages are drawn natively from its objects' schemas and the design system. A configured app adds
pages by definition alone (lists, record pages, forms). A third party's custom screens load in sandboxed frames, after
phase 3 of the apps design. Fields show on the portal only when marked for it, on top of everything the permissions
allow: a field is internal until someone says otherwise.

### Brand, language and accessibility

The portal speaks the account's language where the workspace serves it, and the workspace's otherwise. Dates, numbers
and money are in the account's locale and time zone. The brand's colors are checked for contrast when they're set, and
a pair that fails WCAG 2.2 AA is refused with the reason, so a workspace can't make its portal unreadable.

## Documents from templates

### Templates

A document template is a definition in `objects` (kind `document_template`), versioned and published like a form;
`documents` reads it by revision. It's written in **our own
document model**: blocks (headings, paragraphs, tables, a record's line items, images, page breaks, signature and
initial fields, a footer), with merge fields and conditions in [`internal/template`'s](../product/universal-capabilities.md#templates)
one syntax, variants by language, and the workspace's brand. Its subject is an object; its merge fields reach the
subject's fields and its related records' (a quote's lines, its customer's billing address), as far as the template's
author may see.

A template never runs code: no scripts, no raw markup of the typesetter's, no fetching anything. Merge fields render
by their field type, through `internal/fields`, so money, dates and addresses read the same as everywhere else. A
restricted field renders only for someone allowed to read it; making a document as a principal without it is 422,
naming the field, never a blank in its place.

An existing PDF can be a template too: uploaded, with signature fields placed on its pages. Its text can't merge; it's
signed as it is.

### Rendering

[Universal capabilities](../product/universal-capabilities.md#documents) left open how PDFs are drawn. The choice is an
embedded typesetter, run in a process of its own:

- **What it is:** Typst, an open-source typesetter (Apache-2.0), its static build shipped in the API's image and run
  as a process of its own for each document: no packages, so nothing is fetched, no file but its own directory, no
  fonts but the pinned ones, an environment with nothing of the API's, a deadline, and its memory capped. The document
  is data the layout reads, never the engine's markup, so no value needs escaping and none can become markup
  ([`services/documents`](../../services/documents/README.md#the-typesetter)).
- **Why not a headless browser:** a browser draws HTML faithfully, but it costs hundreds of megabytes a process, starts
  slowly, and runs a page we'd have to sandbox as hostile. A typesetter starts in milliseconds, is deterministic (the
  same input makes the same bytes, so a document's hash means something), and writes tagged PDFs that meet PDF/UA, so
  templates can meet WCAG 2.2 AA as the compliance defaults ask.
- **Why our own model, not raw HTML or the engine's markup:** a template a business writes is data we compile, so it
  can't inject markup, the editor can draw it, and the engine underneath can change without touching a template.

Every document is PDF/A-2a and PDF/UA-1 at once, and the engine's version and the fonts' are pinned together, so the
same document is the same bytes on every machine.

### A document

Making a document renders a template's version against a record, as the caller, and keeps:

- the PDF, as a file version in `files`, and its SHA-256;
- the template's ID and version, and the **data as rendered** (the merge fields' values), so the document can be
  explained later, never re-rendered and called the same;
- its subject, who made it, and when.

A document is immutable. Making it again makes a new version; the old one stays, and the record's timeline shows both.
A document attaches to its subject like any file, follows the subject's permissions, can be sent through `messaging`,
shown on the portal, and sent for signature.

## Electronic signatures

Signing is Harbinger's own, on every plan
([Core and apps](../product/core-and-apps.md#decided-and-when-to-revisit)): a business needs no separate signing tool,
and one that keeps its own plugs it in ([the provider seam](#the-provider-seam)).

### Envelopes

An **envelope** is one or more documents sent for signature to one or more recipients, about a subject. It's what's
metered: one envelope, however many documents or signers.

| Part                        | What it is                                                                                                  |
| --------------------------- | ----------------------------------------------------------------------------------------------------------- |
| Documents                   | Documents (made from templates, or uploaded), each with its hash as sent.                                   |
| Recipients                  | Each a signer, an approver or a copy receiver, with an order: in sequence, together, or groups in sequence. |
| Fields                      | Placed for a recipient: signature, initials, date signed, text, a checkbox, a choice, required or not.      |
| How they prove who they are | Per recipient ([below](#signers-and-how-they-prove-who-they-are)).                                          |
| Expiry and reminders        | When it expires, in the workspace's business days, and when reminders go, through `messaging`.              |
| Its provider                | Harbinger's own, or a connected provider ([the seam](#the-provider-seam)).                                  |

Its states: `draft`, `sent`, `completed`, `declined`, `voided`, `expired`. A sent envelope's documents never change:
correcting one voids the envelope and makes a new one, which counts again. Each change of state is an event
(`documents.envelope.sent`, `.viewed`, `.signed`, `.completed`, `.declined`, `.voided`, `.expired`), so a workflow can
move a deal on when its quote is signed, and the agreements deadline engine can start its clocks.

### Signers and how they prove who they are

A recipient is an endpoint (an email address, a phone number once text arrives), optionally an external account or a
member. How each proves who they are is set per recipient, the strongest the business chose:

- **The link** sent to their address: control of the inbox. The default.
- **An access code** the sender gives them another way.
- **A code by text**, once text messages ship.
- **Their external account**, signed in at the workspace's issuer: they sign inside the portal, and the account's
  sign-in is the evidence.
- **In person**, on a member's device (a technician's phone at a customer's door): the member's session, the place and
  the time are recorded, and the signed copy is delivered to the signer's own address before the envelope counts as
  complete. An undelivered copy waits in a list the business sees, never quietly done.

Signing links are single-recipient, expire with the envelope, and are long random tokens stored only as hashes. A
link forwarded to someone else is still bound to the method above; where that's only the link, the business chose
that.

### Consent to electronic records

Before a signer sees a document, they're shown the disclosure that consent to electronic records needs (their right to
paper, to withdraw and how, what it covers, what they need to read and keep the records), and agree to it, on the
channel the records will use: the link in their own inbox, opened. The disclosure's text is a rule in compliance's
rules engine, versioned by jurisdiction, so it's never hard-coded and every consent records the version it was shown.

Consent is recorded twice, for two reasons: in the envelope's audit trail, as evidence for this signature; and in the
consent ledger, as a standing consent per endpoint and seller under the purpose `electronic-records`, so the agreements
deadline engine knows whether later notices may be electronic. A signer may refuse, and ask for paper: the envelope is
declined with that reason, and the sender is told. Withdrawing later is a preference on the portal, and an event.

### Signing

The signer reads the documents, fills their fields, and adopts a signature (typed in a font, or drawn), then confirms
with a button that says what it does. Each act is recorded as it happens. When the last required recipient finishes,
the envelope completes: every document is flattened with its fields, a certificate of completion is added, and the
result is sealed ([below](#the-completed-document)), then delivered to every recipient through `messaging` and attached
to the subject.

### The audit trail

Every envelope keeps an append-only trail in `documents`' schema: created, sent, delivered, opened, consent given,
identity proven (and how), each field filled, signed, declined, voided, completed, each copy delivered. Each entry has
the server's time in UTC, the recipient, the IP address and user agent, for an in-person signature the member and the
place, and the document's hash at that moment.

Each entry also carries the hash of the one before it, so a removed or changed entry breaks the chain, and the final
hash is in the sealed certificate. The trail is personal data kept for a legal reason: retention holds it as long as
the signed document, and an erasure request pseudonymizes the signer where the law lets the business keep the record,
never deletes the evidence of a contract
([privacy requests](../product/universal-capabilities.md#the-capabilities-that-carry-it)).

`GET .../envelopes/{envelopeId}/packet` produces the whole record in one call: the documents as sent and as signed,
the certificate, the consent each signer gave, the trail, and the deliveries.

### The completed document

The completed PDF is sealed with a digital signature in the PAdES form, by the install's **document-sealing key**,
with a trusted timestamp, so any PDF reader shows that it hasn't changed since. The key is sealed at rest and rotated
as [secrets at rest](secrets.md#sealing-a-new-kind-of-secret) sets out; a self-hosted install brings its own
certificate. Harbinger Cloud's certificate should chain to a root PDF readers trust, which means a key held in a
hardware security module and a certificate bought for it before launch; until then, the seal proves integrity but
readers name the signer as unknown.

The seal is the platform's, attesting that the document and its trail are what Harbinger recorded. It isn't any
signer's own cryptographic signature. Signatures that the law in some places asks for (a qualified electronic
signature in the EU) come from a provider that's qualified to give them, plugged into the seam.

Signed documents are written once: their file versions can't be replaced or deleted while retention holds them, and
the hash is checked on every read.

### The provider seam

Signing is one of the capabilities with a real market of outside providers, so it's
[swappable both ways](../product/universal-capabilities.md#replace-or-integrate):

- **The contract.** `documents` defines what a signing provider does: create an envelope from our model, send it,
  report each event, give a signer an embedded signing session, void it, and hand back the signed documents and its
  audit trail. Harbinger's own provider is one implementation, in `documents`. Another is a **connector**, an app
  implementing the contract over HTTP under a connector kind the core defines, as payment and tax providers are.
- **Theirs, inside ours.** A workspace that keeps another provider connects it and picks it per template or as its
  default. Everything that doesn't depend on our provider keeps working: templates, documents, envelopes in our model,
  workflows on envelope events, the timeline, reminders, the portal's list of what to sign, and the signed documents
  and their trail filed on the subject. What does depend on it degrades, explained where it shows: the signer signs on
  the provider's page (embedded in a frame, or a redirect) instead of ours, in-person signing works only if the
  provider offers it, and the trail is the provider's certificate, kept beside our own record of what we sent and
  received. Completion is confirmed from the provider's API or a verified webhook, never from a browser's redirect, and
  the signed documents are copied into `files` at once, so leaving a provider takes nothing with it.
- **Ours, used alone.** A business that runs everything else elsewhere can use Harbinger's signing by itself: the
  public API makes documents and envelopes, embedded signing sessions put our signing page in its own product,
  webhooks report each event, and the packet operation hands back the record.

An outside provider's ID for an envelope is kept as its external ID. Only Harbinger's own provider's envelopes are
metered: what another provider charges is between the business and it, as with
[payment providers](../product/pricing.md#our-promises).

### The meter

An **envelope** is counted once, when it's first sent by Harbinger's own provider, through billing's
[usage ledger](billing.md#the-usage-ledger), with the envelope's ID as its identifier, so a retry never counts twice.

- **Counted:** a sent envelope, whatever happens to it next (completed, declined, voided or expired).
- **Not counted:** drafts, reminders, resending to a recipient, copies delivered, documents made without sending, and
  envelopes sent through another provider.
- **The allowance:** 25 a month on every plan, then $0.50 an envelope on pay as you go, at any volume
  ([platform rates](../product/pricing.md#platform-rates)). No fee per seat or per signer.
- **At Free's ceiling,** sending pauses: `POST .../envelopes/{envelopeId}/send` is refused with the ceiling's error,
  which says what's paused and offers pay as you go. Drafts can still be made, envelopes already sent can still be
  signed, and every signed document and its packet stays readable and exportable.
- **Billing off:** counted, never capped, as every meter is ([the two modes](billing.md#the-two-modes)).

`documents` adds the envelope meter to `billing.Counting` when it ships.

## The tables

Every table is in its service's schema, tenant-owned, `tenant_id` leading its indexes, under forced row-level security,
except `portal.routes`.

| Table                                                                 | Kept                                                                                    |
| --------------------------------------------------------------------- | --------------------------------------------------------------------------------------- |
| `portal.submissions`                                                  | Each submission: version, answers, files, consent evidence, state, the records it made. |
| `portal.hosts`, `portal.settings`                                     | The portal's hosts (primary first), and its settings.                                   |
| `portal.extension_points`, `portal.pages`                             | The registry, and what each app registered.                                             |
| `portal.grants`                                                       | The copy of roles held: account, subject, role, from, until, authority, source event.   |
| `portal.routes`                                                       | Platform table, not tenant-owned: host or form ID to workspace, nothing else.           |
| `identity.external_accounts`, `…_sessions`, `…_codes`                 | External accounts, their sessions and codes, apart from members'.                       |
| `identity.issuers`, `identity.issuer_keys`, `identity.issuer_clients` | Each workspace's issuer, its sealed keys, its clients (the portal first).               |
| `documents.documents`                                                 | Each document: file version, hash, template version, data as rendered, subject.         |
| `documents.envelopes`, `…_recipients`, `…_fields`                     | Envelopes, their recipients and fields, the provider and its external ID.               |
| `documents.audit_trail`                                               | Append-only, hash-chained, per envelope.                                                |

## Proof

Every test against real Postgres, through the pooler in transaction mode, with two workspaces wherever there's a
tenant.

| Test                         | Shows                                                                                                                                                                                                         |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Tenancy by host              | A host or form ID of one workspace never reaches another's; an unpublished form and an unknown host are the same 404; a member's session means nothing on a portal host.                                      |
| A submission survives        | The owner's operation failing, slow, or the process killed mid-job: the submission is kept, processed once, and every record made once.                                                                       |
| Validation matches the owner | For every field type, a value the form accepts the owner accepts, and the reverse.                                                                                                                            |
| Spam                         | Each check refuses or holds as specified; nothing held is made into records; nothing is dropped without a trace.                                                                                              |
| Consent                      | A ticked box writes one ledger entry with its evidence and text version; an unticked one writes none; double opt-in stays pending until confirmed.                                                            |
| The form's principal         | A form can't write an object or field it wasn't granted; its publisher leaving doesn't widen it.                                                                                                              |
| External accounts            | An account sees only records linked to its grants, in Postgres, with the filter forgotten; an operation that doesn't declare it is 404; two workspaces' accounts with one address know nothing of each other. |
| Grants follow the app        | A role revoked in Customers removes the grant from the event; replaying the events rebuilds the same grants.                                                                                                  |
| The issuer                   | Its discovery, keys and tokens pass the OpenID Connect conformance suite in CI; keys rotate without breaking a session; the identifier never changes after the first token.                                   |
| Rendering                    | The same template and data make the same bytes; a value can't inject markup; a restricted field the caller can't read is refused; output is tagged PDF.                                                       |
| The trail                    | Every state change writes an entry; altering or removing any entry fails the chain's check; the packet holds everything listed.                                                                               |
| The seal                     | A completed PDF validates in a reader's checks; a byte changed after fails them.                                                                                                                              |
| The meter                    | One sent envelope records one event, however many signers, retries or reminders; another provider's records none; Free's ceiling pauses sending only.                                                         |
| The provider seam            | A fake provider through the contract: completion from its webhook files the signed documents; a forged redirect completes nothing.                                                                            |

## Delivery plan

Each is one pull request, with its tests. The order follows the waves: forms and documents come with wave 0's
foundation and wave 1's first apps; the portal and external accounts in wave 2
([Core and apps](../product/core-and-apps.md#sequencing)).

1. `docs(engineering): design forms, the portal and documents`: this page.
2. `feat(portal)`: the service, `portal.routes`, the edge's public routing and the form's principal; forms, versions
   and submissions with the job; spam checks and held submissions; `form.submitted`.
3. `feat(web)`: `web/portal`, its Fly app and its domain on the Public Suffix List; hosted and embedded forms.
4. `feat(portal)`: consent on forms through `messaging`, uploads through `files`.
5. `feat(documents)`: the service, templates in our document model, the typesetter as a sandboxed sidecar, documents.
6. `feat(documents)`: envelopes, recipients and fields, signing by link, consent to electronic records, the audit trail
   and its chain, the seal, the packet, and the envelope meter.
7. `feat(identity)`: external accounts, the workspace's issuer and its keys, sign-in by code, the portal as its first
   client.
8. `feat(portal)`: grants from apps' events, the record policy's clause for external principals, operations
   declaring them, the shell's pages and extension points, the preference center.
9. `feat(documents)`: signing in the portal by external account, in-person signing, reminders and expiry.
10. `feat(documents)`: the signing provider contract as a connector kind, and a test connector built on the public API
    alone.

## Decided, and when to revisit

| Question                         | Decision                                                                                                             | Revisit when                                                                                         |
| -------------------------------- | -------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Where public pages are served    | A portal domain of our own, on the Public Suffix List, or a workspace's verified domain.                             | Never cheaply: hosts and issuers are baked into what others keep.                                    |
| A deployable of its own?         | Yes, `web/portal`, apart from the app, with the app's strict policy.                                                 | The portal and the app share so much that two deployables cost more than they protect.               |
| Who keeps external accounts      | `identity`, apart from members; grants are `portal`'s.                                                               | External accounts need machinery identity's members never will.                                      |
| Who keeps documents and signing  | `documents`, a new service; `files` keeps bytes.                                                                     | Signing turns out small enough to fold into `files`.                                                 |
| How a submission becomes records | Kept first, then a job calls owners' operations as the form's principal, each call with an idempotency key.          | People need a form's records to exist before its "after" page shows.                                 |
| Spam                             | Refuse the clear cases, hold the doubtful ones for review, drop nothing silently.                                    | Held submissions become a burden most workspaces ignore.                                             |
| The issuer's identifier          | The primary portal host when its first token is issued, never moved after.                                           | Never cheaply: a client bakes it in.                                                                 |
| Self sign-up on the portal       | Off by default, a workspace's choice.                                                                                | Most workspaces turn it on.                                                                          |
| How PDFs are drawn               | Our document model, compiled to an embedded typesetter in a sandboxed sidecar.                                       | Templates people need that the model can't express without raw markup.                               |
| The seal                         | PAdES with a trusted timestamp, by the install's key; Cloud's chained to a root readers trust, bought before launch. | A law or a counterparty asking for more than a platform seal: then a qualified provider on the seam. |
| Which envelopes are metered      | Harbinger's own provider's, once each, when first sent.                                                              | Never without a change to pricing.                                                                   |

## What we follow

From the playbook, read on 2026-12-10: consent to electronic records as its own versioned record, demonstrated on the
channel the records will use, before anything relies on it; the signer's own device by default, and a handed-over
screen counting only once the copy is delivered; the evidence a signature leaves (the document as presented and its
hashes, the consent, how identity was proven, server time, device, the event trail, the certificate, delivery);
completion confirmed from a provider's API or webhook, never a redirect; signed documents kept as written, once, with
one call producing the packet; and pseudonymizing rather than erasing a contract's evidence.
