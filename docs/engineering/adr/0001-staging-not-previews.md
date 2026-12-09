---
title: "0001. Staging, not previews"
description: One long-lived staging, deployed from main, instead of an environment for each pull request.
kind: reference
owner: "@syntaqx"
---

Status: Accepted (2026-12-08)

## Context

The playbook prefers an environment per pull request, a preview, to a long-lived staging: each change is seen running
on its own before it merges, and nothing drifts. Harbinger has no production yet, a team of a few, and every cost
counts until someone buys it.

## Decision

One long-lived environment, staging, deployed from `main` on every push that passes CI. No previews.

Staging keeps to the playbook's terms for one: it's changed only by the pipeline, never by hand; its configuration is
code (`.deploy/fly/staging/`); and it's redeployed from `main` with every change.

## Consequences

- A change is seen running only after it merges. Until then, `make dev` and CI are the checks.
- Two changes merged close together reach staging together; a problem is bisected by reverting.
- Staging's data is shared by everyone testing on it.
- Previews become worth their cost once several people change things at once, or once production exists and staging
  becomes the last stop before it. The pipeline is already parameterized by environment, so a preview is a new
  environment name, its apps, and a workflow to create and destroy them per pull request.
