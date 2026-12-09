---
title: Landing changes
description: "How work gets to main: pull requests that pass on their own, merged as soon as they're ready."
kind: how-to
owner: "@syntaqx"
reviewed: 2026-12-08
---

Every change reaches `main` as a pull request, and every merge to `main` deploys staging and then production
([Deployment](deployment.md)). So what lands has to be ready on its own, and it should land as soon as it is.

## Each pull request passes on its own

A pull request is squash-merged into one commit, and that commit must pass CI by itself, against the `main` it lands
on: not only as part of a stack, and not once a later pull request arrives. Anything could be the last thing merged
before a deploy, or the commit a revert goes back to.

So a change that tightens a check lands with the fixes it needs:

- **A new lint rule** comes with the code it would flag already fixed, in the same pull request.
- **A new required check**, a CI job or a test that walks every page, comes with whatever it would fail on.
- **A change split across pull requests** is split so each one stands: the schema before the code that needs it
  (expand, then contract, a deploy apart), a client before its first caller.

If the fixes make it too big, land them first, then the rule.

## Merge when ready

Work merges as soon as it's ready: reviewed, green and wanted. Independent pull requests go in parallel, in whatever
order they're done, not one after another in a long serial queue. A queue holds finished work back, piles conflicts up
and puts several changes on staging at once, which makes a problem harder to find. When one pull request depends on
another, it waits only for that one.

## The pull request

- **Squash-merged**, titled as its commit: Conventional Commits, imperative and lowercase
  (`feat(tenants): add tenant creation`).
- **Under about 400 lines**, so it can be read in one sitting. Split it otherwise, along the lines above.
- **The template's four sections**, filled in: why, what, how it was verified, and its risk and rollout
  ([the template](../../.github/pull_request_template.md)).
- **Its tests**, against real Postgres where there's a database, and its docs, in the same change as what they
  describe.
