---
title: Design
description: How Harbinger looks and works for the people using it. For the team; never shown in production.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-10
---

This section is where we work out how Harbinger looks, reads and behaves for the people who use it, before and while
it's built.

## What goes here

- **Principles**: what every screen holds to, and the reasons behind each.
- **Flows**: how someone gets a job done, from signing up and joining a workspace to an app's daily work, with the
  decisions made along the way.
- **Visual direction**: the brand, its voice, and how a page should feel.
- **Research**: what we've learned from the people we're building for, and what changed because of it.

## Pages

- [Brand system](brand.md): the mark and its lockups, shadcn's look with Acid as the primary color, the type, the
  module, signal and scythe, and the rules they keep.
- [Building on shadcn](shadcn.md): shadcn's look as it ships, its files never edited, the few fixes of ours marked
  with why, the parts every page shares, and an update that takes shadcn's latest and drops what it has since fixed.

The components every site is built from, and the measures, type and color they start from, are the
[design system](../../web/docs/content/docs/design-system/index.mdx)'s: `@harbinger/ui`, in `web/ui`.

Each page is a markdown file in the repository's `docs/design/`, which the docs site renders at `/design`
([Writing the team's docs](../engineering/index.md#writing-the-teams-docs)).
