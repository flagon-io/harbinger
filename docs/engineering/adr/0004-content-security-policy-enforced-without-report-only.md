---
title: "0004. Content-Security-Policy enforced without Report-Only"
description: "Both web apps enforce the playbook's policy from the start, with no Report-Only phase."
kind: reference
owner: "@syntaqx"
---

Status: Accepted (2026-12-08). Supersedes [0003](0003-no-content-security-policy-yet.md).

## Context

Sign-in has shipped, so [0003](0003-no-content-security-policy-yet.md)'s condition is met: the apps need a
Content-Security-Policy. The playbook's is nonces for server-rendered pages, `'strict-dynamic'`, `object-src 'none'`,
`base-uri 'none'`, `frame-ancestors 'none'`, `form-action 'self'`, rolled out in `Report-Only` with a reporting
endpoint first, then enforced.

Both apps now render every page per request: the docs did already, and www gives up its prerendered shells for it,
since a shell built ahead of any request can't carry a request's nonce. Neither app loads anything from another
site, so the policy is short. There's still no reporting endpoint, and no traffic but our own to report on.

## Decision

Both apps enforce the playbook's policy (`contentSecurityPolicy` in `web/config`) from the start, in every
environment, with no `Report-Only` phase. It departs from the playbook in two more places:

- **Style attributes are allowed** (`style-src-attr 'unsafe-inline'`). Code blocks color each token with a `style`
  attribute, and React renders `style` props as attributes. Style elements still need the nonce, and scripts get no
  inline allowance at all. An attribute styles only its own element: it can't run script or load anything outside
  what `default-src`, `img-src` and `font-src` already allow.
- **The local dev server is looser**: `next dev` alone, and only with `APP_ENV=local`, may `eval` (React rebuilds
  server errors' stacks in the browser with it) and insert style elements without the nonce (its error overlay
  does).

## Consequences

- An injected script doesn't run, nor does an inline event handler; the pages can't be framed; a form can't post
  anywhere else.
- A violation shows only in the browser's console, where nobody is looking: a script or style we add without the
  nonce breaks the page rather than raising a report: a change to a page is checked in a browser, and a reporting
  endpoint comes with error tracking.
- www renders each page per request instead of serving a prerendered shell first.
- Anything that loads from another site (analytics, a payment widget, user content on a storage host) needs its
  origin added to the policy, reviewed like code.
