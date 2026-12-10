---
title: Core and apps
description: >-
  What every workspace gets as the core, what Harbinger's own apps add, what other people's apps add, and how a
  business assembles itself from them.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Harbinger is meant to run any business, so it can't be one product's worth of features. It's a core that every
workspace has, always, and apps installed on it: Harbinger's own (first-party apps) and other people's (third-party
apps), in one model, from one marketplace. This page decides what's core, what's an app, what Harbinger's own apps may
do that others' can't, and what a workspace starts with.

It carries [Universal capabilities](universal-capabilities.md)' line between the core and what's built on it into the
apps model. That page says what each capability is and how the core builds it; this one says where each piece of the
product sits. The marketplace itself (listings, installing, publishing) is designed in the engineering docs
(`docs/engineering/marketplace.md`), and how apps reach a workspace is [Apps, authorization and MCP](../engineering/apps.md).

![The core at the bottom, always on; foundation apps on it; first-party apps on those, in the API's process; third-party apps at the top, over the public API](diagrams/core-and-apps.svg)

## The pattern we follow

Platforms that serve every kind of developer or business, with an ecosystem around them, draw the same three lines:

- **Every account gets the loop the platform exists for**, with a free allowance of what costs money to run, metered
  past it. Nobody installs the basics.
- **The platform's own products sit beside the core**, and are where the platform charges more: usually the ones whose
  every use costs real money (compute, AI, storage), and sometimes security and governance, sold per seat or reserved
  for the top plan.
- **A marketplace carries the rest**: integrations with other systems, and tools for narrower needs, built by others
  on the same public API, events and permissions, with a verified badge for publishers the platform has checked.

Wide business platforms add one more pattern: their own apps install one at a time, from the same place others' do,
and a business starts from a set chosen for what it does.

We keep the shape and change two things. **Harbinger's own apps are apps**, listed and installed like anyone's, so the
model is one model. And **nothing is held back to charge for**: the governance controls others reserve for a top plan
(single sign-on, the audit log, SCIM) are core, and Harbinger's own apps cost nothing beyond the usage every workspace
already pays ([Pricing](#pricing-and-positioning)).

## The principle

### Three kinds of thing

| Kind                 | What it is                                                                                                                                                                     | Who makes it | Where it runs                                                    |
| -------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------ | ---------------------------------------------------------------- |
| **The core**         | The platform: what every workspace has, always on, never installed or removed.                                                                                                 | Harbinger    | The API's process, the platform in `internal/` and core services |
| **First-party apps** | Harbinger's own apps, published by the Harbinger workspace: an ordinary workspace Flagon owns, not billed. **Foundation apps** are those every workspace has, never installed. | Harbinger    | The API's process, each a service with its own schema            |
| **Third-party apps** | Anyone else's: a company's, a developer's, or one workspace's private app.                                                                                                     | Anyone else  | Their own servers, through the public API, events and extensions |

What universal-capabilities calls a **building block** is a **foundation app**, and a **module** is a **first-party
app**. A foundation app is never installed or removed: every workspace has every foundation app, and each stays out of
sight until something uses it, an app that builds on it or a member who opens it, so a workspace that only buys and
stores stock never sees leads. To the people using Harbinger it's simply how the product works; to us it's built as
an app in every way (its own service and schema, a manifest, registries it writes to, a client others call it through),
so it stays as separate from the core and from other apps as any app, and can be split out like one.

### What makes something core

The [three tests](universal-capabilities.md#what-makes-a-capability-the-cores) still decide it. A capability is the
core's when:

1. **It can be said without a domain's words.** "A record has an owner" can; "a deal has an amount" can't.
2. **More than one kind of business needs it**, and each would build it differently.
3. **It has to work across apps**: a timeline, a permission or a workflow that stops at one app's edge is broken.

Or when it's **a guarantee the platform makes** (tenancy, permissions, the audit trail, consent, metering), which no
app can be trusted to keep, however few need it today.

The apps model adds a fourth test, which settles the cases the first three leave open: **could a third party build it
on the core, as well as we could?** If the answer is no because the core is missing something, the core is missing
something: we add the capability to the core, and the app stays an app. If the answer is yes, it's an app, ours or
anyone's.

### What makes something a first-party app, and which ones are foundation apps

A first-party app is a domain: deals, cases, visits, orders. We build it ourselves when it's something many
businesses need, when it proves the core can carry a whole kind of business, or when the marketplace can't be
expected to supply it well. A foundation app is a domain-neutral object that apps in different areas need: two apps
that would otherwise each keep a customer list, a price list or a calendar of bookings, and a business would notice the
two copies. Then it's one foundation app, and both require it.

We leave to third parties what's local or someone else's: connections to particular other systems (a shipping
carrier, an ad platform, a bookkeeping system), rules that differ by country (tax filing, electronic invoicing in
each place, and payroll until we build it), and the narrow needs of one kind of business. We build the connector kinds they plug into
(a tax provider, a payment provider, a sync), and one of each ourselves where every workspace needs it on day one.

### How apps depend on each other

An app's manifest lists the apps it **requires**, each with a version range. Installing an app installs the apps it
requires (foundation apps are always there and never need installing), on one install screen that lists every app it brings and what each asks for. The rules:

- **The core never depends on an app.** It imports none, holds no client of one, and learns of apps' records only from
  their events, as [it does now](universal-capabilities.md#how-a-module-gets-the-core).
- **Dependencies point down, never in a cycle.** An app builds on foundation apps, which are always there, so an app's
  **requires** names only what it needs to be useful; an **add-on** may require the app it extends (a storefront requires orders). Validation refuses a manifest that would close a loop.
- **Peers don't call each other.** Sales and Help desk both show on a contact's timeline, link records by associations
  and react to each other's events through workflows, all through the core, with no dependency between them. What two
  apps need from each other is either the core's or a foundation app.
- **Optional dependencies light up, never break.** An app may declare apps it **works with**: when one is installed,
  the app offers more (Sales offers a quote's invoice when Invoicing is there). It reaches them only through their
  public operations and events, under scopes the install screen shows.
- **An app can't be removed while another requires it.** The screen names what requires it.
- **Removing an app turns it off and keeps its data** for a retention window (90 days by default, longer under a
  workspace's retention policy or a legal hold), then purges it. Throughout the window its data can be exported whole,
  in the same formats as any other export, without installing the app again: export reads what an app stored from the
  schemas its objects registered, never from the app's own code, so an app that's gone, or a third party's that no
  longer answers, still exports cleanly. Installing it again in the window brings everything back.

First-party apps call foundation apps through their client packages, in process, as any service calls another
([how services talk](../engineering/architecture.md#how-services-talk-to-each-other)). Third-party apps call them
through the public API, with scopes the foundation app registers.

## The core

What every workspace has, on every plan and self-hosted, always on. None of it is an app, none can be removed, and
each is designed in [Universal capabilities](universal-capabilities.md#the-capabilities).

| Area                     | The core gives every workspace                                                                                                                                              |
| ------------------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| People and access        | Sign-in, two-factor authentication, single sign-on and SCIM; workspaces, members, invitations, teams; roles and permissions by object, record and field; external accounts. |
| The data model           | Objects and custom objects, fields and their types, references, associations and link objects, numbering and external IDs, history, the trash, concurrent edits.            |
| A record's life          | The timeline, comments, mentions and notes, tasks, files and attachments, tags, owners and assignment, statuses and pipelines.                                              |
| Finding things           | Global search, text from files, search by meaning and the matching primitive, the one filter language, saved views (list, board, calendar, map, timeline).                  |
| Automation               | Events and the bus, triggers and workflows, scheduled jobs, approvals, rules and computed fields, webhooks out and in.                                                      |
| Communication            | Notifications to members; messaging on every channel, with templates, consent, suppression, frequency caps and quiet hours; lists and segments; merging; tracked events.    |
| Time, place and money    | Time zones and recurrence, business hours and availability, addresses and maps, money and currencies, quantities and units, the tax and payment contracts.                  |
| Forms, portal, documents | Public forms, the portal's shell and its domain, documents from templates, and signatures.                                                                                  |
| Data in and out          | Import and export of any object or a whole workspace, and the framework for connections and sync, with a vault for a workspace's credentials to other systems.              |
| Reporting                | Aggregates on every list, reports, dashboards and goals, and the reporting store across apps.                                                                               |
| AI                       | The MCP server, agents as principals with a workspace's policy, AI steps in workflows, retrieval through search.                                                            |
| Audit and compliance     | The security log, every record's audit trail, retention and legal hold, requests about a person's data, data residency.                                                     |
| Running it               | Locale and language, the offline sync contract and the app shell for phones, observability per workspace, metering, rate limits, sandboxes.                                 |
| Building on it           | The API, OAuth apps, installable apps, extension points and the registries, configured apps, the marketplace, and later a business's own code in a sandbox.                 |

Two things here are easy to mistake for apps:

- **Tasks, the timeline, reporting and the portal look like products**, and other platforms sell them as such. They're
  core because every app writes into them: a task from a deal, a visit and a purchase order in one list; one timeline;
  numbers across apps; one portal a customer signs in to once.
- **Configured apps are a core capability, not an app.** Packaging objects, fields, pipelines, views, workflows,
  templates and forms, and installing them, is the core's: anything an admin can configure, the core already does,
  and it must be [complete enough to express a whole app](universal-capabilities.md#coded-and-configured-modules).

## First-party apps

Each app below is Harbinger's own, and one of the businesses it serves. **Requires** lists what it builds on: foundation apps, always there, and for an add-on the app it extends;
**works with** the apps it offers more beside. Foundation apps first, then by business function. The wave is when it's
built ([Sequencing](#sequencing)).

### Foundation apps

| App            | What it is                                                                                                                                                                                      | Requires                      | Wave |
| -------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------- | ---- |
| **Contacts**   | Everyone a business talks to, people and organizations, before or without any sale: places, identifiers, profiles, duplicates and merging.                                                      | —                             | 1    |
| **Customers**  | The commercial relationship: an account, held by a person or an organization, with its billing details, payment methods, tax IDs, currency, terms and balance, and the contacts who act for it. | Contacts                      | 1    |
| **Catalog**    | What a business sells and buys: items and services, variants, units, prices and price lists.                                                                                                    | —                             | 3    |
| **Invoicing**  | Invoices, credit notes, payments through a payment provider, recurring billing, what's owed and paid.                                                                                           | Customers, Catalog            | 3    |
| **Scheduling** | Resources (people, rooms, equipment, vehicles), their availability, bookings and finding open slots.                                                                                            | —                             | 4    |
| **Inventory**  | Stock at locations (a warehouse, a shelf, a vehicle), its movements, counts, lots and serial numbers.                                                                                           | Catalog                       | 5    |
| **Time**       | Time worked against any record, timesheets and their approval, pay and bill rates.                                                                                                              | —                             | 4    |
| **Agreements** | Recurring commitments to a customer: what's provided, how often and at what price, renewals and their terms.                                                                                    | Customers, Catalog, Invoicing | 5    |
| **Employees**  | The people who work for the business, distinct from members: positions, managers, employment dates, documents.                                                                                  | —                             | 5    |
| **Inbox**      | Conversations from every channel, shared or personal, assigned and answered; members' mailboxes and calendars synced.                                                                           | Contacts                      | 2    |

**A customer is a person as often as an organization.** A business that serves households bills people, not
companies, so a customer is held by either kind of contact, and nothing in the flow assumes an organization: making a
person a customer is one step, from the contact or from the first quote, job or invoice, and a person customer needs
no roles, since its one contact holds them all. A customer keeps its places apart from its billing address (the home or
site where work happens, several of them, each with its own notes and access instructions), and a place may outlive its
customer when the people living there change. A household is a person customer with more people on it, under the same
roles as a company's: one pays, another books visits.

**A customer can have many people, each with their own access.** A customer is an account, and the contacts on it
hold roles there: its admin, who manages the rest; billing, who sees invoices and pays; authorized users, who place
orders, open cases or approve work; and read-only. One contact may act for several customers (a bookkeeper for three
clients), with a role on each. Customers owns the roles and who holds them; the core enforces them. A contact who
signs in to the portal does so as one of the core's
[external accounts](universal-capabilities.md#people-outside-the-workspace), and reaches only the records of the
customers it holds a role on, as far as that role allows, checked by the same permissions as every other record. An
app adds the roles its records need (Orders' buyer, Help desk's requester) through the registries, never a second
access model.

**Who acts, who pays and who's served can each be someone else.** A role on a customer isn't limited to the people
inside it: any contact may hold one, with what it allows, from when, until when, and on what authority, the document
behind it attached (a power of attorney, a guardian's order, a property manager's agreement, a parent for a child).
The role ends on its date or when revoked, and every act under it is recorded as done by that person on the customer's
behalf. A customer's parties are separate too: it's sold to the customer, billed to its payer (itself by default; an
insurer, a landlord, a parent company, a guardian), and served at its places, so an invoice, a quote or a visit names
each. Apps reach all of this through Customers, never a model of their own, so whatever arrangement a business meets is
a role or a party on a customer, not a new feature.

### Sales

| App           | What it is                                                                                             | Requires | Works with                    | Wave |
| ------------- | ------------------------------------------------------------------------------------------------------ | -------- | ----------------------------- | ---- |
| **Sales**     | Deals in pipelines, forecasts, quotes and proposals, logging calls and meetings.                       | Contacts | Customers, Catalog, Invoicing | 1    |
| **Outreach**  | Sequences of messages and tasks to people, stopped by a reply, under consent and frequency caps.       | Contacts | Sales, Inbox                  | 3    |
| **Contracts** | Drafting, approving and signing contracts, their obligations, renewal dates and the clauses they hold. | Contacts | Sales, Agreements             | 5    |

### Marketing

| App            | What it is                                                                                                | Requires | Works with       | Wave |
| -------------- | --------------------------------------------------------------------------------------------------------- | -------- | ---------------- | ---- |
| **Campaigns**  | Marketing email and text to segments, lead scoring, attribution from campaign to revenue.                 | Contacts | Sales, Sites     | 3    |
| **Journeys**   | Paths through many channels on tracked events: entry and exit rules, waits, decisions, best time to send. | Contacts | Campaigns        | 6    |
| **Sites**      | Pages on the workspace's own domain: landing pages, a blog, a careers page, with forms on them.           | —        | Campaigns        | 3    |
| **Gatherings** | Events people attend: registration, tickets, sessions, check-in and follow-up.                            | Contacts | Invoicing, Sites | 6    |

### Service

| App               | What it is                                                                                          | Requires                                  | Works with                    | Wave |
| ----------------- | --------------------------------------------------------------------------------------------------- | ----------------------------------------- | ----------------------------- | ---- |
| **Help desk**     | Cases from every channel, queues, service levels, macros, for customers outside or teams inside.    | Contacts, Inbox                           | Customers, Knowledge, Surveys | 2    |
| **Knowledge**     | Articles for a team or the public: a help center on the portal, procedures and handbooks inside.    | —                                         | Help desk                     | 2    |
| **Surveys**       | Questions after an interaction or on a schedule, scores over time.                                  | —                                         | Help desk, Contacts           | 4    |
| **Field service** | Work orders and visits, the dispatch board, routes, the screens people use on site, materials used. | Customers, Scheduling, Catalog, Invoicing | Inventory, Agreements         | 5    |

### Commerce

| App               | What it is                                                                         | Requires                                 | Wave |
| ----------------- | ---------------------------------------------------------------------------------- | ---------------------------------------- | ---- |
| **Orders**        | Orders from any channel, fulfilment and shipments, returns.                        | Customers, Catalog, Inventory, Invoicing | 5    |
| **Storefront**    | An add-on to Orders: a shop on the workspace's domain, a cart and checkout.        | Orders, Sites                            | 6    |
| **Point of sale** | An add-on to Orders: selling in person, on a phone or a counter, offline included. | Orders                                   | 6    |
| **Memberships**   | People who join for a time: plans, renewals, benefits and check-ins.               | Contacts, Agreements                     | 6    |

### Operations and finance

| App            | What it is                                                                                    | Requires                     | Wave |
| -------------- | --------------------------------------------------------------------------------------------- | ---------------------------- | ---- |
| **Purchasing** | Suppliers' purchase orders, receiving, suppliers' bills and their approval.                   | Contacts, Catalog, Inventory | 5    |
| **Production** | Making things: bills of materials, production orders, what's consumed and what's made.        | Catalog, Inventory           | 6    |
| **Assets**     | Equipment and other things a business keeps up: where each is, its readings, its maintenance. | —                            | 5    |
| **Rentals**    | Things or spaces let out for a time: availability, terms, schedules of charges, handover.     | Customers, Agreements        | 6    |
| **Accounting** | The ledger: accounts, double entry, periods and closing, bank reconciliation.                 | Invoicing                    | 6    |
| **Expenses**   | Claims with their receipts (read by an AI step), approval, reimbursement.                     | —                            | 4    |

### People and work

| App              | What it is                                                                                                         | Requires                    | Works with            | Wave |
| ---------------- | ------------------------------------------------------------------------------------------------------------------ | --------------------------- | --------------------- | ---- |
| **Projects**     | Projects with milestones, their tasks on boards and timelines, budgets against time and costs.                     | —                           | Time, Invoicing       | 2    |
| **Recruiting**   | Openings, the people put forward for each and their stages, interviews, offers; one's own or other organizations'. | Contacts, Scheduling        | Employees, Sites      | 5    |
| **Placements**   | An add-on to Recruiting: people placed at organizations, their time billed at a margin over their pay.             | Recruiting, Time, Invoicing | —                     | 5    |
| **Time off**     | Requests, balances and policies, and who's out when.                                                               | Employees                   | Scheduling            | 5    |
| **Shifts**       | Rosters of shifts, swaps and cover, against availability and skills.                                               | Employees, Scheduling       | Time                  | 5    |
| **Programs**     | Courses and programs people enroll in: sessions, attendance, progress and completion.                              | Contacts, Scheduling        | Invoicing             | 6    |
| **Appointments** | Booking pages, the services offered, reminders and deposits, one-to-one or in groups.                              | Contacts, Scheduling        | Catalog, Invoicing    | 4    |
| **Inspections**  | Checklists done on site or on a schedule, with photos, signatures and what they found.                             | —                           | Assets, Field service | 4    |
| **Giving**       | Gifts and pledges from supporters, campaigns for them, and receipts.                                               | Contacts                    | Campaigns, Invoicing  | 6    |

**Payroll** is a first-party app for later, not the first waves: what it computes is law that differs by country and
region, and it moves money. Until it's built, Time and Employees export to payroll systems through a connector kind,
and third parties' payroll apps work the same way after it is. So it stays possible, the core keeps what payroll will
lean on:

- **Effective dating:** a field's value as of a date, so a pay rate or a tax setting changes from a day without
  rewriting the past, and a run can be computed again as of any day.
- **Runs that are never edited:** a finalized run, like a posted ledger entry, is only ever reversed or corrected by
  another, through the same immutable history as every record.
- **Rules as versioned data:** each jurisdiction's tables and rules a package of configuration, versioned and dated,
  updatable without a release and testable against published examples, so one engine serves every place we take on.
- **Restricted and encrypted fields:** identifiers like a person's tax number encrypted at rest under the platform's
  key ring, and seen only by those a field permission allows, every read in the audit trail.
- **Money movement through the payment contract:** paying people goes through a payments provider behind the core's
  payment contract; Harbinger never holds the money.
- **A service of its own:** payroll's load comes in runs at period end, which is why it would be its own service,
  split out when its runs call for it.

Most of these apps are mostly configuration: objects, fields, pipelines, views, forms and workflows. Each is coded
only where configuration can't say it: the dispatch board's route solver, the ledger's double entry, a journey's engine
at volume, a match's ranking. If an app comes out large, the core is missing something
([the check](universal-capabilities.md#assembling-the-archetypes)).

## What first-party apps may do that others can't

One model, and as close to parity as we can keep it. Every difference below is a choice about where code runs or whom
a workspace already trusts, never a capability withheld from others to favour our own.

| What                                                     | First-party apps                                                                                                         | Third-party apps                                                                                                                                                               |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Where they run                                           | In the API's process, each a service with its own schema in Harbinger's Postgres, tenant-isolated by row-level security. | On their own servers. They keep their data there, or in the core's custom objects through the API. Later, a sandboxed runtime of ours, the one a business's own code will use. |
| How they reach the core                                  | The core's client packages, in process, against the same contracts.                                                      | The public API, MCP and webhooks.                                                                                                                                              |
| What they may do                                         | Only what their manifest declares, through scopes, events and extension points in the registries.                        | The same: scopes, events and extension points, the same registries.                                                                                                            |
| Registering scopes, events, objects and extension points | Under their own namespace (`sales.deals:read`, `sales.deal.won`, `sales.deal.panel`).                                    | The same, under their app's slug, so other apps can build on theirs.                                                                                                           |
| Their pages                                              | Drawn natively in the product, from their objects' schemas and our own components.                                       | Their objects drawn natively from their schemas, the same way; anything else in sandboxed frames at extension points, in chrome naming them.                                   |
| Their publisher                                          | The Harbinger workspace, Flagon's own and not billed, a verified publisher on Harbinger's domain.                        | Their own workspace; verified when they pass the same check we hold ourselves to.                                                                                              |
| Installing                                               | The same install screen, the same log entries, an owner or admin's choice.                                               | The same.                                                                                                                                                                      |
| Versions                                                 | Ship with the platform: every workspace runs the version the binary carries, migrated forward-only.                      | Each version published, and an upgrade that asks for more waits for an owner or admin to accept it.                                                                            |
| In a starting bundle                                     | Yes.                                                                                                                     | Not in the bundles offered at sign-up; in any bundle someone publishes in the marketplace.                                                                                     |
| Sending to people outside                                | Only through messaging, past consent and frequency caps.                                                                 | The same: no app has a way around it.                                                                                                                                          |
| Metering                                                 | Counted at the core's chokepoints. No app adds a meter of its own.                                                       | The same for what they do in Harbinger; what they charge for their own service is theirs.                                                                                      |
| The license                                              | MIT, in this repository, in every self-hosted installation.                                                              | Theirs.                                                                                                                                                                        |

What we hold ourselves to, so parity is real rather than claimed:

- **No public capability rests on an internal endpoint.** A first-party app may use internal endpoints only for what
  the platform itself does (proving a token, checking a reference against the directory). Anything a first-party app
  does for a person, a public operation also does.
- **Extension points are public from the day they exist.** When a first-party app adds one for itself, a third party
  can use it too.
- **The marketplace ranks first-party apps by the same rules as everyone's**, and labels them "by Harbinger", never
  above others for being ours.
- **At least one first-party app is built as a configured app, and one connector as a third-party app would be**, on
  the public API alone ([Sequencing](#sequencing)). If we can't build them that way, nobody can.

## What a workspace sees

### On sign-up

A new workspace has the core, and nothing installed. Making it ends with one optional step: **what will you use
Harbinger for?** It offers a handful of starting bundles, by what the business does, and "start from the core" beside
them as an equal choice. Nothing is preselected, and skipping it is starting from the core.

A workspace that starts from the core isn't empty: custom objects, pipelines, views, tasks, forms, workflows and
reports are all there. Its home says what the core does and offers the marketplace.

### Bundles

A **bundle** is a configured app whose requirements are other apps: installing it installs them, and adds the
configuration that makes them one product for a kind of business (fields, pipelines, views, workflows, a dashboard).
After that each app is on its own: removing the bundle's configuration leaves the apps, and any app can be removed
when nothing requires it. Bundles are listed in the marketplace like any app, so anyone can publish one.

Universal-capabilities' [archetypes](universal-capabilities.md#the-archetypes) become the first bundles, with others
for the breadth Harbinger is for:

| Bundle                    | For                                                 | Its apps                                                                                         |
| ------------------------- | --------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| **CRM**                   | Selling to customers, shaped to the business        | Contacts, Customers, Inbox, Sales                                                                |
| **Marketing and sales**   | The CRM, with marketing that brings the leads       | Contacts, Customers, Inbox, Sales, Outreach, Campaigns, Sites                                    |
| **Customer journeys**     | Reaching people across channels on what they do     | Contacts, Campaigns, Journeys                                                                    |
| **Service desk**          | Answering customers, or a team's internal requests  | Contacts, Inbox, Help desk, Knowledge, Surveys                                                   |
| **Field service**         | Work done at the customer's place, recurring or not | Contacts, Customers, Inbox, Catalog, Invoicing, Scheduling, Inventory, Agreements, Field service |
| **Appointments**          | A business people book time with                    | Contacts, Customers, Inbox, Catalog, Invoicing, Scheduling, Appointments                         |
| **Services and projects** | Selling time and delivering work                    | Contacts, Customers, Sales, Projects, Time, Invoicing                                            |
| **Operations**            | Buying, holding, selling and accounting for goods   | Contacts, Customers, Catalog, Inventory, Invoicing, Orders, Purchasing, Accounting               |
| **Shop**                  | Selling online and in person                        | Contacts, Customers, Catalog, Inventory, Invoicing, Orders, Storefront, Point of sale            |
| **Placement**             | Filling openings from a pool of people              | Contacts, Inbox, Scheduling, Time, Invoicing, Recruiting, Placements                             |
| **Team**                  | Running the people side of any business             | Employees, Time off, Shifts, Expenses, Knowledge                                                 |

A business that changes adds apps rather than moving to other software: a service desk that starts selling adds Sales;
a shop that starts doing repairs adds Field service. That's what breadth means here.

## Pricing and positioning

**First-party apps cost nothing beyond usage.** Every one is in every workspace's marketplace, on Free and pay as you
go, and in every self-hosted installation. What an app does is counted by the core's meters (records, files, requests,
automation runs, messages, AI), at [the printed rates](pricing.md); no app has a price, a seat or a meter of its own.

That follows from what we've already promised: [no gated features](positioning.md#no-gated-features), and every
feature on every plan. An app of ours sold separately would be a feature held back, whatever we called it. So where
other platforms charge for their own add-ons (AI, compute, security), we meter: AI at pass-through, compute as the
meter it runs under. An app that needs a new kind of cost (a route solver's compute, a channel's per-message fee) gets
a meter through a change to pricing, applied to everyone who uses it the same way, never a price on the app.

**Third-party apps may charge.** What they charge, and whether through Harbinger's bill, is the marketplace's design.
Whatever they charge, a third-party app can't unlock a Harbinger feature, because there's none to unlock.

For positioning:

- **Lead with breadth through apps:** one core, the apps a business needs, more when it changes. The bundles are how
  the site shows it, by the pattern a business runs, never an industry.
- **Say plainly that Harbinger's apps are free to install,** and the bill is usage. It's the clearest form of "every
  feature on every plan".
- **Don't sell an archetype as a product before its apps exist.** A bundle is listed when its apps are; until then, the
  site says what can be built on the core.

## Sequencing

[Universal capabilities' sequence](universal-capabilities.md#sequencing) holds: the foundation first, since every app
needs it on its first day. Its "modules on and off" step becomes **installing first-party apps**: the registry for
first-party apps, the install screen, requirements and removal, ahead of installable third-party apps
([phase 2](../engineering/apps.md#what-ships-when)).

Then first-party apps in waves, each proving something about the core before the next leans on it:

1. **Contacts, Customers and Sales: the CRM bundle.** The archetype that's most the core. If Sales is large, the core is too small.
2. **Inbox, Help desk, Knowledge and Projects.** Messaging's first channel end to end, the portal's first pages, and
   **Projects built as a configured app**, proving the core can carry an app with no code.
3. **Catalog, Invoicing, Campaigns, Outreach and Sites.** Money, documents, payments, consent at marketing volume, and
   the first connectors: a payment provider, and one sync **built on the public API alone**, as a third party would.
4. **Scheduling, Time, Appointments, Surveys, Expenses and Inspections.** Time and availability, and the apps that
   need little else.
5. **The first big archetype**, whichever [goes first](../engineering/open-work.md#which-archetype-goes-first): Field
   service with Inventory and Agreements, or Recruiting and Placements; then Orders, Purchasing, Assets, Employees,
   Time off, Shifts and Contracts.
6. **Everything that waits on later core**: Journeys and Gatherings (tracked events), Accounting, Production, Rentals,
   Storefront, Point of sale (offline), Memberships, Programs and Giving.

Third-party apps install alongside the waves once installable apps ship (phase 2), and register their own namespaces
and hosted UI extensions in phase 3.

## Decided, and when to revisit

The owner settled each of these on 2026-12-09; the page above is written to them.

| Decision                                                                           | Decided                                                                                                                                                                                                                                                                                                                                        | What would change it                                                                                               |
| ---------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------ |
| What building blocks are called now                                                | **Foundation apps**: always available in every workspace, never installed, out of sight until used; built as apps underneath.                                                                                                                                                                                                                  | A name that tests better with people setting up a workspace.                                                       |
| Are the people a business deals with core, or the Contacts app?                    | **A foundation app**: always there, out of sight until used, so a workspace that only buys and stores stock never sees leads.                                                                                                                                                                                                                  | Nearly every workspace ends up installing it: then it's core in all but name, so make it core.                     |
| Are contacts and customers one thing?                                              | **No: two foundation apps.** A contact is anyone the business talks to (the Inbox, Campaigns, a lead); a customer is the commercial relationship that's billed, usually an organization, with its contacts. Apps that sell, bill or serve under terms require Customers; apps that only talk require Contacts. Suppliers are Purchasing's own. | Most workspaces using one never use the other: then fold them back together.                                       |
| How do several people act for one customer?                                        | **Roles on the customer**: admin, billing, authorized user, read-only, and apps' own, held by its contacts, one contact on several customers if need be. The portal signs them in as the core's external accounts and the core's permissions enforce the roles.                                                                                | A customer needing its own hierarchy (divisions, sites, cost centres): then customers nest, still under one model. |
| Can someone outside a customer act or pay for it?                                  | **Yes, as a role or a party.** Any contact may hold a role with an authority, dates and its document (power of attorney, guardian, manager); payer and places are parties of their own, each defaulting to the customer.                                                                                                                       | An arrangement that a role with an authority and dates can't express.                                              |
| What a new workspace starts with                                                   | **The core only**, with an optional step offering bundles and "start from the core" as equals, nothing preselected.                                                                                                                                                                                                                            | Most new workspaces skip the step and leave without installing anything.                                           |
| Do first-party apps cost anything beyond usage?                                    | **No.** No price, seat or meter on any app; new costs become meters for everyone.                                                                                                                                                                                                                                                              | Never cheaply: it's what "no gated features" means.                                                                |
| May an app require another that isn't a foundation app?                            | **Only as an add-on to the app it extends** (Storefront on Orders). Peers integrate through the core and optional dependencies, never by requiring each other.                                                                                                                                                                                 | Two peers keep needing each other: what they share should become a foundation app.                                 |
| May third parties register their own scopes, events, objects and extension points? | **Yes**, under their app's slug, with hosted UI extensions in phase 3, so others can build on their apps.                                                                                                                                                                                                                                      | A namespace abused in a way review can't catch.                                                                    |
| Do first-party apps keep native pages?                                             | **Yes, the one lasting difference**: everyone's objects draw natively from their schemas; third parties' custom screens stay in sandboxed frames.                                                                                                                                                                                              | A framework that lets third-party screens run natively without trusting their code.                                |
| Do we run third parties' code?                                                     | **Later**, in one sandboxed runtime shared with a business's own code, so it's built once; until then, third parties run on their own servers.                                                                                                                                                                                                 | Businesses asking that an app's data never leave Harbinger, or residency requiring it.                             |
| What we leave to the marketplace                                                   | **What's local or someone else's**: particular other systems, tax filing and electronic invoicing by country, and payroll until our own; the core keeps what payroll needs (effective dating, immutable runs, rules as data, encrypted fields). We build the connector kinds, and one of each that every workspace needs.                      | A gap the marketplace doesn't fill, that many workspaces need.                                                     |
| What removing an app does to its data                                              | **Turns it off and keeps it** for a retention window (90 days by default; longer under a retention policy or legal hold), exportable whole without the app, then purges it.                                                                                                                                                                    | A business needing data gone at once: a purge on request, as erasure already is.                                   |
| Versions of first-party apps                                                       | **They track the platform**: one version, the binary's, forward-only migrations.                                                                                                                                                                                                                                                               | A first-party app changing in a way some workspaces must opt into.                                                 |
