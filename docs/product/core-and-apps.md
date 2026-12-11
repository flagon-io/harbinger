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
([The marketplace](../engineering/marketplace.md)), and how apps reach a workspace is [Apps, authorization and MCP](../engineering/apps.md).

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

A foundation app is never installed or removed: every workspace has every foundation app, it's never listed among
the apps a workspace finds and installs, and each stays out of sight until something uses it, an app that builds on it or a member who opens it, so a workspace that only buys and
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
  their events, as [it does now](universal-capabilities.md#how-an-app-gets-the-core).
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

### How far along an app is

Each of Harbinger's own apps is in one of three stages, written once in the catalog (`services/apps/catalog.go`, its
stages' words in `roadmap.go`) and shown wherever the app is: on the public site, in the Marketplace and on its
install screen.

| Stage              | What it means                                                                                         | Installing it                                                                           | Its badge                      |
| ------------------ | ----------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------- | ------------------------------ |
| **Planned**        | On the roadmap, not committed: designed, not built or scheduled, and it may change before it's built. | Refused, until it's in development. A planned foundation app isn't on in any workspace. | On the roadmap · not committed |
| **In development** | Its services and pages are real and work once installed; more is coming.                              | Allowed.                                                                                | In development                 |
| **Available**      | Finished: it does everything its listing says.                                                        | Allowed.                                                                                | None                           |

Every app in the catalog has a paragraph saying what it does (`roadmap.go`), and one that isn't finished names the
integrations a workspace can use meanwhile: connectors' slugs in the connectors' registry (`services/connectors`), whose
copy (`web/config/connectors.json`) the catalog's test checks each against, so a name that's gone fails the build. A
planned app's say "Until then, use", an app's in development "Works with". The public site lists them by name; the
Marketplace's cards in a line; the install screen links each to its row in the workspace's integrations (a calendar, a
member's own, in their connected accounts). A connector that isn't built yet either is marked coming, and a planned app
with nothing to use meanwhile names none rather than a stretch. The web apps read all of it from `web/config/roadmap.json`,
apart from the catalog's copy, which client code on every workspace page carries.

A bundle installs its apps that aren't planned and names the planned ones as coming, left out until they're built; a
bundle whose apps are all planned is itself planned. An app installed before it went back to planned stays installed,
with its data. Nothing is available yet: every app that does something is in development.

## The core

What every workspace has, on every plan and self-hosted, always on. None of it is an app, none can be removed, and
each is designed in [Universal capabilities](universal-capabilities.md#the-capabilities).

| Area                     | The core gives every workspace                                                                                                                                                                                                                                                                                                                       |
| ------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| People and access        | Sign-in, two-factor authentication, single sign-on and SCIM; workspaces, members, invitations, teams; roles and permissions by object, record and field; external accounts.                                                                                                                                                                          |
| The data model           | Objects and custom objects, fields and their types, references, associations and link objects, numbering and external IDs, history, the trash, concurrent edits.                                                                                                                                                                                     |
| A record's life          | The timeline, comments, mentions and notes, tasks, files and attachments, tags, owners and assignment, statuses and pipelines.                                                                                                                                                                                                                       |
| Finding things           | Global search, text from files, search by meaning and the matching primitive, the one filter language, saved views (list, board, calendar, map, timeline).                                                                                                                                                                                           |
| Automation               | Events and the bus, triggers and workflows, scheduled jobs, approvals, rules and computed fields, webhooks out and in.                                                                                                                                                                                                                               |
| Communication            | Notifications to members; messaging on every channel, with templates, the consent ledger, and the contact gate's suppression, frequency caps and quiet hours; lists and segments; merging; tracked events.                                                                                                                                           |
| Time, place and money    | Time zones and recurrence, business hours and availability, shared calendars, calendars per place, disruptions and place rules, addresses and maps, money and currencies, quantities and units, the tax and payment contracts.                                                                                                                       |
| Forms, portal, documents | Public forms, the portal's shell and its domain, documents from templates, and signatures.                                                                                                                                                                                                                                                           |
| Data in and out          | Import and export of any object or a whole workspace, and the framework for connections and sync, with a vault for a workspace's credentials to other systems.                                                                                                                                                                                       |
| Reporting                | Aggregates on every list, reports, dashboards and goals, and the reporting store across apps.                                                                                                                                                                                                                                                        |
| AI                       | The MCP server, agents as principals with a workspace's policy, AI steps in workflows, retrieval through search.                                                                                                                                                                                                                                     |
| Audit and compliance     | The security log, every record's audit trail, retention and legal hold, privacy requests, data residency; [compliance by default](universal-capabilities.md#compliance-by-default): jurisdiction rules as data, the consent manager for public pages, the agreements deadline engine, AI disclosure and the decision log, free export and switching. |
| Running it               | Locale and language, the offline sync contract and the app shell for phones, observability per workspace, metering, rate limits, sandboxes.                                                                                                                                                                                                          |
| Building on it           | The API, OAuth apps, installable apps, extension points and the registries, configured apps, the marketplace, and later a business's own code in a sandbox.                                                                                                                                                                                          |

Two things here are easy to mistake for apps:

- **Tasks, the timeline, reporting and the portal look like products**, and other platforms sell them as such. They're
  core because every app writes into them: a task from a deal, a visit and a purchase order in one list; one timeline;
  numbers across apps; one portal a customer signs in to once.
- **Configured apps are a core capability, not an app.** Packaging objects, fields, pipelines, views, workflows,
  templates and forms, and installing them, is the core's: anything an admin can configure, the core already does,
  and it must be [complete enough to express a whole app](universal-capabilities.md#coded-and-configured-apps).

## First-party apps

Each app below is Harbinger's own, and one of the businesses it serves. **Requires** lists what it builds on: foundation apps, always there, and for an add-on the app it extends;
**works with** the apps it offers more beside. Foundation apps first, then by business function. The wave is when it's
built ([Sequencing](#sequencing)).

### Foundation apps

| App            | What it is                                                                                                                                                                                                                                                                                                                                                     | Requires                      | Wave |
| -------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------- | ---- |
| **Contacts**   | Everyone a business talks to, people and organizations, before or without any sale: places, identifiers, profiles, duplicates and merging.                                                                                                                                                                                                                     | —                             | 1    |
| **Customers**  | The commercial relationship: an account, held by a person or an organization, with its billing details, payment methods, tax IDs, currency, terms and balance, and the contacts who act for it.                                                                                                                                                                | Contacts                      | 1    |
| **Inbox**      | Conversations from every channel, shared or personal, assigned and answered. Email at three optional levels: members' own mailboxes and calendars synced; mail received at the workspace's verified domain, with shared addresses and each member's own; later, perhaps, a full mailbox host ([email in Inbox](universal-capabilities.md#messaging-channels)). | Contacts                      | 1, 2 |
| **Catalog**    | What a business sells and buys: items and services, variants and options, units, prices, price lists and price books.                                                                                                                                                                                                                                          | —                             | 2    |
| **Invoicing**  | Invoices, credit notes, payments through a payment provider (cards on file, holds, deposits), recurring billing, what's owed and paid.                                                                                                                                                                                                                         | Customers, Catalog            | 2    |
| **Checkout**   | One cart for any app's lines: tax, discounts, stored value, deposits and holds, payment, then the order or invoice ([Checkout](universal-capabilities.md#checkout)).                                                                                                                                                                                           | Customers, Catalog, Invoicing | 2    |
| **Scheduling** | Typed resources and their capacity, availability, bookings of every shape and finding open slots, against the free/busy of every one of the core's [shared calendars](universal-capabilities.md#shared-calendars) ([the vertical kit](universal-capabilities.md#capacity-and-multi-resource-booking)).                                                         | —                             | 2    |
| **Time**       | Time worked against any record, timesheets and their approval, pay and bill rates, and the pay rules over them.                                                                                                                                                                                                                                                | —                             | 2    |
| **Inventory**  | Stock at locations (a warehouse, a shelf, a vehicle), its movements, counts, lots and serial numbers.                                                                                                                                                                                                                                                          | Catalog                       | 3    |
| **Agreements** | Recurring commitments to a customer: what's provided, how often and at what price, renewals and their terms.                                                                                                                                                                                                                                                   | Customers, Catalog, Invoicing | 3    |
| **Employees**  | The people who work for the business, distinct from members: positions, managers, employment dates, documents.                                                                                                                                                                                                                                                 | —                             | 5    |

Checkout may be a small foundation app of its own or part of Invoicing; its design settles which, and the table
shows it apart because apps reach it apart.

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

**Customers nest.** A customer may have a parent customer: a client, its divisions, their cost centres, as deep as an
organization runs. Each level is a customer under the same model, with its own roles, parties, places and terms,
inheriting what it doesn't set, and a role held on a parent reaches the customers under it. Invoicing bills along it:
one consolidated invoice across a parent's customers, grouped by purchase order, cost centre or period, and a remit-to
on each invoice, so a business that sells its invoices to a factor sends payment where the factor says.

**One organization, many roles.** An organization in Contacts is one record whether it's a customer, a supplier, a
vendor or a partner, or several at once: each is a role on it. Purchasing, Agreements, Invoicing and Contacts share it,
and no app keeps a vendor table of its own. It lands before Purchasing ships, in wave 5.

**Money records carry an entity.** A workspace may run several legal entities (a company and its subsidiaries, a
business in two countries), as many as it has, at no cost per entity. Every record that holds money (an invoice, a
payment, a bill, a time entry's rates, a ledger entry) names the entity it belongs to from the first one stored, so
consolidation across entities is a report later, never a migration.

### Sales

| App           | What it is                                                                                             | Requires | Works with                    | Wave |
| ------------- | ------------------------------------------------------------------------------------------------------ | -------- | ----------------------------- | ---- |
| **Sales**     | Deals in pipelines, forecasts, quotes and proposals, logging calls and meetings.                       | Contacts | Customers, Catalog, Invoicing | 1    |
| **Outreach**  | Sequences of messages and tasks to people, stopped by a reply, under consent and frequency caps.       | Contacts | Sales, Inbox                  | 5    |
| **Contracts** | Drafting, approving and signing contracts, their obligations, renewal dates and the clauses they hold. | Contacts | Sales, Agreements             | 6    |

### Marketing

| App            | What it is                                                                                                | Requires | Works with       | Wave |
| -------------- | --------------------------------------------------------------------------------------------------------- | -------- | ---------------- | ---- |
| **Campaigns**  | Marketing email and text to segments, lead scoring, attribution from campaign to revenue.                 | Contacts | Sales, Sites     | 5    |
| **Journeys**   | Paths through many channels on tracked events: entry and exit rules, waits, decisions, best time to send. | Contacts | Campaigns        | 6    |
| **Sites**      | Pages on the workspace's own domain: landing pages, a blog, a careers page, with forms on them.           | —        | Campaigns        | 5    |
| **Gatherings** | Events people attend: registration, tickets, sessions, check-in and follow-up.                            | Contacts | Invoicing, Sites | 7    |

### Service

| App               | What it is                                                                                                                                                                                                                                                                                   | Requires                                  | Works with                             | Wave |
| ----------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------- | -------------------------------------- | ---- |
| **Help desk**     | Cases from every channel, queues, service levels, macros, for customers outside or teams inside.                                                                                                                                                                                             | Contacts, Inbox                           | Customers, Knowledge, Surveys          | 2    |
| **Knowledge**     | A workspace's own docs: a knowledge base for a team or the public, procedures and handbooks inside, pages on the portal.                                                                                                                                                                     | —                                         | Help desk                              | 2    |
| **Surveys**       | Questions after an interaction or on a schedule, scores over time.                                                                                                                                                                                                                           | —                                         | Help desk, Contacts                    | 5    |
| **Field service** | Work orders and visits, the dispatch board, routes, the screens people use on site, materials used.                                                                                                                                                                                          | Customers, Scheduling, Catalog, Invoicing | Inventory, Agreements, Assets, Routing | 3    |
| **Routing**       | Harbinger's routing engine: territories and their days, technicians' routes and assignments, planned and re-planned under each office's policy; used by Field service, or on its own beside another field-service system through a connector ([routing](universal-capabilities.md#routing)). | Scheduling                                | Field service                          | 3    |

### Commerce

| App               | What it is                                                                                       | Requires                                 | Wave |
| ----------------- | ------------------------------------------------------------------------------------------------ | ---------------------------------------- | ---- |
| **Orders**        | Orders from any channel, fulfilment and shipments, returns.                                      | Customers, Catalog, Inventory, Invoicing | 5    |
| **Storefront**    | An add-on to Orders: a shop on the workspace's domain, with themes, shipping and sales channels. | Orders, Sites                            | 7    |
| **Point of sale** | An add-on to Orders: selling in person, on a phone or a counter, offline included.               | Orders                                   | 7    |
| **Memberships**   | People who join for a time: plans, renewals, benefits and check-ins, drawing on stored value.    | Contacts, Agreements                     | 7    |

**How far commerce goes, and in what order.** A back office for a business whose store runs elsewhere (its catalog,
orders, stock and customers, synced from the store through a connector) comes before a full Storefront, since most
businesses that sell online already have a store. Two fees we never charge: one for using another payment provider
than ours, and one per order on a subscription. And three kinds of system we leave to others, reaching them through
connectors only: restaurant reservations, full lodging systems, and marketplaces that list venues.

### Operations and finance

| App            | What it is                                                                                                                         | Requires                     | Wave |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------- | ---------------------------- | ---- |
| **Purchasing** | Suppliers' purchase orders, receiving, suppliers' bills and their approval.                                                        | Contacts, Catalog, Inventory | 5    |
| **Production** | Making things: bills of materials, production orders, what's consumed and what's made.                                             | Catalog, Inventory           | 6    |
| **Assets**     | Equipment a business keeps up, its own or at a customer's place: where each is, its readings, its maintenance and service history. | —                            | 3    |
| **Rentals**    | Things or spaces let out for a time: availability, terms, schedules of charges, handover.                                          | Customers, Agreements        | 4    |
| **Accounting** | The ledger: accounts, double entry, periods and closing, bank feeds and reconciliation, trust accounting.                          | Invoicing                    | 6    |
| **Expenses**   | Claims with their receipts (read by an AI step), approval, reimbursement.                                                          | —                            | 5    |

### People and work

| App              | What it is                                                                                                         | Requires                    | Works with            | Wave |
| ---------------- | ------------------------------------------------------------------------------------------------------------------ | --------------------------- | --------------------- | ---- |
| **Projects**     | Projects with milestones, their tasks on boards and timelines, budgets against time and costs.                     | —                           | Time, Invoicing       | 1    |
| **Recruiting**   | Openings, the people put forward for each and their stages, interviews, offers; one's own or other organizations'. | Contacts, Scheduling        | Employees, Sites      | 4    |
| **Placements**   | An add-on to Recruiting: people placed at organizations, their time billed at a margin over their pay.             | Recruiting, Time, Invoicing | —                     | 4    |
| **Time off**     | Requests, balances and policies, and who's out when.                                                               | Employees                   | Scheduling            | 5    |
| **Shifts**       | Rosters of shifts, swaps and cover, against availability and skills.                                               | Employees, Scheduling       | Time                  | 5    |
| **Programs**     | Courses and programs people enroll in: sessions, attendance, progress and completion.                              | Contacts, Scheduling        | Invoicing             | 7    |
| **Appointments** | Booking pages, the services offered, reminders and deposits, one-to-one or in groups.                              | Contacts, Scheduling        | Catalog, Invoicing    | 2    |
| **Inspections**  | Checklists done on site or on a schedule, with photos, signatures and what they found.                             | —                           | Assets, Field service | 3    |
| **Giving**       | Gifts and pledges from supporters, campaigns for them, and receipts.                                               | Contacts                    | Campaigns, Invoicing  | 7    |
| **Recognition**  | Members recognizing each other for the business's values, points from managers' budgets, rewards, milestones.      | Employees                   | Catalog, Checkout     | 6    |

Recruiting and Placements come in wave 4, after field operations, and take wave 3 in field operations' place only if
a business filling openings from a pool of people commits as a design partner ([Sequencing](#sequencing)). **Recruiting is one app for hiring for oneself and for
clients**: whose opening it is decides the rest. An opening of the workspace's own adds a requisition approved before
it opens, a hiring team who see only their openings, scorecards and interview kits, panel interviews scheduled
together, an offer approved before it's made, referrals from members, and a hire that becomes an employee in Employees,
with their onboarding. A client's opening goes through Placements. What placement settles beyond that is in
[Universal capabilities](universal-capabilities.md#placement).

**Recognition** is how a business thanks its people. A member recognizes another, or a team, for one of the
business's values, with points from their allowance or a manager's budget; others react and add to it; milestones
(work anniversaries, birthdays) are recognized on the day; programs run nominations for awards, approved before
they're given; and points are spent on rewards: gift cards, merchandise, the business's own goods, a donation. It's
mostly configuration on the core: the recognition is a record with [reactions and comments](universal-capabilities.md#comments-mentions-and-notes),
points and budgets are [stored value](universal-capabilities.md#stored-value-and-entitlements), milestones are
[workflows](universal-capabilities.md#automation) on Employees' dates, nominations are forms and approvals, and the
numbers are reporting. What's coded is redemption: rewards fulfilled through a provider behind a connector kind,
[swappable both ways](universal-capabilities.md#replace-or-integrate), with points' worth in each currency and what's
taxable sent to payroll. Recognizing from a chat app, and people synced from an HR system, are connectors. It waits on
Employees, the ledger, workflows, approvals, notifications and reporting.

**Payroll** is a first-party app for wave 7: what it computes is law that differs by country and region, and it moves
money. Until it's built, Time and Employees export to payroll systems through a connector kind, and third parties'
payroll apps work the same way after it is. Placement, which pays the people it places, gets payroll embedded from a
partner in wave 4, behind the payment contract, Harbinger never holding the money. So it stays possible, the core keeps
what payroll will lean on:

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
only where configuration can't say it: the dispatch board, Routing's solver, the ledger's double entry, a journey's engine
at volume, a match's ranking. If an app comes out large, the core is missing something
([the check](universal-capabilities.md#assembling-the-archetypes)).

## The vertical kit

Most kinds of business differ from each other in a handful of shapes that come back again and again: something of the
customer's that's served, a booking that holds more than one thing, a rule that must hold before anyone's booked.
Built once, in the core and the foundation apps, those shapes let a business of almost any kind be assembled as a
bundle of configuration. That's the **vertical kit**: eight primitives, each passing the core's tests (no domain's
words, needed by several archetypes, working across apps), each designed in
[Universal capabilities](universal-capabilities.md#the-vertical-kit).

| Primitive                                                                                            | What it gives every app                                                                                                     |
| ---------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| [A customer's things](universal-capabilities.md#a-customers-things)                                  | Any object marked as belonging to a customer, with its own timeline, files and requirements, named as what's served.        |
| [Capacity and multi-resource booking](universal-capabilities.md#capacity-and-multi-resource-booking) | Scheduling for every shape of booking: typed resources, pools, dependencies, stays, sessions, rentals, never double-booked. |
| [Requirements and eligibility](universal-capabilities.md#requirements-and-eligibility)               | Declarative rules that block or flag a booking, enrollment or assignment, on expiring, verified documents.                  |
| [Presence](universal-capabilities.md#presence)                                                       | Check-in and check-out, who dropped off and who picked up, a kiosk mode, labels, a live view of who's here.                 |
| [Stored value and entitlements](universal-capabilities.md#stored-value-and-entitlements)             | One ledger per customer of credits, passes, packs, gift cards and balances, redeemed against bookings and invoices.         |
| [Updates to the customer](universal-capabilities.md#updates-to-the-customer)                         | A curated feed per customer's thing (photos, notes, reports) on the portal and through messaging, under consent.            |
| [Capacity tied to staffing](universal-capabilities.md#capacity-tied-to-staffing)                     | Rules relating who's on shift to what's booked or present, with alerts.                                                     |
| [Annotated plans and images](universal-capabilities.md#annotated-plans-and-images)                   | A field type: an image, a document or a floor plan with pins, shapes and measurements, each pin linked to a record.         |

**Checkout** joins them, as a foundation app ([Checkout](universal-capabilities.md#checkout)): any app registers the
lines it sells, and one cart takes them all.

What still needs code after the kit is connectors and small apps, never the core: solvers (routes, assigning people),
licensed data, hardware (door and gate access, label printers, card terminals) and regulatory filings. Hardware and
licensed data are connector kinds only. Content inside a structure is the business's or a partner's: we build price
books and their importers, never the prices in them.

The test of the kit, at the end of wave 2, is someone outside the core team building a bundle from public
configuration alone.

## What first-party apps may do that others can't

One model, and as close to parity as we can keep it. Every difference below is a choice about where code runs or whom
a workspace already trusts, never a capability withheld from others to favour our own.

| What                                                     | First-party apps                                                                                                                                                                                                           | Third-party apps                                                                                                                                                               |
| -------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Where they run                                           | In the API's process, each a service with its own schema in Harbinger's Postgres, tenant-isolated by row-level security.                                                                                                   | On their own servers. They keep their data there, or in the core's custom objects through the API. Later, a sandboxed runtime of ours, the one a business's own code will use. |
| How they reach the core                                  | The core's client packages, in process, against the same contracts.                                                                                                                                                        | The public API, MCP and webhooks.                                                                                                                                              |
| What they may do                                         | Only what their manifest declares, through scopes, events and extension points in the registries.                                                                                                                          | The same: scopes, events and extension points, the same registries.                                                                                                            |
| Registering scopes, events, objects and extension points | Under their own namespace (`sales.deals:read`, `sales.deal.won`, `sales.deal.panel`).                                                                                                                                      | The same, under their app's slug, so other apps can build on theirs.                                                                                                           |
| Their paths in the API                                   | Flat, with no app in them (`/workspaces/{workspaceId}/deals`), each top-level name given to the app's service once in `httpapi.Resources`, so two apps never claim one ([paths](../engineering/architecture.md#requests)). | None: they serve their own paths on their own servers, never one under the API's.                                                                                              |
| Their pages                                              | Drawn natively in the product, from their objects' schemas and our own components.                                                                                                                                         | Their objects drawn natively from their schemas, the same way; anything else in sandboxed frames at extension points, in chrome naming them.                                   |
| Their publisher                                          | The Harbinger workspace, Flagon's own and not billed, a verified publisher on Harbinger's domain.                                                                                                                          | Their own workspace; verified when they pass the same check we hold ourselves to.                                                                                              |
| Installing                                               | The same install screen, the same log entries, an owner or admin's choice.                                                                                                                                                 | The same.                                                                                                                                                                      |
| Versions                                                 | Ship with the platform: every workspace runs the version the binary carries, migrated forward-only.                                                                                                                        | Each version published, and an upgrade that asks for more waits for an owner or admin to accept it.                                                                            |
| In a starting bundle                                     | Yes.                                                                                                                                                                                                                       | Not in the bundles offered at sign-up; in any bundle someone publishes in the marketplace.                                                                                     |
| Sending to people outside                                | Only through messaging, past consent and frequency caps.                                                                                                                                                                   | The same: no app has a way around it.                                                                                                                                          |
| Metering                                                 | Counted at the core's chokepoints. No app adds a meter of its own.                                                                                                                                                         | The same for what they do in Harbinger; what they charge for their own service is theirs.                                                                                      |
| The license                                              | MIT, in this repository, in every self-hosted installation.                                                                                                                                                                | Theirs.                                                                                                                                                                        |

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
Harbinger for?** It's an interview: a few questions (what the business does, its size, how it works today, which tools
it keeps), then the starting bundles and apps that fit, each with a one-line reason, and "start from the core" beside
them as an equal choice. Nothing is preselected, and skipping it is starting from the core.

Where the workspace has the assistant, the assistant asks the questions, a conversation rather than a form, and
proposes the plan the person picks for them to confirm. Where it doesn't (an installation without a model provider, a
workspace whose owners turned AI off, or a person who'd rather), the same questions are a short form, and the
recommendations come from the official catalog's own data: who each bundle and app is for, and the signals that point
to it. Both start from the same recommendations ([the assistant](../engineering/assistant.md#onboarding)).

The plan is saved on the workspace and shown on its overview. Once Harbinger's first-party apps are installable, the
plan installs through the marketplace like any installation; until then it's kept and shown, and nothing pretends to
install.

A workspace that starts from the core isn't empty: custom objects, pipelines, views, tasks, forms, workflows and
reports are all there. Its home says what the core does and offers the marketplace.

### Bundles

A **bundle** is a configured app whose requirements are other apps: installing it installs them, and adds the
configuration that makes them one product for a kind of business (fields, pipelines, views, workflows, a dashboard).
After that each app is on its own: removing the bundle's configuration leaves the apps, and any app can be removed
when nothing requires it. Bundles are listed in the marketplace like any app, so anyone can publish one.

Universal-capabilities' [archetypes](universal-capabilities.md#the-archetypes) become the first bundles, with others
for the breadth Harbinger is for:

| Bundle                      | For                                                 | Its apps                                                                                         |
| --------------------------- | --------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| **CRM**                     | Selling to customers, shaped to the business        | Contacts, Customers, Inbox, Sales                                                                |
| **Marketing and sales**     | The CRM, with marketing that brings the leads       | Contacts, Customers, Inbox, Sales, Outreach, Campaigns, Sites                                    |
| **Customer journeys**       | Reaching people across channels on what they do     | Contacts, Campaigns, Journeys                                                                    |
| **Service desk**            | Answering customers, or a team's internal requests  | Contacts, Inbox, Help desk, Knowledge, Surveys                                                   |
| **Field service**           | Work done at the customer's place, recurring or not | Contacts, Customers, Inbox, Catalog, Invoicing, Scheduling, Inventory, Agreements, Field service |
| **Appointments**            | A business people book time with                    | Contacts, Customers, Inbox, Catalog, Invoicing, Scheduling, Appointments                         |
| **Services and projects**   | Selling time and delivering work                    | Contacts, Customers, Sales, Projects, Time, Invoicing                                            |
| **Operations**              | Buying, holding, selling and accounting for goods   | Contacts, Customers, Catalog, Inventory, Invoicing, Orders, Purchasing, Accounting               |
| **Shop**                    | Selling online and in person                        | Contacts, Customers, Catalog, Inventory, Invoicing, Orders, Storefront, Point of sale            |
| **Placement**               | Filling openings from a pool of people              | Contacts, Inbox, Scheduling, Time, Invoicing, Recruiting, Placements                             |
| **Stays and day care**      | Looking after what customers leave in your care     | Contacts, Customers, Inbox, Catalog, Invoicing, Checkout, Scheduling, Appointments               |
| **Classes and memberships** | People who come back to take part                   | Contacts, Customers, Inbox, Catalog, Invoicing, Checkout, Scheduling, Programs, Memberships      |
| **Spaces let out**          | Rooms, units or plots let for a time                | Contacts, Customers, Inbox, Catalog, Invoicing, Checkout, Scheduling, Rentals, Agreements        |
| **Projects at sites**       | Work built or changed at a customer's site          | Contacts, Customers, Inbox, Catalog, Invoicing, Projects, Time, Inspections                      |
| **Members and giving**      | An organization its members support                 | Contacts, Customers, Inbox, Invoicing, Memberships, Gatherings, Giving, Campaigns                |
| **Internal service desk**   | A team answering the rest of the business           | Contacts, Inbox, Help desk, Knowledge, Assets, Employees                                         |
| **Team**                    | Running the people side of any business             | Employees, Time off, Shifts, Expenses, Knowledge                                                 |

Field service has a variant for the trades, adding Agreements, Assets and Inspections, and a configured add-on for
work with regulated materials: a log on each asset, kept as
[regulated records](universal-capabilities.md#audit-and-compliance) (quantities added and recovered, the leak rate,
the technician's certificate), with the regulatory export it feeds.

A business that changes adds apps rather than moving to other software: a service desk that starts selling adds Sales;
a shop that starts doing repairs adds Field service. That's what breadth means here.

**Who makes bundles, and what they're called.** Harbinger's own bundles are named by the pattern a business runs,
never by a trade. We build the vertical kit and two or three bundles that prove it; partners build the long tail.
Templates for one trade are [listings](../engineering/marketplace.md#listings) published outside this repository, by
Flagon or by partners, and those listings may name the trade they serve; everything a business installs is an app
([the naming](../engineering/marketplace.md#naming)). Every Harbinger bundle is free to install; a
third party's may charge for its own service, as any [paid listing](../engineering/marketplace.md#paid-listings) may. We don't build regulated clinical records (medical, dental or animal-health
records) or restaurant point of sale; booking that keeps no clinical record, under a BAA, is fine.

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

The plan, in waves, each proving something about the core before the next leans on it. **The waves past the first
are an order of intent, not a promise**: a wave starts only when the ones before it are excellent, and until a
category's own app clears that bar, connectors serve it ([integrate first](positioning.md#integrate-first-build-when-it-can-be-immaculate)).
So the connector framework comes in wave 1, before the breadth. The foundation comes first,
since every app needs it on its first day ([Universal capabilities](universal-capabilities.md#sequencing) has it in
order).

0. **The foundation.** Events and the outbox; objects and fields, with effective dating; permissions; the filter
   language and views; a record's life; search; installing first-party apps (the registry, the install screen,
   requirements and removal, ahead of installable third-party apps,
   [phase 2](../engineering/apps.md#what-ships-when)); metering. Then two-factor authentication with passkeys, single
   sign-on, SCIM, workflows, email with consent, import and export (free, with switching), and the API's conventions
   for integration platforms ([Requests](../engineering/architecture.md#integration-platforms)). Compliance's
   foundation comes with them: the jurisdiction rules engine and the process that keeps its rules current, retention
   and legal hold, and the consent manager for public pages, each finished in wave 1
   ([compliance by default](universal-capabilities.md#the-capabilities-that-carry-it)). Three things are decided here because
   they can't be added later: an entity on every money record ([above](#foundation-apps)), each workspace's own
   sign-in issuer ([single sign-on](../engineering/single-sign-on.md#a-workspaces-own-issuer)), and customers that
   nest.
1. **The CRM proves the core.** Contacts, Customers, Sales, the Inbox with members' mail and calendars synced and
   mail received at the workspace's verified domain (finished in wave 2), the connector framework's sync and one-click
   importer with importers from other systems on it; and **Projects built as a configured app**, proving the core can carry an app with no code. The core gains the consent ledger, the contact gate for email,
   privacy requests and AI that discloses itself. The archetype that's most the core: if Sales is large, the core is
   too small.
2. **Talk, book, get paid, and the vertical kit.** Help desk, and Knowledge as the workspace's own docs; the Inbox's
   mail at a verified domain finished, so a small business needs no separate mailbox provider; Catalog with price books and options, and
   Invoicing; payments with cards on file, holds and deposits; Checkout's first version; Scheduling, specified as wide
   as [the kit](#the-vertical-kit) needs; the kit's eight primitives; Appointments; the portal and external accounts;
   Time with pay rules; optionally, Harbinger as the identity provider for a workspace's other tools (its own
   issuer, by OpenID Connect and SAML, with SCIM out), which no connector waits on; text messages with carrier
   registration, and a first version of voice, both behind the contact gate; the agreements deadline engine's
   cooling-off periods, rescission holds and consent to electronic records; the AI decision log; a connector to an accounting system, built **on the public API
   alone**, as a third party would; a tax provider; the app shell for phones. The test: someone outside the core team
   builds a bundle from public configuration alone.
3. **Field operations, the second suite.** Field service and Routing, made excellent first for two shapes of business
   ([field service](universal-capabilities.md#field-service)): first recurring, route-dense service, where the same
   customers are visited monthly or quarterly and routes are planned by territory and day; then installing, repairing
   and maintaining equipment on site, with urgent same-day calls matched by skill, the second configuration of the same
   bundle. The core gains regulated records and their jurisdiction rules, the offline sync contract, migration
   importers, and renewal notices from the deadline engine (finished in wave 4). With them, Agreements, Inventory,
   Inspections and Assets (equipment at a customer's place, with its service history); scheduling's levels 3 and 4
   ([the ladder](universal-capabilities.md#calendars-availability-and-scheduling)); Routing on its own, through a
   connector, for a business that keeps another field-service system; a native app that works offline and takes
   payment by tapping a card on the phone. If a business filling openings from a pool of people commits as a design
   partner before this wave starts, placement takes it instead, and field operations moves to wave 4.
4. **Placement, the trades, classes and memberships.** The placement archetype (Recruiting and Placements), with the
   stays-and-day-care bundle beside it, and payroll embedded from a partner for placement; a receptionist that answers
   calls by AI; a connector for consumer financing; the regulated-materials log, on the regulated record type, as a
   configured add-on; Rentals brought forward; checkout by agents, implementing both open agentic-commerce protocols, and booking
   through search engines' reservation programs; the back office for a business whose store runs elsewhere; and our
   integrations published into the common integration platforms.
5. **Grow, and go upmarket.** Campaigns, Outreach, Sites and Expenses; Employees, Time off and Shifts; Purchasing and
   Orders; customer success as a configured app; price rules and promotions in Catalog; usage-based lines on invoices,
   and Harbinger Cloud billed through Harbinger's own Invoicing once they exist; customers' sign-in on custom domains,
   with single sign-on per customer; modelling the organization, delegation and scoped security; sandboxes, and a
   preview channel for Cloud's releases; the security log streamed out; the internal service desk bundle; approvals
   with budgets, and one organization record holding every role before Purchasing ships; workflows on employees'
   events; **Access**, a first-party app that governs who gets which connected tool, for a workspace that uses Harbinger
   as its tools' identity provider: access requests, access reviews and certifications, birthright access and leavers (those
   two can come ahead of the rest, with Employees), joined to Employees; SOC 2 Type II.
6. **The books.** Accounting (the ledger, bank feeds, reconciliation, trust accounting), consolidation across
   entities, Production, Contracts, Journeys, data residency (an EU region sooner, on the first committed demand), a
   BAA; then the bundles for spaces let out and projects
   at sites.
7. **The whole business.** Payroll, our own; the full Storefront (themes, shipping, sales channels); Point of sale;
   Memberships, Programs, Gatherings and Giving at depth; a connector to lodging channels; and controls for
   segregation of duties.

Third-party apps install alongside the waves once installable apps ship (phase 2 of the apps design), and register
their own namespaces and hosted UI extensions in phase 3. Partners build bundles for the long tail from wave 2's test
on.

### Not now, never precluded

What larger organizations need, decided now so nothing built in the early waves shuts it out. Each is built in the wave
named, or when someone needs it; until then, the hook it needs is kept.

| Commitment                 | What's kept now                                                                                                                                                                                                                         |
| -------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Effective dating           | A core field capability before the first object ships: future-dated values kept, never purged; a correction told apart from an update; any record read as of any date ([effective dating](universal-capabilities.md#effective-dating)). |
| The organization, modelled | Later: positions apart from the people in them; organizations, cost centres, entities and matrix reporting, all effective-dated ([the organization](universal-capabilities.md#the-organization)).                                       |
| Approvals that grow        | Conditions, delegation scoped and limited in time, escalation, and inheritance down the organization ([approvals](universal-capabilities.md#approvals)).                                                                                |
| Scoped security            | Roles scoped to an organization or an entity, groups by intersection, restrictions by field ([roles and permissions](universal-capabilities.md#roles-and-permissions)).                                                                 |
| Segregation of duties      | Conflicting permissions declared and checked when a role is given: the hooks now, the controls in wave 7.                                                                                                                               |
| Entities                   | As many as a workspace runs, never a fee per entity ([Pricing](pricing.md#our-promises)).                                                                                                                                               |
| Sandboxes and releases     | Sandboxes refreshed from production; a preview channel for Cloud's releases; new behavior opt-in with stated notice, never forced on a timer ([sandboxes](universal-capabilities.md#sandboxes)).                                        |
| Support access             | Just in time, approved by the customer, every read logged ([viewing a workspace](../engineering/operators.md#viewing-a-workspace)).                                                                                                     |
| Bulk files                 | Files over SFTP, as a connector kind ([connections and sync](universal-capabilities.md#connections-and-sync)).                                                                                                                          |
| The security log, streamed | Out to a business's own security monitoring ([audit and compliance](universal-capabilities.md#audit-and-compliance)).                                                                                                                   |

## Decided, and when to revisit

The owner settled each of these on 2026-12-09; the page above is written to them.

| Decision                                                                           | Decided                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                       | What would change it                                                                                                                               |
| ---------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- |
| What the apps others build on are called                                           | **Foundation apps**: always available in every workspace, never installed, out of sight until used; built as apps underneath.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | A name that tests better with people setting up a workspace.                                                                                       |
| Are the people a business deals with core, or the Contacts app?                    | **A foundation app**: always there, out of sight until used, so a workspace that only buys and stores stock never sees leads.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Nearly every workspace ends up installing it: then it's core in all but name, so make it core.                                                     |
| Are contacts and customers one thing?                                              | **No: two foundation apps.** A contact is anyone the business talks to (the Inbox, Campaigns, a lead); a customer is the commercial relationship that's billed, usually an organization, with its contacts. Apps that sell, bill or serve under terms require Customers; apps that only talk require Contacts. A supplier, vendor or partner is a role on the same organization, never an app's own table.                                                                                                                                                                                                                                                                                                                                                                                    | Most workspaces using one never use the other: then fold them back together.                                                                       |
| How do several people act for one customer?                                        | **Roles on the customer**: admin, billing, authorized user, read-only, and apps' own, held by its contacts, one contact on several customers if need be. The portal signs them in as the core's external accounts and the core's permissions enforce the roles.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | An arrangement roles can't express, at any level of a nested customer.                                                                             |
| Can someone outside a customer act or pay for it?                                  | **Yes, as a role or a party.** Any contact may hold a role with an authority, dates and its document (power of attorney, guardian, manager); payer and places are parties of their own, each defaulting to the customer.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | An arrangement that a role with an authority and dates can't express.                                                                              |
| What Harbinger is for                                                              | **The one place a business runs on**, so it needs no stack of separate tools; every capability optional, and a tool a business already likes integrated, not replaced ([the north star](positioning.md#the-north-star)).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                      | Businesses keeping most of their tools and using Harbinger as the hub between them.                                                                |
| When Harbinger builds its own                                                      | **Integrate first; build when it can be immaculate.** A category gets a native app only when ours can be exceptional; connectors serve it until then. The CRM, then field operations, are made great first; later waves are intent, not promise, each starting when those before it are excellent ([integrate first](positioning.md#integrate-first-build-when-it-can-be-immaculate)).                                                                                                                                                                                                                                                                                                                                                                                                        | Never cheaply: it's Flagon's quality bar.                                                                                                          |
| What's native and what's integrated                                                | **Native wherever work touches customers, money, schedule or records; engineering and craft tools integrated.** Every connector ships sync, events both ways, a one-click importer and a test, and offers sign-in through Harbinger where the tool supports it, never as a requirement; two-way sync only where both sides edit the same object, a link out with a preview otherwise ([replace or integrate](universal-capabilities.md#replace-or-integrate)).                                                                                                                                                                                                                                                                                                                                | A kind of work most businesses keep in another tool, however good ours is.                                                                         |
| Where outside providers exist, whose do we use?                                    | **Either, swappable both ways.** Wherever outside providers compete (routing, signing, payments, tax, email, the calendar, text messages, geocoding and travel times, AI models), the capability is a provider contract in the core with Harbinger's own as one provider. Ours can be used alone, through a connector, beside a business's other systems; theirs can plug in while everything else of Harbinger's keeps working. What doesn't depend on our implementation never stops working with theirs; what does degrades gracefully, explained, never silently removed ([replace or integrate](universal-capabilities.md#replace-or-integrate)).                                                                                                                                        | A contract that can't carry what a good outside provider offers without taking on its own model.                                                   |
| Sign-in, in each direction                                                         | **The workspace's choice, swappable both ways; being an identity provider isn't a goal.** A workspace may sign in to Harbinger through its own identity provider (OpenID Connect built; SAML and SCIM later), and may use Harbinger as the identity provider for its other tools (its own issuer and keys, OpenID Connect and SAML, SCIM out): the core's, optional, in wave 2, and never a connector's prerequisite. Then each person's last sign-in to each tool is exposed to apps. **Access**, in wave 5, governs that access: requests, reviews and certifications, birthright access and leavers, joined to Employees; birthright and leavers can come earlier, with Employees ([single sign-on](universal-capabilities.md#single-sign-on-and-scim)).                                   | Workspaces needing governance of their tools (reviews, requests) before wave 5: then bring Access forward.                                         |
| Is signing core?                                                                   | **Yes, Harbinger's own**, on every plan, Free included: 25 envelopes a month (one document sent for signature, however many sign it), then metered at $0.50 an envelope on pay as you go, pausing at Free's ceiling with signed documents still readable and exportable; no per-seat fee, with every signer, the audit trail, templates and the API included ([Pricing](pricing.md#platform-rates)). Connectors to other signing providers serve businesses that keep theirs ([documents](universal-capabilities.md#documents)).                                                                                                                                                                                                                                                              | A kind of signature the law asks for, where a business works, that ours can't give.                                                                |
| How far email in Inbox goes                                                        | **Three optional levels**: members' own mailboxes synced (wave 1); mail received at a verified domain, read in Harbinger (waves 1 and 2); a full mailbox host by IMAP or JMAP only after launch, if level 2's users keep asking, and open source like everything Cloud runs ([email in Inbox](universal-capabilities.md#messaging-channels)).                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Level 2's users asking for their mail in other clients: then decide on level 3.                                                                    |
| How far shared calendars go                                                        | **Three optional levels, as email's**, swappable both ways: members' own calendars synced (wave 1); Harbinger's own calendars, a core object with a calendar view (personal, team, company and resource calendars, shared by permission, holding holidays, time off, company events, rotations and deadlines, read by Scheduling's free/busy and published as iCalendar feeds), in waves 1 and 2; a CalDAV server only later, if asked, and open source like everything Cloud runs ([shared calendars](universal-capabilities.md#shared-calendars)).                                                                                                                                                                                                                                          | Workspaces asking to use Harbinger's calendars from other calendar apps directly: then decide on level 3.                                          |
| What a new workspace starts with                                                   | **The core only**, with an optional step offering bundles and "start from the core" as equals, nothing preselected.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                           | Most new workspaces skip the step and leave without installing anything.                                                                           |
| Do first-party apps cost anything beyond usage?                                    | **No.** No price, seat or meter on any app; new costs become meters for everyone.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Never cheaply: it's what "no gated features" means.                                                                                                |
| May an app require another that isn't a foundation app?                            | **Only as an add-on to the app it extends** (Storefront on Orders). Peers integrate through the core and optional dependencies, never by requiring each other.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Two peers keep needing each other: what they share should become a foundation app.                                                                 |
| May third parties register their own scopes, events, objects and extension points? | **Yes**, under their app's slug, with hosted UI extensions in phase 3, so others can build on their apps.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | A namespace abused in a way review can't catch.                                                                                                    |
| Do first-party apps keep native pages?                                             | **Yes, the one lasting difference**: everyone's objects draw natively from their schemas; third parties' custom screens stay in sandboxed frames.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | A framework that lets third-party screens run natively without trusting their code.                                                                |
| Do we run third parties' code?                                                     | **Later**, in one sandboxed runtime shared with a business's own code, so it's built once; until then, third parties run on their own servers.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Businesses asking that an app's data never leave Harbinger, or residency requiring it.                                                             |
| What we leave to the marketplace                                                   | **What's local or someone else's**: particular other systems, tax filing and electronic invoicing by country, and payroll until our own; the core keeps what payroll needs (effective dating, immutable runs, rules as data, encrypted fields). We build the connector kinds, and one of each that every workspace needs.                                                                                                                                                                                                                                                                                                                                                                                                                                                                     | A gap the marketplace doesn't fill, that many workspaces need.                                                                                     |
| What removing an app does to its data                                              | **Turns it off and keeps it** for a retention window (90 days by default; longer under a retention policy or legal hold), exportable whole without the app, then purges it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   | A business needing data gone at once: a purge on request, as erasure already is.                                                                   |
| Versions of first-party apps                                                       | **They track the platform**: one version, the binary's, forward-only migrations.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                              | A first-party app changing in a way some workspaces must opt into.                                                                                 |
| Do customers nest?                                                                 | **Yes**: a customer may have a parent (a client, its divisions, their cost centres), each level a customer under the same model. Invoicing consolidates by purchase order, cost centre or period, with a remit-to on each invoice. Placement's clients run this way.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | A hierarchy that isn't a tree (one cost centre under two divisions).                                                                               |
| How many legal entities may a workspace run?                                       | **As many as it has**, at no cost per entity; every money record names its entity from the start, and consolidation comes with Accounting.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | Never cheaply: the entity on money records can't be added later.                                                                                   |
| Which archetype goes first, after the CRM?                                         | **Field operations**, in wave 3, made excellent first for recurring, route-dense service and for installing, repairing and maintaining equipment on site. Placement takes wave 3 instead only if a design partner commits, with the stays-and-day-care bundle beside it; otherwise it comes in wave 4.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                        | A design partner committing, or not, before wave 3 starts.                                                                                         |
| What the vertical kit is                                                           | **Eight primitives** in the core and foundation apps (a customer's things, multi-resource booking, requirements, presence, stored value, updates to the customer, capacity tied to staffing, annotated plans), and Checkout beside them. What's left is connectors and small apps.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            | A bundle that can't be built from the kit and configuration without a new primitive.                                                               |
| How far scheduling goes                                                            | **One model, used four ways**: a booking page, appointments and capacity, dispatch, and route planning, the same records from the booking to the invoice, simple by default, never per seat, and agents booking over MCP under the same rules ([the ladder](universal-capabilities.md#calendars-availability-and-scheduling)). Levels 3 and 4 are first-class, since field operations runs on them.                                                                                                                                                                                                                                                                                                                                                                                           | A level that needs records of its own, apart from the bookings below it.                                                                           |
| Is route planning ours?                                                            | **Yes: Routing, a first-party app and Harbinger's own routing engine**, made excellent with field service in wave 3. It's one provider on the core's route-planning contract, which an outside planner can fill too. The solver and each office's policies (territories and their days, density against time windows, skills and licenses, start and end points, lunch, overtime and stops, balance, recurring visits keeping their day and technician, re-planning during the day) are native; travel times and distance matrices come from a provider. A business that keeps another field-service system can use it on its own, through a connector that pulls stops, visits and technicians and writes routes, assignments and dates back ([routing](universal-capabilities.md#routing)). | Our routes measurably worse than what the businesses we serve can get elsewhere: then a connector serves the solver until ours is excellent again. |
| Who builds bundles, and what they're called                                        | **We build the kit and two or three proof bundles**, named by pattern; partners build the long tail. Templates for one trade are marketplace listings outside this repository, and may name the trade. Bundles are free to install; third parties may charge.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Partners not appearing for a pattern many workspaces need.                                                                                         |
| What we don't build                                                                | **Regulated clinical records** and restaurant point of sale; restaurant reservations, full lodging systems and venue marketplaces through connectors only. Hardware and licensed data are connector kinds, never core. We build price books' structure and importers, never their content.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                    | A pattern that can't be served without one, asked for by many workspaces.                                                                          |
| How commerce grows                                                                 | **A back office for a store run elsewhere before a full Storefront**; never a fee for using another payment provider, never a fee per order on a subscription.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                | Most workspaces that sell online having no store of their own.                                                                                     |
| Is internal IT an app of its own?                                                  | **No: a mode of Help desk**, where the requester is a member, with a service catalog of what can be asked for, approved under [approvals with budgets](universal-capabilities.md#approvals).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                  | Internal requests needing records Help desk can't hold.                                                                                            |
| Do we build device management?                                                     | **No, always a connector.** Joiner and leaver workflows reach devices through it.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | Never cheaply: it's someone else's system.                                                                                                         |
| Negotiation and price benchmarks for what a business buys                          | **Partners'**, with renewals handed off to them from the [renewal clocks](universal-capabilities.md#renewal-clocks).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                          | Many workspaces asking and no partner serving them.                                                                                                |
| A bundle for reselling                                                             | **Later**: Sales, Catalog with suppliers' price feeds, Agreements, commissions, Purchasing and usage billing, once each exists.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               | A design partner who resells committing earlier.                                                                                                   |
| Is compliance a default or an option?                                              | **On by default, enforced in the core; a workspace may tighten it, never loosen it.** Consent naming the brand before marketing texts and AI or prerecorded calls, marketing only 8 a.m. to 8 p.m. local, 3 marketing attempts per 24 hours, STOP revoking all marketing, Global Privacy Control honored, AI and recordings disclosed, fees in the advertised price, cancellation from any channel, retention minimums, WCAG 2.2 AA; and a list of what Harbinger [never does](universal-capabilities.md#what-harbinger-never-does). Every change to a default logs who and why.                                                                                                                                                                                                              | A default that blocks lawful work most workspaces need, with no stricter way to do it.                                                             |
| Which core capabilities carry compliance?                                          | **Eleven**, each with its wave: the consent ledger, the contact gate, the consent manager for public pages, jurisdiction rules as data, privacy requests, retention and legal hold, the agreements deadline engine, AI disclosure and the decision log, the accessibility gate, free export and switching, and the rules-update process ([the capabilities](universal-capabilities.md#the-capabilities-that-carry-it)).                                                                                                                                                                                                                                                                                                                                                                       | A law that none of them can carry.                                                                                                                 |
| Who keeps the jurisdiction rules?                                                  | **Flagon, as an open dataset in this repository under the MIT License**: effective-dated rows with a source, an owner and a checked-on date, shipped with each release, the same for self-hosted and Cloud; a release is blocked while any row is stale. Contact rules apply the strictest standard everywhere; rules vary by place only where that's unworkable (renewal notice windows, cooling-off variants, pay and scheduling) ([rules as data](universal-capabilities.md#jurisdiction-rules-as-data)).                                                                                                                                                                                                                                                                                  | Partners or a public body keeping a family of rules better than we can: then the dataset imports theirs.                                           |
| Where Harbinger's responsibility ends                                              | **Harbinger guarantees the controls, on and enforced, every decision logged with its rule version, and its commitments on export, deletion and processing; the business answers for whether a law applies, its consent language, its registrations, permits and licenses, its own templates, and its tax, payroll and collections.** The rules are not legal advice, and show their last-checked date ([shared responsibility](universal-capabilities.md#shared-responsibility)).                                                                                                                                                                                                                                                                                                             | Never cheaply: it's the promise the product makes.                                                                                                 |
| What waits until after launch                                                      | **Collector mode for others' debts** (first-party dunning only); **outbound AI voice**, until the consent ledger and the contact gate are in production; and, as connectors only, the national do-not-call scrub, tax, sanctions screening, I-9, background checks and biometrics ([before launch](universal-capabilities.md#before-launch)).                                                                                                                                                                                                                                                                                                                                                                                                                                                 | Each one's prerequisite in production, and workspaces asking for it.                                                                               |
| Harbinger's role in the EU                                                         | **Processor for a workspace's data, controller for its own accounts**: a DPA on every plan, a public subprocessor list with notice of changes, Data Privacy Framework self-certification with standard contractual clauses and a transfer impact assessment as the fallback, notice-and-action intake under the DSA for public content, and an EU region on the first committed demand ([in the EU](universal-capabilities.md#in-the-eu)).                                                                                                                                                                                                                                                                                                                                                    | The Data Privacy Framework struck down: then the fallback becomes the basis.                                                                       |
