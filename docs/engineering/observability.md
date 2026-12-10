---
title: Observability
description: What goes to PostHog, what never does, how to turn it off, and where to look.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

Our logs say what happened to a request (JSON on stdout, each line with its `request_id`). PostHog says what happened
to people and what broke: error tracking, product analytics and web analytics, all in one project, its events tagged with the `environment` that sent them, so staging's and production's sit side by side and filter apart.

## What goes to PostHog

| From                     | What                                                                                                                                                                                                                                  |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The API                  | A request that panicked, and a 5xx's cause: the same causes its log line has, with its `request_id`, its route's template, the environment and the build ([`internal/errortracking`](../../internal/errortracking/errortracking.go)). |
| The web apps' servers    | A request that failed as it rendered (`onRequestError` in each app's `instrumentation.ts`), with the proxy's `request_id` and the route's template.                                                                                   |
| The app's server actions | `signed_up`, `signed_in` (with `method`: code or password), `workspace_created` and `invitation_accepted` (with `workspace_id`) ([`web/app/lib/track.ts`](../../web/app/lib/track.ts)).                                               |
| The browser              | Each page viewed, once per path; leaving a page; exceptions, uncaught and those the error boundaries catch. Nothing else ([below](#privacy)).                                                                                         |

An error in PostHog carries the `request_id` its log lines do: search the logs for it to see the whole request.

## Privacy

Our sites need no cookie banner, and nobody's asked to consent to anything: analytics store nothing on anyone's
device, measure one purpose (how the sites and the product are used), and keep no address. Consent for storing or
reading something on a device is required only when it isn't strictly necessary (the EU's ePrivacy rules, and the
regulators' exemption for audience measurement that's single-purpose, never cross-referenced and keeps no full
address); storing nothing needs none. The only cookies are the ones the sites need: the session, and the choices you
make (theme, sidebar, the last workspace).

- **Nothing stored on the device.** PostHog runs with `persistence: "memory"`: no cookie, nothing in local or session
  storage, on the site, the docs and the app alike, signed in or not. The cost: a visitor is someone new on every full
  page load (moving between pages in the app isn't one), so unique visitors run high and returning ones aren't
  recognized. PostHog's cookieless mode would count visitors better, from a daily hash of their address and browser,
  but needs that address, which our proxy never passes on, and can't identify anyone signed in; memory persistence
  needs neither, and fingerprints no one. posthog-js checks that storage works by writing a test value and removing it
  at once: nothing is kept.
- **Nothing that needs the device, or records it.** Session replay is off (`disable_session_recording`), and so are
  surveys, product tours, conversations, web experiments and feature flags (`advanced_disable_flags`, which also stops
  PostHog's remote configuration, so no setting in the project can turn any of these on). No autocapture: no clicks,
  rage or dead clicks, no form contents, no heatmaps and no web vitals; only the events above.
- **Session replay stays off.** If it's ever wanted, it's something a person opts into, never a default, and it masks
  everything: every input, every word and every picture (`session_recording` in
  [`analytics-config.ts`](../../web/ui/src/lib/analytics-config.ts) masks all of it already, should it be turned on).
  Recording a session without asking is never an option.
- **Global Privacy Control is honored.** A browser that sends it (`Sec-GPC: 1` on its requests, or
  `navigator.globalPrivacyControl`) is never measured: the server hands the page no analytics settings, the page never
  imports posthog-js, the server actions send none of their events for it, and `/ingest` drops anything it carries
  without passing it on. Errors the servers hit are still reported, to be fixed.
- **People are their user ID.** Someone signed in is identified by their user ID alone (`Identify`, in the account
  menu), held in the page's memory and forgotten as they sign out or leave; never a name or an address. A page loaded
  signed in starts PostHog as them, rather than as someone new merged into them on every load. Signing in on a page
  doesn't merge that page's anonymous visitor into them either (`reuseAnonymousId`): what someone did signed out stays
  anonymous, and a person never gathers a new ID each time they sign in. A workspace is an event's `workspace_id`. An
  anonymous visitor never becomes a person.
- **No address, no location.** The proxy passes on only what describes an event's body: never the cookie, an
  authorization, or the visitor's address (`X-Forwarded-For`, `Fly-Client-IP`), and every event says `$geoip_disable`.
  So no country or city in web analytics: the price of PostHog never knowing where anyone is. The project's "Discard
  client IP data" setting must be on as well, so PostHog keeps not even the address of our proxy.
- **URLs are cut to their path.** Every URL an event carries, the referrer's included, keeps only its `utm_*`
  campaign: no query string, which can hold a code, a token, an address or a return path, and no fragment
  (`sanitizeEvent` in [`web/config/analytics.ts`](../../web/config/analytics.ts)).

The signed-in product measures in the browser, as the site does, rather than moving its events to the server: the page
holds the person's ID in memory, so nothing is read from the device either way, and the browser alone sees which pages
someone views and the errors they meet. The few steps that happen on the server (signing up and in, making and joining
a workspace) are sent from there, by the person's ID.

The browser checks in [`web/a11y/tests/privacy.spec.ts`](../../web/a11y/tests/privacy.spec.ts) prove it, against the
production builds with analytics on: every page of the site, the docs and the app's sign-in and sign-up sends its
events and leaves nothing on the device, the signed-in app adds nothing to what the app itself keeps, and Global
Privacy Control, either way it's sent, stops analytics before they start.

The privacy policy lists PostHog among its processors, with how it's set up ([/privacy](https://useharbinger.com/privacy)).

## How the browser reaches PostHog

Through our own origin: the browser sends to `/ingest`, and each app's proxy passes it on to `POSTHOG_HOST`, or its
assets host for PostHog's own scripts (`ingestTarget`). So the Content-Security-Policy needs nothing
added: `connect-src 'self'`. PostHog's lazily loaded scripts come from `/ingest/static/` too: `'strict-dynamic'` trusts a script that our nonced code loads, and each is also given the page's
nonce, as are PostHog's style elements. Ad blockers that drop PostHog's own hosts leave our origin alone.

posthog-js is never in a page's first load: it's imported once the page is idle after hydration
([`web/ui/src/lib/analytics.ts`](../../web/ui/src/lib/analytics.ts)), so `make budgets` doesn't see it. Off, or for a
browser sending Global Privacy Control, it's never imported at all.

PostHog's endpoints end in a slash (`/ingest/e/`), so Next's redirect of such paths is off in both apps, and their
proxies redirect every other path instead (`trailingSlashRedirect`).

## Turning it off

Two settings, read as each process starts, by the API and every web app alike:

- `POSTHOG_KEY`: the project's key, or `off`. Required outside local and test: a missing one stops the process, so
  it's never off because someone forgot. A self-hoster without PostHog sets `off`.
- `POSTHOG_HOST`: where PostHog is, required with a key: its US cloud (`https://us.i.posthog.com`), its EU cloud
  (`https://eu.i.posthog.com`), or a PostHog of your own. In each `fly.toml`.

A self-hoster chooses their own PostHog and its region, or none. Harbinger Cloud sends to PostHog's US cloud, and
only ever through each app's own `/ingest`: a visitor's browser never contacts PostHog, and PostHog never learns the
visitor's address ([above](#privacy)).

Locally, unset is off; set `POSTHOG_KEY` in your shell or a local env file to try it, and the host defaults to the US
cloud. In test it's always off, whatever's set.

Deployed, `POSTHOG_KEY` is a Fly secret on every app of each environment
([deployment](deployment.md#2-secrets)). PostHog's project key is write-only and public by design (it's in every
page), but it's kept with the secrets anyway, so it's set in one place and never printed.

## Source maps

The browser's exceptions are minified until PostHog has the source maps. On `main`, CI builds each web app with them
and uploads them with PostHog's CLI, then deletes them, so they're never served
([`web/config/build.sh`](../../web/config/build.sh)). The upload needs a personal API key with PostHog's
"Source map upload" scope alone, as the GitHub Actions secret `POSTHOG_PERSONAL_API_KEY`; without it (a fork, a pull
request, a self-hoster) the build is the same, with no maps. The project (802872) and PostHog's host are build
arguments in [`.github/actions/image`](../../.github/actions/image/action.yml).

## Where to look

In PostHog's project: **Error tracking** for exceptions, grouped, each with its stack, `request_id` and route;
**Web analytics** for pages and referrers; **Product analytics** for the events above, each filtered by
`environment`. The project must have "Discard client IP data" on: the address it would keep is our proxy's, but none
is kept at all.
