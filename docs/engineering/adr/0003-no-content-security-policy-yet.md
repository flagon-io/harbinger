---
title: "0003. No Content-Security-Policy yet"
description: Neither web app sent a Content-Security-Policy at first. Superseded by 0004.
kind: reference
owner: "@syntaqx"
---

Status: Superseded by [0004](0004-content-security-policy-enforced-without-report-only.md) (2026-12-08)

## Context

The playbook sends a Content-Security-Policy on every HTML response: nonces for server-rendered pages, hashes for
static ones, `strict-dynamic`, `object-src 'none'`, `base-uri 'none'`, `frame-ancestors 'none'`. It's rolled out in
`Report-Only` first, with a reporting endpoint, then enforced.

Both web apps prerender most of their pages, and the docs app is almost entirely static. A nonce must be fresh on
every response, which makes every page it's on render per request and gives up prerendering. Hashes suit static pages,
but they must be computed for each inline script Next.js emits. Neither app has a reporting endpoint to collect
violations during a `Report-Only` rollout.

## Decision

Neither app sends a Content-Security-Policy yet. Everything else in the security baseline is sent on every response
(`web/config`): HSTS, `X-Content-Type-Options: nosniff`, a strict referrer policy, a locked-down permissions policy,
and same-origin opener and resource policies.

## Consequences

- Nothing limits what a script injected into a page could do: we rely on React's escaping, and on not rendering
  untrusted HTML.
- Clickjacking isn't prevented: without `frame-ancestors 'none'` (or `X-Frame-Options`), another site can frame ours.
- This must be settled before sign-in ships, since sign-in is the first page worth attacking: a policy in
  `Report-Only` with a reporting endpoint, then enforced, with nonces where pages are dynamic and hashes where they're
  static.
