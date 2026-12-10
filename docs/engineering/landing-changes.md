---
title: Landing changes
description: "How work gets to main: pull requests that pass on their own, merged as soon as they're ready."
kind: how-to
owner: "@syntaqx"
reviewed: 2026-12-09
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

A pull request runs only the CI jobs its changes can affect: [`scripts/ci-changes.sh`](../../scripts/ci-changes.sh)
reads the paths it changes and says which, erring toward running. A change to the team's docs builds the docs
site's image, not Go's tests or the API's image; a change to the API alone runs Go's tests and builds its image; the
accessibility checks run when a web app, the design system or the checks themselves change. A skipped job counts as
passed. Web always runs, and `main` runs every job before it deploys, so what a narrower pull request didn't check is
caught there and fixed forward. Code that starts reading across folders (a Go test reading a web app's files, an app
importing another's) adds the path to the script, with a case in its test, in the same pull request.

## The Go checks

`make lint-go` runs them, locally and in CI alike, and changes nothing; `make fmt` makes the changes the first two ask
for.

- **gofmt**: the layout.
- **go fix**: its modernizers, which rewrite code to the idioms `go.mod`'s Go version allows (`maps.Copy` for a copying
  loop, `strings.Cut` for `SplitN(…)[0]`, `errors.AsType` for `errors.As`). It fails on any rewrite it would make, so
  raising the Go version brings its idioms with it.
- **The module**: `go mod tidy -diff` fails when `go.mod` or `go.sum` lists too much or too little, and
  `go mod verify` when a module in the cache isn't what `go.sum` says it is.
- **go vet**, then **golangci-lint**, with every analyzer vet has but `fieldalignment` and `shadow`, and the linters
  [`.golangci.yml`](../../.golangci.yml) enables, each with its reason beside it. A finding is fixed, not silenced:
  where the code is right as it is, a `//nolint:<linter>` on that line says why, and `nolintlint` fails one that
  doesn't, or that suppresses nothing.

The Go tests (`make test-go`, and `make test-race` in CI) run in a new order each time (`-shuffle=on`), so a test that
only passes after another has run fails here rather than by chance later. A failure prints its seed;
`go test -shuffle=<seed>` runs that order again.

Left off on purpose, until something changes:

- **`errchkjson`**: its findings are JSON written to a response or marshalled in a test, where there's no one to tell
  of an error.
- **`musttag`**: it knows `encoding/json`'s functions, which depguard refuses, not v2's. v2 matches names exactly, so a
  test decoding into a struct missing its tags fails on its own.
- **`nilnil`**: an operation answering 204 returns `nil, nil`, as Huma has it.
- **`canonicalheader`**: our headers keep the spelling their specifications give (`MCP-Protocol-Version`,
  `RateLimit-Policy`), and `http.Header` canonicalizes them anyway.
- **`testifylint`**: we don't use testify.

## Merge when ready

Work merges as soon as it's ready: reviewed, green and wanted. Independent pull requests go in parallel, in whatever
order they're done. When one pull request depends on another, it waits only for that one.

**Through the merge queue.** A pull request that's green turns on auto-merge, and enters `main`'s merge queue as
soon as its own checks pass. The queue tests it on top of `main` and everything queued ahead of it, up to five pull
requests to a group, and lands the group only if that passes. A pull request that passed against an older `main`
can't break the newer one, so no pull request needs to be brought up to date to merge, and none is rebased only to
stay current. A group that fails is taken apart: the pull requests ahead of the failure land, the one that failed
leaves the queue with its result, and the rest are tested again without it.

**Push only to fix.** Every push to a pull request runs its checks again. Push when its checks fail on its own code
or it conflicts with `main`, and bring each fix in as one push.

## The pull request

- **Squash-merged**, titled as its commit: Conventional Commits, imperative and lowercase
  (`feat(tenants): add tenant creation`).
- **One per effort**, with its follow-ups folded in rather than opened as pull requests of their own. Size is no
  reason to split one; split only what can land and be rolled back on its own.
- **The template's four sections**, filled in: why, what, how it was verified, and its risk and rollout
  ([the template](../../.github/pull_request_template.md)).
- **Its tests**, against real Postgres where there's a database, and its docs, in the same change as what they
  describe.
