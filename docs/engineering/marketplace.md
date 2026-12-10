---
title: The marketplace
description:
  How apps are listed, found and installed, how Harbinger's own apps are apps like any other, and what a self-hosted
  install's catalog holds.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Part of this is built: [Harbinger's own apps' registry, the marketplace's catalog and listing review](#built-so-far).
A workspace browses and searches the catalog, installs and removes Harbinger's apps and bundles with their
requirements, and a publisher submits its app's listing for the operator's review. The rest is a design. It grows
out of [Apps, authorization and MCP](apps.md), whose registry, manifests and
[installable apps](apps.md#installable-apps) it builds on, and it changes none of their rules. The choices that could have gone another way are [decided](#decided), each with its alternative.

The marketplace is where a workspace finds an app and installs it. Everything Harbinger does beyond its core arrives
the same way: Harbinger's own apps are published by a workspace, described by a
manifest, listed, and installed into a workspace, like anyone else's. What sets them apart is what they declare and
where their code runs, never a check for who made them.

![A publisher workspace owns an app; the app's versions are manifests; a listing describes the app, goes from draft through review to published, and is found in the marketplace's catalog; an owner or admin of another workspace installs it from the listing, after reviewing what it asks for, and the installation records the version accepted; Harbinger's apps run in the API's process as services, and other apps run on their own servers, reached over HTTPS through webhooks and their tokens.](diagrams/marketplace.svg)

## The words

| Word                | Means                                                                                                                                            |
| ------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| **App**             | An entry in the registry, owned by one workspace, with versions ([apps and versions](apps.md#apps-and-versions)).                                |
| **Manifest**        | One version's declarative document: what the app asks for and adds. The listing's permissions come from it, never typed again.                   |
| **Publisher**       | The workspace that owns an app, as the marketplace shows it: a name, a handle, links, and whether it's verified.                                 |
| **Listing**         | What the marketplace shows of a public app: its name, summary, description, categories, screenshots, links and plans. Reviewed before it's seen. |
| **Installation**    | An app in a workspace: the version accepted, the scopes granted, who installed it ([the data model](apps.md#the-data-model)).                    |
| **Catalog**         | Every published listing on an install: what search and categories browse.                                                                        |
| **First-party app** | Harbinger's own: published by the Harbinger workspace, its code a service in the API's binary, from this repository.                             |
| **Third-party app** | Anyone else's: its code runs on its publisher's servers, reached over HTTPS.                                                                     |
| **Foundation app**  | A first-party app others require ([universal capabilities](../product/universal-capabilities.md#three-tiers)).                                   |

## The decisions, and why

1. **The marketplace is part of the `apps` service.** A listing is an app's, its permissions are its manifest's, and
   installing is apps' already. A service of its own would read apps' versions over HTTP for every listing it shows,
   to describe what apps already holds.
2. **A publisher is a workspace.** Apps are owned by workspaces only, never by a person, and anyone can make a free
   workspace to build in. So there's no publisher account to sign up for: listing an app is something a workspace's
   owners and admins do.
3. **Permissions come from the manifest.** A listing shows the scopes, events, extensions and origins of the version
   a new installation would accept, with each scope's reason. A publisher writes the words around them, never them.
4. **Listings are reviewed; apps aren't hidden without one.** A listing goes from draft to review to published. An app
   that's public but unlisted can still be installed by its link, behind a warning that nobody has reviewed it, as an
   OAuth app's consent screen warns of an unverified one.
5. **Verification comes from the model.** A publisher is verified when the install's operator has checked it, on a
   domain the workspace has verified by DNS ([verified domains](single-sign-on.md#verified-domains)). It lapses on its
   own when that domain is removed. Nothing anywhere asks for a workspace's slug or ID to decide what it may do.
6. **Harbinger's apps are apps.** They're published by the Harbinger workspace, through the same manifest, listing
   and installation. Switching one on in a workspace is installing it.
7. **What an app can do is what it declares.** Scopes, events, extension points and, for first-party apps, the
   services they bring. Where an app's code runs (in the API's process, or on its own servers) decides how it's reached, never
   what it's allowed.
8. **Each install has its own catalog.** Cloud's is Cloud's; a self-hosted install's holds the first-party apps and
   what's registered on it. A shared catalog is a later, opt-in feed ([the self-hosted catalog](#the-self-hosted-catalog)).
9. **Paid listings are a seam, not a feature.** A listing has plans, and Free is the only kind accepted. A paid plan,
   when it comes, is billed through [entitlements](billing.md#entitlements).

## Publishers

A publisher is a workspace that owns an app. The marketplace shows it by its **publisher profile**, kept by apps: a
name (the workspace's, to start), a handle of its own for the publisher's page (`/marketplace/publishers/<handle>`),
a website, a support address, and whether it's verified. The handle isn't the workspace's slug, so a public listing
never says what a workspace's address is, nor that one exists. The profile is made the first time the workspace
submits a listing.

**Who acts for it.** A workspace's owners and admins register its apps, publish versions, write listings and submit
them, as they manage its tokens. Members see its apps and listings, and are told who changes them.

### Publisher verification

A verified publisher has a badge on its listings and its page, and may do what's held for verified publishers
([what verification allows](#what-verification-allows)). A workspace's owner asks for it; the install's operator grants it:

- **The workspace has a verified domain**, by DNS, and its publisher profile's website and support address are on
  it. The request names the domain.
- **Its owners have two-factor authentication on**, once there is two-factor authentication to have.
- **It can be reached**: the support address works, and the operator has spoken with someone at it.
- **It's not impersonating anyone**: its name and its apps' names are its own.

The operator grants it with a command run beside the database, as [complimentary grants](billing.md#the-operators-override)
are, and an operator console later:

```sh
harbinger publishers verify <workspace ID> <domain>
harbinger publishers revoke <workspace ID> "<reason>"
```

`verify` asks tenants, through its client, whether the workspace has that domain verified, and refuses otherwise. The
verification records the domain's ID. When tenants removes the domain (`workspace.domain.removed`, on the
[event spine](events.md#consuming-events)), apps follows the event and the verification lapses, the
publisher's owners are emailed, and its listings lose the badge. Its listings stay published: they were reviewed, and
an unverified publisher may list. What's held for verified publishers stops being offered to new installations, and
existing ones keep what they accepted.

### What verification allows

| Held for verified publishers                                                              | Why                                                                                                              |
| ----------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| The badge                                                                                 | It's the claim.                                                                                                  |
| A listed or link-installed app asking for a **sensitive scope** outside its own workspace | Sensitive scopes ([below](#sensitive-scopes)) reach a workspace's people and security. Someone answers for them. |
| A paid plan                                                                               | Money changes hands: we have to know who's paid.                                                                 |
| A logo shown on consent and install screens                                               | [Consent shows no logo we haven't vetted](apps.md#threat-model); a verified publisher's logo is vetted with it.  |

### Sensitive scopes

Some scopes are marked **sensitive** in the scope registry: those that change who's in a workspace or what they may
do, read its security log, or act on its domains and sign-in (`members:write`, `security-events:read`, and their
kind). The registry says which, as data, the way it says a scope's level. A third-party app may ask for them in its own
workspace freely; another workspace installs it only if its publisher is verified, and the install screen marks them.
The rule asks the publisher's verification and the scope's flag, never which publisher it is.

## Listings

A listing is a public app's. An app is **private** (installed only in the workspace that owns it) or **public**
(installable by any workspace); only a public app with a published version that has an `installation` section can be
listed.

### What a listing holds

| Field         | Rules                                                                                                                                                              | From         |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------ |
| Name          | 1 to 50 characters; the app's name to start. Unique among published listings, compared case-folded. Never a verified publisher's name unless it's the publisher's. | The listing  |
| Summary       | 1 to 80 characters, one line, no ending punctuation: shown on cards and in search.                                                                                 | The listing  |
| Description   | Up to 4,000 characters of Markdown: headings, lists, links and emphasis. No images or HTML: screenshots are their own field.                                       | The listing  |
| Categories    | One primary, up to two more, from the install's category list.                                                                                                     | The listing  |
| Logo          | Square, at least 256 pixels, PNG or WebP, re-encoded and served from the user-content domain as avatars are.                                                       | The listing  |
| Screenshots   | Up to five, at least 1,280 pixels wide, the same aspect ratio, each with an optional caption of up to 100 characters; re-encoded the same way.                     | The listing  |
| Links         | Support (a URL or an address), privacy policy and terms are required; documentation, status and website optional. All `https`.                                     | The listing  |
| Plans         | Free alone, for now ([paid listings](#paid-listings)).                                                                                                             | The listing  |
| Setup URL     | Optional: where an installation sends the person who installed it, with the installation's ID, to finish setting up on the app's side.                             | The listing  |
| Permissions   | The scopes with their reasons, events, extensions, `connect_origins` and the apps it requires.                                                                     | The manifest |
| Publisher     | Name, handle, verified or not.                                                                                                                                     | The profile  |
| Installations | How many workspaces have it installed, rounded down to a bucket (10+, 100+, 1,000+), so a listing never gives away a small number.                                 | Counted      |

**Categories are data**, a list the install keeps (`apps.categories`), seeded by a migration, never an enum in code.
They're the official catalog's areas of a business, named by what its apps do, never by an industry: Sales, Service,
Marketing, Commerce and operations, Work, People, Finance, Insight, Integrations and Platform (a test holds the
migration to the catalog). An operator adds one with a migration. Harbinger's own apps are listed in them like
anyone's: each app in its area, a bundle in its apps' areas. Integrations holds the connectors to outside systems,
apps like any other; once installed, a connector is managed in the workspace's settings › Integrations, where its card
in the catalog leads.

### From draft to published

A listing is edited as **revisions**. Each is one draft of every field above, and goes through these states:

| State               | Means                                                                                                       | Next                                                |
| ------------------- | ----------------------------------------------------------------------------------------------------------- | --------------------------------------------------- |
| `draft`             | Being written by the publisher's owners and admins. Seen only in that workspace.                            | `in_review`, by submitting it                       |
| `in_review`         | Submitted, with the publisher's acceptance of the install's developer terms (the version accepted is kept). | `published` or `changes_requested`, by the operator |
| `changes_requested` | Sent back, with the reviewer's reasons, which the publisher sees.                                           | `draft`, by editing it                              |
| `published`         | What the catalog shows. One revision of a listing at a time; publishing one makes the last `superseded`.    | `superseded`                                        |
| `superseded`        | Kept, read-only, so what was shown when is never lost.                                                      | —                                                   |

The listing itself is `unlisted` until a revision is first published, then `published`, `delisted` (its publisher
took it out of the catalog, and can put it back) or `removed` (the operator took it out, with a reason the publisher
sees; only the operator puts it back). Delisting or removing a listing leaves existing installations as they are:
uninstalling is each workspace's to do, and suspending an app ([apps' threat model](apps.md#threat-model)) is how an
operator stops an app outright.

**Every revision is reviewed**, the first and every change: a listing is what a workspace reads before it trusts an
app, so a published listing never changes unseen. A revision that changes only the description's wording or the
screenshots is a short review. **Review** follows the install's published listing policy: the rules a reviewer applies
are written down, each decision records the policy version it applied and its reasons, and a removal names the rule
it broke. The operator reviews with commands first, and a console later. These are built:

```sh
harbinger listings queue                                       # what's waiting, the longest-waiting first
harbinger listings approve <revision ID>                       # publish it: the catalog shows it
harbinger listings request-changes <revision ID> "<reasons>"   # send it back; the publisher reads the reasons
harbinger listings feature <app slug>                          # feature it on the catalog's home
harbinger listings unfeature <app slug>
```

Removing a listing (`harbinger listings remove <app slug> "<rule>" "<reasons>"`) comes with delisting.

**Who may list:** any workspace, verified or not, for a free listing. What review checks: the listing is accurate to
the manifest and to what the app does, its links work, its name and logo are its own, and its support address answers.

### Search and categories

The catalog is searched in Postgres: a generated `tsvector` over the published listing's name (weighted most),
summary and description, under a GIN index, each word a prefix (`pipe` finds Pipeline), with the categories, under a
GIN index of their own, as a filter. That's enough for thousands of listings, and a dedicated search engine waits
until relevance needs one.

- **Browse**: the catalog's home shows the listings the operator features, the newest, the bundles, then each
  category's first few; a category's page lists its listings. Every category says how many it holds.
- **Search**: words, narrowed by category, by publisher (Harbinger's own, or verified publishers'), by whether the
  workspace has it, by kind (app, bundle, included) and by what an app adds (pages, records, tools, extensions).
- **Sort**: most installed (the default), recently added, name, or, with words, the best match (their default).
- **A publisher's page** lists its published listings (not built yet).

How many workspaces have an app is kept on its listing as installations are made and removed (a trigger on
`apps.installations`), counted once across workspaces as the listing is made, as the app acting as itself, which
installations' policy allows; the catalog shows it only rounded down to a power of ten.

## Installing

Everything here is phase 2's [installations](apps.md#installable-apps): the marketplace adds the way to them.

### From a listing

1. **The listing**, at `/marketplace/<app slug>` on the app's host. Anyone can read it, signed in or not. Its button
   is Install.
2. **Choose a workspace.** Signed out, Install signs in first and comes back. Your workspaces are listed by what you
   can do in each: those where you're an owner or admin can install it; where you're a member, you can ask; where it's
   installed already, you're taken to its installation. A workspace with none of those isn't listed.
3. **Review what it asks for.** The same screen apps.md describes for installing: the app and its publisher, verified
   or not; the version; each scope with its reason, sensitive ones marked; the events it receives; its extensions and
   `connect_origins`; the apps it requires, which are installed with it; and its plan. Nothing is preselected,
   and a write or sensitive scope asks for a recent sign-in, as consent does.
4. **Install.** The installation records the version accepted and its scopes, and is in the workspace's security log
   and its owners' and admins' email. The app hears of it (`installation.created`, to its webhook), and, if the listing
   has a setup URL, the person is sent there with the installation's ID.

A public app that isn't listed has the same page at `/marketplace/<app slug>`, marked as not reviewed, reached only by
its link. A private app has no page: it's installed from its own workspace's developer settings.

### A member's request

A member who can't install an app asks for it, from the listing, with an optional note of up to 500 characters. The
request is an `installation_request` of kind `install`: one open request an app a workspace, with every member who
asked added to it. Its owners and admins are emailed and see it on the workspace's Apps page. Approving opens the same
review screen, as the approver, and installs; declining takes an optional reason. Either way, everyone who asked is
emailed.

### Updates that ask for more

A new version of a third-party app moves its installations to it on its own when it asks for nothing more: the same
scopes or fewer, no new event, extension or origin. One that asks for more makes an `installation_request` of kind
`upgrade` for each installation, which owners and admins see with only what's new. Until one of them accepts, the
installation keeps the version and scopes it accepted, and its tokens hold only those. Declining keeps it there, and
the app is told (`installation.upgrade_declined`), so it can work with what it has.

Harbinger's own apps are always kept on their current version. A new one applies to every installation at once,
including one that asks for more scopes, events, extensions or origins, or requires an app the workspace doesn't have
(installed with it, as installing would): there's no upgrade request and no approval
([why](#harbingers-own-apps)). Every upgrade, an automatic one included, is written to the workspace's security log
(`installation.upgraded`), with the version it left, the version it took, and the scopes and events it added.
Installing one still takes an owner or admin and the review screen, and uninstalling works as for any app.

### Uninstalling

Owners and admins uninstall from the workspace's Apps page. The installation's tokens stop at once, its webhook
subscriptions end, and the app is told. What a third-party app keeps on its side is governed by its listing's privacy
policy. What a first-party app keeps in Harbinger is [below](#uninstalling-a-first-party-app).

## Harbinger's own apps

Harbinger's apps (a CRM, an ERP, and whatever else a business needs) are **first-party apps**: published by the
Harbinger workspace, through the same manifest, listing and installation as anyone's, and labelled "by Harbinger".
Everyone else's are **third-party apps**. **Foundation apps** are first-party apps others require
([universal capabilities](../product/universal-capabilities.md#three-tiers)): every workspace has every one of them,
so they're never installed or removed. What any app can do
comes from what its manifest declares, and how it's reached comes from where its code runs. Which apps we make, and
what's core rather than an app, is [Core and apps](../product/core-and-apps.md); this is how they're published and
installed, and [what they may do that others can't](../product/core-and-apps.md#what-first-party-apps-may-do-that-others-cant)
holds here too.

### Where their code runs

| Where its code runs     | First-party: in the API's binary, from this repository                                                                                                                                                                                                                                  | Third-party: on its publisher's servers                                                                                   |
| ----------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| What it is              | Its services under `services/` and its pages, named on its catalog entry; each service has its own schema and client.                                                                                                                                                                   | Anything that speaks HTTPS.                                                                                               |
| Its manifest            | `services/<name>/manifest.json`, in the binary. `harbinger migrate` writes it into the registry as a version, so each release brings its own.                                                                                                                                           | Published through the developer surface.                                                                                  |
| How it reaches the core | In process, through the core's clients, as its installation: the same principal, scopes and edge an installation token gets.                                                                                                                                                            | Over HTTPS, with an installation token (`hbi_`), or a person's token for user-to-server.                                  |
| How it hears of events  | Subscribes on the bus, filtered by its installations.                                                                                                                                                                                                                                   | Signed webhooks.                                                                                                          |
| Its operations          | In the API, at flat paths with no app in them (`/workspaces/{workspaceId}/deals`), each top-level name given to its service once in `httpapi.Resources` ([paths](architecture.md#requests)). A workspace without it installed gets 404 from them, as from any workspace it can't reach. | Its own, on its own servers: never a path under the API's.                                                                |
| Its UI                  | Pages drawn natively from its objects' schemas, and panels at the extension points its manifest names.                                                                                                                                                                                  | Its objects drawn the same way; anything else in sandboxed frames ([hosted UI extensions](apps.md#hosted-ui-extensions)). |
| Its versions            | Each app's own, published by the release that carries it, and applied to every installation at once, whatever more it asks for.                                                                                                                                                         | Each published, and one that asks for more waits for an owner or admin.                                                   |
| Its listing             | `services/<name>/listing.json`, reviewed in its pull request, published by the release that ships it.                                                                                                                                                                                   | Written by its publisher, reviewed by the operator.                                                                       |

In the registry, a first-party app's `source` is `first_party`, as the local OAuth client's is: it says the app
reached the registry from the binary, as `metadata_document` and `registered` say how others did. It decides two
things, both about where code and its review live, and nothing else. A first-party app's manifest and listing were
reviewed in this repository's pull requests, so the release publishes them rather than queueing them for the operator.
And what a new version asks for was reviewed there too, so it doesn't wait on each workspace: `harbinger migrate`
moves every installation not on the app's current version to it, whatever more it asks for (a scope, an event, or an
app the workspace doesn't have), settling any upgrade request still open for it, each written to the workspace's
security log (`installation.upgraded`, with both versions and what it added). A workspace that installed one of
Harbinger's apps runs the version the platform carries, as the platform itself does. Any binary's first-party apps are
treated so, a fork's included, so it isn't a test of who made them.

### What first-party apps get, and how

The "special things" Harbinger's apps need are capabilities any app could declare:

- **Their own scopes, events and extension points**, under their namespace, through the registries the core owns
  ([one vocabulary](apps.md#one-vocabulary)). A first-party app registers them in Go at startup; a third-party app
  declares them in its manifest (a later `manifest_version`), so other apps can build on its. The registries check the
  shape and the namespace, never who.
- **Their own objects and data.** A first-party app brings a schema and migrations, under the same rules as every
  service: tenant-owned tables, row-level security, forward-only migrations. A third-party app keeps its data on its
  side, or in the core's custom objects through the API, and later adds objects through the manifest, as
  [configured apps](../product/universal-capabilities.md#coded-and-configured-apps) will.
- **Requiring other apps.** A manifest's `requires` names the apps it builds on, foundation apps or the app an add-on
  extends, each with a version range. Installing it installs them, on the same review screen. Removing one another
  needs is refused, naming what needs it.
- **Sensitive scopes**, which their publisher's verification allows, as anyone's would.
- **Running in process**, which is what first-party means here: their code is in the binary because it's in this
  repository, under the MIT License, reviewed as every change is.

Extension points are public from the day they exist, and no public capability rests on an internal endpoint: what a
first-party app does for a person, a public operation also does. The catalog ranks first-party apps by the same rules
as everyone's.

Namespaces are app slugs, so they're unique. Every first-party app's slug is held at migrate, so no registered app
takes `sales` before Sales ships, and the core's own namespaces ([the event registry's](events.md#the-registry):
`workspace`, `user`, `app`, `webhook`, `record`, `billing`) are held for good.

### Harbinger's own publisher

The Harbinger workspace is an ordinary workspace: made, verified and billed (or not) by the same paths as everyone's.

- **On Cloud**, Flagon owns it. Before launch, someone at Flagon makes the workspace Harbinger (`harbinger`) as anyone
  makes one, verifies `useharbinger.com` on it by DNS, and asks for publisher verification, which the operator grants
  by the same check as anyone's (`harbinger publishers verify`). Flagon doesn't bill it, and that's
  billing's audited operator override, a complimentary grant
  (`harbinger complimentary <workspace ID> unlimited --reason "Flagon's own workspace"`, [the operator's override](billing.md#the-operators-override)),
  in its security log like every grant, never a code path. Then the operator names it the install's **first-party
  publisher**, `harbinger publishers first-party <workspace ID>`, which moves the first-party apps' ownership to it and
  is in its security log. From then on, its owners and admins answer for Harbinger's apps: they see their
  installations and requests, as any publisher does.
- **Self-hosted**, the operator's own workspace plays that role, named with the same command, and verified on their
  own domain if they like; billing is off there, so there's nothing to waive. Until they name one, the first-party apps
  are owned by the install (`owner_kind = platform`, as the local OAuth client is), still labelled "by Harbinger", so a
  fresh install has them before anyone has signed up.
- **Locally and on staging**, the seed makes it: the workspace Harbinger (`harbinger`), owned by a seeded account,
  with `harbinger.test` verified and an `unlimited` complimentary grant. Seeding verifies it without DNS, since
  nothing on `.test` resolves.

Nothing checks for the first-party publisher's ID or slug: naming it changes who owns the first-party apps, its
verification is a verified domain's, its bill is an entitlement's, and those are what every rule reads.

### Installed is on

A workspace switches an app on by installing it, which is the "which apps are on" setting
[universal capabilities](../product/universal-capabilities.md#workspace-settings-and-apps) gives tenants. A new
workspace starts from the core and the foundation apps, with nothing installed, and the optional step after making one
offers starting bundles of apps; a plan installs nothing by itself. The edge answers 404 for a first-party app's operations in a workspace without its installation, the way it
answers for a workspace you aren't in: each operation knows its app, and apps' client answers whether the workspace has
it, from the principal's request.

### Uninstalling a first-party app

Its operations answer 404 at once, its pages leave the sidebar, and its data is kept untouched for the retention window
[core and apps](../product/core-and-apps.md) sets: 90 days by default, longer under the workspace's retention policy or
a legal hold. Reinstalling within it brings everything back. Throughout the window the owners can export the app's data
whole, in the same formats as any export, without installing it again: export reads it from the schemas its objects
registered, never from the app's code. The owners are emailed on the day it's uninstalled and a week before it's
deleted, with the export offered. When the window ends its rows are deleted, in the workspace's tenant, by a platform
job that doesn't need the app.

### Built so far

- **The registry.** `services/apps/firstparty.go` builds a manifest for each of the official catalog's apps and
  bundles that isn't the core's, from the catalog (`services/apps/catalog.go`), adding what each asks of a workspace,
  what it requires, its listing and its version. `harbinger migrate` publishes them (`apps.Publish`) as apps owned by
  the install (`owner_kind = platform`, `source = first_party`), verified and public, after validating each against
  the registries every manifest is validated against, and refusing requirements that loop. A manifest changed under
  the same version is refused, so a change takes the next version. Then it keeps each app's installations on its
  current version, the apps they require first: every installation on another moves there, with what it now requires
  installed by the app, any upgrade request for it settled, and an `installation.upgraded` entry in its workspace's
  security log. A slug the registry holds, or the catalog names, can't be registered by anyone else.
- **Its parts.** Each app's catalog entry names the services it's made of (`Services`; Pipeline is `sales`), anything
  else only its own (`Paths`) and its team (`Team`); its pages are its route group in the app. They're deployed as
  one (`harbinger serve --services=pipeline`, or a bundle's `crm-bundle`) and owned as one (`.github/CODEOWNERS`):
  [apps own their parts](architecture.md#apps-own-their-parts).
- **Kinds.** An entry is a foundation app, an app or a bundle. A bundle is an app whose requirements are the apps it
  puts together; in the registry its slug ends in `-bundle` (the catalog's `crm` is `crm-bundle`), since apps and
  bundles share one namespace there.
- **Foundation apps.** Contacts, Customers, Catalog, Invoicing, Scheduling, Inventory, Time, Agreements, Employees and
  Inbox are published like any app, but every workspace has them: installing one or asking for one is 422, no
  installation is ever made of one, and the security log never records one installed. They stay out of sight until an
  installed app uses them.
- **The catalog.** `harbinger migrate` lists each of Harbinger's apps, bundles and foundation apps as it publishes
  them (`publishListings`): its name and purpose from the catalog, its area as its category. Anyone else's app is
  listed once the operator publishes a revision of its listing. `GET /listing-categories` is the categories with how
  many listings each holds, for anyone; `GET /workspaces/{workspaceId}/listings` is the catalog as a workspace sees it,
  searched, filtered and sorted as [search and categories](#search-and-categories) says, each listing saying whether
  the workspace has it (`installation_id`, `included`), who publishes it and whether they're verified, and what it
  adds. Every member may browse it.
- **The Marketplace**, at `/<workspace>/apps`, the sidebar's Marketplace, for every member: the categories with their
  counts beside a search and its filters, and the home's sections (Featured, New and noteworthy, Bundles, then each
  category's first few) as cards, each with its icon, name, what it is and who it's by, its badges and its summary.
  A category, a search and every filter are in the address (`?category=sales`, `?q=pipe&installed=false`), so a view
  can be linked to; `/` puts the cursor in the search. A card leads to its install screen, or, for an installed
  connector (Integrations its primary category), to the workspace's settings › Integrations. What a workspace has
  installed stays on its Overview and in settings › Installed apps.
- **Submitting a listing.** On an app's page in Developer settings › Apps, a public app's owners and admins submit its
  listing (name, summary, description, one to three categories) for review
  (`POST /workspaces/{workspaceId}/apps/{appId}/listing-revisions`), and see where each revision stands, with the
  reviewer's reasons when changes were asked for. A revision goes straight to `in_review`: drafts kept between visits
  aren't built. One revision is in review at a time; while one is, the published listing stays as it is.
- **Review** is the operator's `harbinger listings` commands, as [from draft to published](#from-draft-to-published)
  lists them. A revision is read and decided in its publisher's tenant, and publishing copies it into the catalog's
  listing.
- **The install screen**, at `/<workspace>/apps/<slug>`: what it is and who it's for, the records it keeps and the
  pages it adds, its configuration's version and how far along it is (a planned app does nothing yet, and the screen
  says so; one in development, such as Field service, works once installed), the apps installed with it (each with what it may do), those installed already, those included
  in every workspace (never as added), and what it may do, each scope with its reason. An owner or admin installs it
  after confirming, or removes it; a member asks them. A foundation app's screen says which installed apps use it, with
  nothing to install or remove.
- **Requirements.** Any app's manifest may require Harbinger's own apps (`requires`, each with a range `>=N`), never a
  bundle. Installing resolves them as a graph, deepest first, and installs those the workspace lacks in the same
  transaction, each its own installation (`via = requirement`) and its own `installation.created` entry naming the app
  it came for (`required_by_app_id`). A requirement that can't be met, an app this install can't install or one at a
  version out of range, is 422, saying which. Removing an app another installed app requires is 409, naming them. One
  install, approval or removal at a time a workspace, so nothing required is removed under an install that needs it.
- **How it came.** An installation records where it was chosen (`via`: `marketplace` for the Marketplace and Harbinger's
  apps, `link`, `own_workspace`, `requirement`) and the configuration version it installed (`configuration_version`).
- **Installed is checked** through apps' client (`Installed`, `InstalledApps`): the foundation apps and the
  workspace's active installations. Tenants' entitlements say them (`apps`), and an operation that declares its app
  (`httpapi.App`) is 404 at the edge in a workspace without it.
- **An app's pages follow its installation.** A group of the workspace's sidebar can name its app (`app` in
  `web/app/app/[workspace]/nav.ts`), and is listed only where the app is installed; the app's pages sit under a route
  group whose layout answers not found elsewhere (Field service's `(field-service)`), as its operations do.
- **Listings.** A manifest's `listing` says who the app is for (`audience`), what installing it adds (`adds.objects`,
  `adds.pages`) and the tags that match it to a business (`tags.activities`, `tags.sizes`, `tags.sells`, by the
  official catalog's slugs, which the onboarding reads). Its purpose, in a line, is its `description`. What it may do
  is its installation's scopes, and what it brings, its `requires`.

## The self-hosted catalog

Each install's catalog is its own. On a self-hosted install it holds the first-party apps, and whatever its own
workspaces register and list, reviewed by its own operator.

| Option                                                                         | For                                                                                                      | Against                                                                                                                                                                  |
| ------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Its own catalog only** (recommended)                                         | Nothing calls out; nothing to trust but its own operator; every listing it shows can be installed on it. | A third-party app built for Cloud isn't found on a self-hosted install unless its developer registers there too.                                                         |
| A feed of Cloud's listings, opted into, from which the operator imports an app | Self-hosted installs find third-party apps without each developer registering on each.                   | A third-party app registered on Cloud has its OAuth client and keys on Cloud's authorization server: importing it means a second registration the developer must accept. |
| Browsing Cloud's marketplace live                                              | The widest catalog.                                                                                      | Installs that run offline or air-gapped can't; it puts Cloud in the path of every self-hosted install.                                                                   |

**Recommended: its own catalog only, for now.** When third-party apps ask to reach self-hosted installs, the second becomes
an opt-in feed: a signed list of listings whose publishers chose it, each with a manifest URL the operator imports the
way an OAuth client's metadata document is imported today, so the developer's app registers on that install with its
consent.

## Paid listings

Only a seam. A listing revision has `plans`, each with a name and a kind; the only kind accepted is `free`, and an
installation records the plan it chose. When paid plans come, a plan's kinds are flat and per unit, a verified
publisher sets them, and a workspace's installation of one is billed through its entitlements, a line on its own
bill, where the install bills. Where billing is off, a paid plan isn't offered. Payouts aren't designed here.

Harbinger's own apps are free on every plan: the plans sell capacity, never features ([pricing](../product/pricing.md)).

## The data model

Every table is apps', in its schema. A publisher's drafts are tenant-owned, in the publisher's tenant, under forced
row-level security; what the catalog shows is global, as `apps.apps` is, and read by anyone.

| Table                                  | Holds                                                                                                                                                                                                                          | Tenant-owned         |
| -------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | -------------------- |
| `apps.apps` (changes)                  | Gains `visibility` (`private`, `public`). `source`'s `first_party` covers the binary's apps too. `owner_kind` `platform` remains for what the install owns: its local client, and first-party apps until it names a publisher. | No                   |
| `apps.publishers`                      | A workspace's publisher profile: `workspace_id`, name, handle (unique), website, support address, and its verification: the domain's ID, granted, lapsed or revoked, and why.                                                  | No: it's public      |
| `apps.categories`                      | The install's categories: slug, name, summary, position. Seeded by migration (built).                                                                                                                                          | No                   |
| `apps.listings`                        | One per listed app (built): `app_id`, its state, the published revision's words and categories, the revision in review, when it was featured, the installation count, the search `tsvector`, first published.                  | No: the catalog      |
| `apps.listing_revisions`               | Every revision (built: its fields, categories, state, who submitted it, and the reviewer's reasons; plans, the developer terms accepted and the policy version are to come).                                                   | Yes, the publisher's |
| `apps.installations` (changes)         | Gains the plan chosen and how it came (`marketplace`, `link`, `own_workspace`, `requirement`).                                                                                                                                 | Yes                  |
| `apps.installation_requests` (changes) | Gains `kind` (`install`, `upgrade`), the note, and its requesters (`installation_request_requesters`).                                                                                                                         | Yes                  |
| `apps.held_namespaces`                 | Slugs no registered app may take: every first-party app's, and the core's own namespaces.                                                                                                                                      | No                   |

A published revision is copied into `listings` when it's published, so the catalog never reads a tenant's table. The
installation count is a bucket written as installations are made and removed, never counted across tenants at read.
Screenshots and logos are files on the user-content domain, as avatars are, re-encoded, and named by their revision.

## API operations

Under the house rules: Huma operations, each with a summary, a description and examples; snake_case; empty lists `[]`.

| Operation                                                                                                                        | Who                                                                                                 |
| -------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `GET /workspaces/{workspaceId}/listings` (`q`, `category`, `publisher`, `installed`, `adds`, `kind`, `featured`, `sort`, cursor) | Any member (built). A public `GET /listings` for signed-out pages: anyone, rate-limited by network. |
| `GET /listings/{appSlug}`                                                                                                        | Anyone. An unlisted public app answers too, marked unreviewed.                                      |
| `GET /listing-categories`                                                                                                        | Anyone (built).                                                                                     |
| `GET /publishers/{handle}`                                                                                                       | Anyone.                                                                                             |
| `GET`, `PATCH /workspaces/{workspaceId}/publisher`                                                                               | Owners and admins; session only.                                                                    |
| `POST /workspaces/{workspaceId}/publisher/verification-requests`                                                                 | Owners; session only.                                                                               |
| `GET`, `POST /workspaces/{workspaceId}/apps/{appId}/listing-revisions`                                                           | Owners and admins (built: a `POST` submits for review).                                             |
| `PATCH`, `DELETE .../listing-revisions/{revisionId}`                                                                             | Owners and admins, while it's a draft.                                                              |
| `POST .../listing-revisions/{revisionId}/submissions`                                                                            | Owners and admins; session only.                                                                    |
| `PATCH /workspaces/{workspaceId}/apps/{appId}/listing` (`listed`)                                                                | Owners and admins: delisting and listing again.                                                     |
| `POST /workspaces/{workspaceId}/installations`                                                                                   | Owners and admins; session only, recent sign-in for write or sensitive scopes.                      |
| `PATCH /workspaces/{workspaceId}/installations/{installationId}`                                                                 | Owners and admins: accept an upgrade, suspend, resume.                                              |
| `DELETE /workspaces/{workspaceId}/installations/{installationId}`                                                                | Owners and admins.                                                                                  |
| `GET`, `POST /workspaces/{workspaceId}/installation-requests`                                                                    | Any member asks; owners and admins see every one.                                                   |
| `PATCH /workspaces/{workspaceId}/installation-requests/{requestId}` (`state`)                                                    | Owners and admins approve or decline.                                                               |

Installing, approving and accepting an upgrade are session only: what reaches a workspace is a person's decision, never
an app's, as narrowing a grant is. A new version of one of Harbinger's own apps needs no decision: it was reviewed in
this repository's pull request, and installing the app was the decision to run it as the platform carries it.
Another workspace's listing revision, installation or request is 404. Review and verification are operator commands,
not operations.

## Events

Apps publishes these on the bus ([the event spine](events.md)), in its namespace, each with the scope a subscriber
needs, as every event type declares:

| Event                                                                                                                    | When                                                   |
| ------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------ |
| `app.listing.submitted`, `.published`, `.changes_requested`, `.delisted`, `.removed`                                     | A listing moves. In the publisher's workspace.         |
| `app.publisher.verified`, `.verification_lapsed`, `.verification_revoked`                                                | A publisher's verification changes. In its workspace.  |
| `app.installation.created`, `.upgrade_requested`, `.upgraded`, `.upgrade_declined`, `.suspended`, `.resumed`, `.removed` | An installation changes. In the installing workspace.  |
| `app.installation_request.created`, `.approved`, `.declined`                                                             | A member's request moves. In the installing workspace. |

An app's own webhook receives its installations' events, without the `app.` prefix (`installation.created`), signed
as every delivery is. Apps follows tenants' `workspace.domain.removed`, for verification, and `workspace.deleted`,
which removes its installations and its listings.

## The security log

Added to [apps.md's table](apps.md#the-security-log):

| Action                                                                                               | Log                       | Email                                        |
| ---------------------------------------------------------------------------------------------------- | ------------------------- | -------------------------------------------- |
| `app.listing.submitted`, `.published`, `.changes_requested`, `.delisted`, `.removed`                 | The publisher's workspace | Its owners and admins, for all but submitted |
| `app.publisher.verification_requested`, `.verified`, `.verification_lapsed`, `.verification_revoked` | The publisher's workspace | Its owners                                   |
| `app.first_party_publisher.named`                                                                    | The workspace named       | Its owners                                   |
| `installation.requested`, `.request_approved`, `.request_declined`                                   | The installing workspace  | Owners and admins; the requesters            |
| `installation.upgrade_declined`, `.resumed`                                                          | The installing workspace  | Owners and admins                            |

An operator's action has no person as its actor, as complimentary grants don't: the log says the operator did it.

## Naming

What a business installs is an **app**, and Harbinger's own are **Harbinger's apps**, made by Harbinger, beside apps
made by anyone else. One word for one thing: the marketplace, the sidebar, the API and the site all say app.

**Which word where.** "App" everywhere a person reads it: the marketplace, buttons, the sidebar, the site, the API's
paths (`/installations`, `/listings`, `/authorized-apps`). "Applications" stays only as the title of a person's
Settings › Applications, where it's the long form beside Sessions and Tokens, the pattern people know from other
settings pages. A first-party app others require is a **foundation app**. What an app registers is namespaced by its
key: `<app>.<resource>:<action>` for a scope, `<app>.<resource>.<action>` for an event.

**Where "module" stays:** a Go module (`go.mod`) and "a module of the modular monolith" (`internal/service`), which
are Go's and architecture's words for a package; and the brand's **module**, the square the marks and corners are drawn
from (`brandModule`, `ModuleCorners`, [the brand](../design/brand.md)), which names a shape, not a product.

## Seeded data

The seed has the workspace Harbinger (`harbinger`), owned by Avery Brooks, with `harbinger.test` verified and not billed, as
[Harbinger's own publisher](#harbingers-own-publisher) says, and a developer's workspace, Kestrel Labs
(`kestrel-labs`), owned by Drew Patel. Each publishes an app, registered and published as its team would through the
API, so there's always a first-party side and a third-party side to build against
([`internal/seed`](../../internal/seed/seed.go), seeded by the apps service's seeder):

| App                           | Owned by     | What's seeded                                                                                                                                         |
| ----------------------------- | ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Daily Digest (`daily-digest`) | Harbinger    | Public, asking people for access (OAuth) and workspaces for `members:read` and `teams:read`. Jordan Lee, a member, has asked Northwind Supply for it. |
| Form Relay (`form-relay`)     | Kestrel Labs | Public, asking workspaces for `members:read` and `teams:read`. Installed on Northwind Supply by Sam Rivera, its owner, accepting version 1.           |

Their IDs and client IDs are fixed. Seeding what's missing leaves an app, an installation or a request that exists as
it is; resetting puts each back as written: undeleted, version 1 current with no draft, its client secrets revoked,
installed and asked for exactly where it's seeded. Both apps' listings are seeded published, each with one
published revision (`seed.App.Listing`): Daily Digest in Work, Form Relay in Marketing and Integrations. The catalog's
home features Pipeline, Support desk, Projects and Form Relay (`seed.Featured`), as an operator would choose them.

Seeded workspaces also have Harbinger's own apps installed where `seed.Installs` names them, each with what it
requires, as a seeded owner adding it would: Northwind Supply has Pipeline (`pipeline`), installed by Sam Rivera, so
selling is tried there; the demo has Field service (`field-service`), installed by Avery, so its jobs and dispatch
board show. Either mode installs one that's missing and never removes one, which would take what the workspace keeps
in it.
selling is tried there, and so does the demo, installed by Avery Brooks, so its deals answer. Either mode installs one that's missing and never removes one, which would take what the
workspace keeps in it.

## Phasing

Relative to [apps.md's phases](apps.md#what-ships-when):

| Phase                   | Ships                                                                                                                                                                                                                            |
| ----------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 2. Installable apps     | As apps.md has it, plus: an app's visibility; installing a public app from its link; members' requests; upgrade requests with declining; uninstalling.                                                                           |
| 2½. The marketplace     | Publisher profiles; listings and their revisions; categories; review and verification by command; the catalog's search; the marketplace's pages on the app's host; held namespaces; sensitive scopes.                            |
| Harbinger's apps        | First-party apps: manifests and listings in the binary, written at migrate; the first-party publisher; installed is on, with the edge's 404; `requires`. Before the first of Harbinger's apps, so none is ever built outside it. |
| 3. Extending the inside | As apps.md has it; registries are written by apps, first-party first.                                                                                                                                                            |
| Later                   | Paid plans; a shared catalog feed for self-hosted installs; an operator console; configured apps (`manifest_version` 2).                                                                                                         |

## Decided

Each with the alternative it was chosen over.

<<<<<<< HEAD

| Decision                                                | Decided                                                                                                                                                                                                       | Otherwise                                                                                                                                        |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| What a business installs is called                      | **An app**: one word; "Applications" only as Settings › Applications' title ([naming](#naming)).                                                                                                              | Modules stay a kind of app, and two words describe one thing.                                                                                    |
| Where the marketplace's pages live                      | **The app's host** (`app.useharbinger.com/marketplace`), readable signed out, since installing needs the session there. Add `marketplace` to the reserved slugs before it's served.                           | www, which then calls the API, and stops being a site that calls nothing.                                                                        |
| What it's called                                        | **Marketplace**, since it has room for paid plans; the sidebar's way in says Marketplace too.                                                                                                                 | Apps, or an app directory.                                                                                                                       |
| Who may list                                            | **Any workspace, for free listings**; verification for the badge, sensitive scopes, paid plans and logos on consent.                                                                                          | Verified publishers only: safer, and a wall for the first developers.                                                                            |
| Review every revision, or only the first?               | **Every revision**: a listing never changes unseen.                                                                                                                                                           | Only the first, with edits reviewed after they're live: faster for publishers, a window for abuse.                                               |
| What verification asks                                  | **A verified domain, owners with two-factor, a working support address, and the operator's check.**                                                                                                           | The domain alone, automatically: no one answers for it.                                                                                          |
| Public apps installable by link without a listing?      | **Yes**, marked unreviewed, and sensitive scopes only from verified publishers.                                                                                                                               | Listed apps only: every integration waits on review.                                                                                             |
| A self-hosted install's catalog                         | **Its own only**, an opt-in feed later ([the self-hosted catalog](#the-self-hosted-catalog)).                                                                                                                 | A feed from day one, or browsing Cloud's live.                                                                                                   |
| Who publishes first-party apps on a self-hosted install | **The operator's own workspace**, once they name it; the install until then.                                                                                                                                  | Always the install; or the first workspace made, which surprises whoever made it.                                                                |
| What a new workspace starts with                        | **No apps installed**; foundation apps are always there, and the step after making a workspace offers the rest.                                                                                               | A default set, which every workspace then has to remove what it doesn't use from.                                                                |
| Uninstalling a first-party app                          | **Data kept 90 days by default (longer under a policy or hold), exportable whole without the app, then deleted.**                                                                                             | Kept until an owner deletes it: safer for an accident, and data nobody remembers is there.                                                       |
| The marketplace's service                               | **`apps`.**                                                                                                                                                                                                   | A `marketplace` service, reading apps over HTTP for every listing.                                                                               |
| When the Harbinger workspace is made on Cloud           | **Before launch**, with `useharbinger.com` verified on it, and `harbinger` taken by it before anyone else can.                                                                                                | Later, with the slug reserved until then.                                                                                                        |
| =======                                                 |
| Decision                                                | Decided                                                                                                                                                                                                       | Otherwise                                                                                                                                        |
| ------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------ |
| What a business installs is called                      | **An app**: one word; "Applications" only as Settings › Applications' title ([naming](#naming)).                                                                                                              | Modules stay a kind of app, and two words describe one thing.                                                                                    |
| Where the marketplace's pages live                      | **The app's host** (`app.useharbinger.com/marketplace`), readable signed out, since installing needs the session there. Add `marketplace` to the reserved slugs before it's served.                           | www, which then calls the API, and stops being a site that calls nothing.                                                                        |
| What it's called                                        | **Marketplace**, since it has room for paid plans; the sidebar's way in says Add apps.                                                                                                                        | Apps, or an app directory.                                                                                                                       |
| Who may list                                            | **Any workspace, for free listings**; verification for the badge, sensitive scopes, paid plans and logos on consent.                                                                                          | Verified publishers only: safer, and a wall for the first developers.                                                                            |
| Review every revision, or only the first?               | **Every revision**: a listing never changes unseen.                                                                                                                                                           | Only the first, with edits reviewed after they're live: faster for publishers, a window for abuse.                                               |
| What verification asks                                  | **A verified domain, owners with two-factor, a working support address, and the operator's check.**                                                                                                           | The domain alone, automatically: no one answers for it.                                                                                          |
| Public apps installable by link without a listing?      | **Yes**, marked unreviewed, and sensitive scopes only from verified publishers.                                                                                                                               | Listed apps only: every integration waits on review.                                                                                             |
| A self-hosted install's catalog                         | **Its own only**, an opt-in feed later ([the self-hosted catalog](#the-self-hosted-catalog)).                                                                                                                 | A feed from day one, or browsing Cloud's live.                                                                                                   |
| Who publishes first-party apps on a self-hosted install | **The operator's own workspace**, once they name it; the install until then.                                                                                                                                  | Always the install; or the first workspace made, which surprises whoever made it.                                                                |
| A first-party version that asks for more                | **Applies to every installation at once**, in each workspace's security log with both versions and what it added: what it asks for was reviewed in its pull request, and Harbinger's apps track the platform. | Waits for each workspace's owners or admins, as a third-party version does, leaving workspaces on different versions of the platform's own apps. |
| What a new workspace starts with                        | **No apps installed**; foundation apps are always there, and the step after making a workspace offers the rest.                                                                                               | A default set, which every workspace then has to remove what it doesn't use from.                                                                |
| Uninstalling a first-party app                          | **Data kept 90 days by default (longer under a policy or hold), exportable whole without the app, then deleted.**                                                                                             | Kept until an owner deletes it: safer for an accident, and data nobody remembers is there.                                                       |
| The marketplace's service                               | **`apps`.**                                                                                                                                                                                                   | A `marketplace` service, reading apps over HTTP for every listing.                                                                               |
| When the Harbinger workspace is made on Cloud           | **Before launch**, with `useharbinger.com` verified on it, and `harbinger` taken by it before anyone else can.                                                                                                | Later, with the slug reserved until then.                                                                                                        |

> > > > > > > origin/main
