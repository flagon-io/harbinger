---
title: Engineering
description: How Harbinger is built, run and changed, for the team. Never shown in production.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-08
---

The engineering docs live with the code, where they change in the same pull request as what they describe. The rules
every change follows are in [AGENTS.md](../../AGENTS.md); the rest is here:

| Page                                                     | What it covers                                                                                  |
| -------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| [Architecture](architecture.md)                          | How it's built, and why: the services, how they talk, tenancy, requests, the web apps, data.    |
| [Events and the outbox](events.md)                       | The design for side effects and events: the outbox, the log, followers, behind a pooler.        |
| [Objects and fields](objects-and-fields.md)              | The design for the data model: objects, field types, custom fields, versioned configuration.    |
| [Time, place and money](time-place-money.md)             | The design for time, calendars and recurrence; addresses and areas; money, tax and entities.    |
| [A record's life](records-life.md)                       | The design for history, the timeline, comments, tasks, files and tags on any record.            |
| [Workflows and automation](workflows.md)                 | The design for automation: triggers, conditions, steps, durable runs, and the builder.          |
| [Approvals](approvals.md)                                | The design for sign-off: requests, policies, approvers, delegation, deadlines, the trail.       |
| [Notifications](notifications.md)                        | The design for telling members: the inbox in real time, email, digests, choices, mentions.      |
| [Messaging](messaging.md)                                | How a workspace emails and texts its contacts: senders, templates, consent, checks, the log.    |
| [Locale and offline sync](locale-and-offline.md)         | The design for languages, formats and right to left, and the offline sync contract.             |
| [Deployment](deployment.md)                              | The environments, shipping to them, the images, and rolling back.                               |
| [Apps, authorization and MCP](apps.md)                   | How apps reach a person's workspaces, by OAuth and the MCP server, what grows from it, and why. |
| [The marketplace](marketplace.md)                        | How apps are listed, found and installed, and how Harbinger's own apps are apps like any other. |
| [Workspaces and their members](workspaces.md)            | How a workspace works for a team: roles, invitations, members and settings.                     |
| [Permissions](permissions.md)                            | Who may do what: declared permissions, roles, teams, and the object, record and field levels.   |
| [The filter language and views](filters.md)              | One filter language for lists, views and rules: its JSON form, operators, paging and SQL.       |
| [Search](search.md)                                      | Finding records by words and by meaning, filtered by permission: the index, ranking, agents.    |
| [Sandboxes](sandboxes.md)                                | The design for a workspace's sandboxes: copied configuration, anonymized data, promotion.       |
| [Verified domains and single sign-on](single-sign-on.md) | How a workspace proves a domain, what it unlocks, and the design for single sign-on.            |
| [The routing engine](routing.md)                         | How stops are ordered and assigned to vehicles: our model, the engine, its fallback, settings.  |
| [Maps](maps.md)                                          | Map tiles from our own storage: one PMTiles archive, served by the app, drawn by MapLibre GL.   |
| [Places and geocoding](places.md)                        | Addresses kept once, placed behind a provider, with precision and source, read without one.     |
| [Compliance's foundation](compliance.md)                 | The jurisdiction rules engine and its dataset, keeping the rules current, and the invariants.   |
| [Secrets at rest](secrets.md)                            | How secrets kept for use are sealed, the install's keys, rotating them, and re-sealing.         |
| [Reporting](reporting.md)                                | The design for numbers over any object: aggregates, metrics, dashboards, scheduled reports.     |
| [Connectors and sync](connectors.md)                     | How accounts at other systems are connected, calendar sync both ways, and how it's proven.      |
| [Billing and entitlements](billing.md)                   | Billing on or off, entitlements, the payment provider, and how an invoice is worked out.        |
| [Operators and the console](operators.md)                | Who runs an install, the console they run it from, and what they may see and do.                |
| [Forms, portal and documents](forms-portal-documents.md) | The design for public forms, the portal, external accounts, documents and signing.              |
| [The assistant](assistant.md)                            | The side-panel assistant and onboarding interview: the ai service, its providers and its tools. |
| [Import and export](import-and-export.md)                | The seam every service and app exports and imports through, the archive, and the import ledger. |
| [Accessibility checks](accessibility.md)                 | What checks each page's accessibility, running the checks, and allowing a known exception.      |
| [Observability](observability.md)                        | What goes to PostHog (errors, analytics), what never does, and how to turn it off.              |
| [Landing changes](landing-changes.md)                    | How work gets to `main`: pull requests that pass on their own, merged as soon as they're ready. |
| [Before real users](go-live.md)                          | What's left to do before Harbinger is ready for real people.                                    |
| [Open work](open-work.md)                                | What's decided or found but not built yet, with enough on each to start it.                     |

Each page says what we have and why, beside the part of the system it describes, and changes with it. Where a choice
waits on something, the page says what would reopen it.

## Team sections

Product, Engineering, Design and Design system are the team's: the docs show them, to the right of the header's tabs,
everywhere but production, and production answers 404 for every page in them. It's decided as each request is served,
from `APP_ENV`, so one image is right in every environment.

## Writing the team's docs

Every folder of the repository's `docs/` is one of those sections (`docs/product/`, `docs/engineering/`,
`docs/design/`), and each markdown file in it, `.md` or `.mdx`, is a page: GitHub shows it as written, and the docs
site renders it at the folder's address. A folder's `index.md`, or its `README.md`, is its first page, and folders
inside a section are groups in its sidebar. A new folder at the top of `docs/` needs its section in
[`web/docs/lib/sections.ts`](../../web/docs/lib/sections.ts) first, so it's hidden in production like the rest.

The design system, `@harbinger/ui`, isn't here: its pages are the docs site's own
(`web/docs/content/docs/design-system`), at `/design-system`.

- **Frontmatter**: every page starts with its `title`, a one-line `description`, its `kind` (tutorial, how-to,
  reference or explanation), its `owner` (a GitHub user or team) and, for a how-to or an explanation, the day it was
  last `reviewed`. The page's title is its frontmatter's: don't repeat it as a heading. A page past its review window
  gets a weekly issue for its owner.
- **Links** are relative, as GitHub follows them: `[Deployment](deployment.md#rolling-back)`. The site turns a link to
  another page, here or in `web/docs/content/docs`, into that page's address, and a link to anything else in the
  repository, such as `../../internal/httpapi`, into the file on GitHub. The docs' tests fail on a link to a page, heading or file that
  isn't there.
