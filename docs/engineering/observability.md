---
title: Observability
description: What goes to PostHog, what never does, how to turn it off, and where to look.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Our logs say what happened to a request (JSON on stdout, each line with its `request_id`). PostHog says what happened
to people and what broke: error tracking, product analytics, web analytics and session replay, all in one project, its
events tagged with the `environment` that sent them, so staging's and production's sit side by side and filter apart.

## What goes to PostHog

| From                     | What                                                                                                                                                                                                                                  |
| ------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| The API                  | A request that panicked, and a 5xx's cause: the same causes its log line has, with its `request_id`, its route's template, the environment and the build ([`internal/errortracking`](../../internal/errortracking/errortracking.go)). |
| The web apps' servers    | A request that failed as it rendered (`onRequestError` in each app's `instrumentation.ts`), with the proxy's `request_id` and the route's template.                                                                                   |
| The app's server actions | `signed_up`, `signed_in` (with `method`: code or password), `workspace_created` and `invitation_accepted` (with `workspace_id`) ([`web/app/lib/track.ts`](../../web/app/lib/track.ts)).                                               |
| The browser              | Each page viewed, once per path; leaving a page; exceptions, uncaught and those the error boundaries catch; session replay, masked ([below](#privacy)).                                                                               |

An error in PostHog carries the `request_id` its log lines do: search the logs for it to see the whole request.

## Privacy

Chosen so nobody's asked about cookies on the site or the docs, and nothing personal leaves:

- **No cookie, nothing stored.** PostHog runs with memory persistence: no cookie, no local or session storage, so there's
  nothing to consent to. The cost: a visitor is someone new on every full page load (moving between pages in the app
  isn't one), so unique visitors run high and returning ones aren't recognized. PostHog's cookieless mode would count
  visitors better, from a daily hash of their address and browser, but turns session replay off and can't identify
  anyone; memory persistence keeps both, and fingerprints no one.
- **People are their user ID.** Someone signed in is identified by their user's UUID alone (`Identify`, in the account
  menu), and forgotten as they sign out; never a name or an address. A page loaded signed in starts PostHog as them,
  rather than as someone new merged into them on every load. Signing in on a page doesn't merge that page's anonymous
  visitor into them either (`reuseAnonymousId`): what someone did signed out stays anonymous, and a person never
  gathers a new ID each time they sign in. A workspace is an event's `workspace_id`. An anonymous visitor never becomes
  a person.
- **No address, no location.** The proxy passes on only what describes an event's body: never the cookie, an
  authorization, or the visitor's address (`X-Forwarded-For`, `Fly-Client-IP`), and every event says `$geoip_disable`.
  So no country or city in web analytics: the price of PostHog never knowing where anyone is.
- **URLs are cut to their path.** Every URL an event carries, the referrer's included, keeps only its `utm_*`
  campaign: no query string, which can hold a code, a token, an address or a return path, and no fragment
  (`sanitizeEvent` in [`web/config/analytics.ts`](../../web/config/analytics.ts)).
- **Replay masks what's private.** Every input, always. Every word and picture under `data-private`: the sign-in and
  sign-up pages (an address, a code), the product (a workspace, its settings, your account) and the account menu; and
  everywhere for someone who loaded the page signed in. The marketing pages and the docs show their own text.
- **No autocapture.** No clicks, no form contents, no heatmaps: only the events above.

The privacy policy lists PostHog among its processors, with how it's set up ([/privacy](https://useharbinger.com/privacy)).

## How the browser reaches PostHog

Through our own origin: the browser sends to `/ingest`, and each app's proxy passes it on to `POSTHOG_HOST`, or its
assets host for PostHog's own scripts (`ingestTarget`). So the Content-Security-Policy needs nothing
added: `connect-src 'self'`. PostHog's lazily loaded scripts (replay, exception capture, surveys) come from
`/ingest/static/` too: `'strict-dynamic'` trusts a script that our nonced code loads, and each is also given the page's
nonce, as are PostHog's style elements. Ad blockers that drop PostHog's own hosts leave our origin alone.

posthog-js is never in a page's first load: it's imported once the page is idle after hydration
([`web/ui/src/lib/analytics.ts`](../../web/ui/src/lib/analytics.ts)), so `make budgets` doesn't see it. Off, it's never
imported at all.

PostHog's endpoints end in a slash (`/ingest/e/`), so Next's redirect of such paths is off in both apps, and their
proxies redirect every other path instead (`trailingSlashRedirect`).

## Turning it off

Two settings, read as each process starts, by the API and every web app alike:

- `POSTHOG_KEY`: the project's key, or `off`. Required outside local and test: a missing one stops the process, so
  it's never off because someone forgot. A self-hoster without PostHog sets `off`.
- `POSTHOG_HOST`: where PostHog is (`https://us.i.posthog.com`), required with a key. In each `fly.toml`.

Locally, unset is off; set `POSTHOG_KEY` in your shell or a local env file to try it, and the host defaults to the US
cloud. In test it's always off, whatever's set.

Deployed, `POSTHOG_KEY` is a Fly secret on every app of each environment
([deployment](deployment.md#2-secrets)). PostHog's project key is write-only and public by design (it's in every
page), but it's kept with the secrets anyway, so it's set in one place and never printed.

## Source maps

The browser's exceptions are minified until PostHog has the source maps. On `main`, CI builds each web app with them
and uploads them with PostHog's CLI, then deletes them, so they're never served
([`web/config/sourcemaps.sh`](../../web/config/sourcemaps.sh)). The upload needs a personal API key with PostHog's
"Source map upload" scope alone, as the GitHub Actions secret `POSTHOG_PERSONAL_API_KEY`; without it (a fork, a pull
request, a self-hoster) the build is the same, with no maps. The project (802872) and PostHog's host are build
arguments in [`.github/actions/image`](../../.github/actions/image/action.yml).

## Where to look

In PostHog's project: **Error tracking** for exceptions, grouped, each with its stack, `request_id` and route;
**Web analytics** for pages and referrers; **Product analytics** for the events above; **Session replay** for
recordings, filtered by `environment`. Two of the project's settings matter: session replay is on only if the project
records sessions, and "Discard client IP data" can stay on, since we send none.
