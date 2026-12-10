---
title: Positioning
description: "The north star, and what we lead with: Harbinger Cloud first, open source as a plain fact, no gated features, and support by plan."
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-09
---

Harbinger is a product of Flagon, Inc. People use it in one of two ways: on **Harbinger Cloud**, which Flagon runs, or
on their own servers, from the open-source repository. We lead with Cloud. Open source is true, stated plainly and easy
to find, but it isn't the pitch.

## The north star

**Harbinger is the one place a business runs on, so it doesn't need a stack of separate tools.** Every capability in
it is optional: a business uses what it needs and leaves the rest off. And where a business already uses a tool it
likes, Harbinger integrates with it rather than asking it to switch, so it gets the best of both.

Every product decision answers to this. Which work Harbinger does itself and which it hands to another tool, and what
every connector ships, is [replace or integrate](universal-capabilities.md#replace-or-integrate).

### Integrate first; build when it can be immaculate

This is the most important part of the north star, and it's Flagon's own philosophy: quality over quantity, and build
up, not sideways ([Flagon's values](https://flagon.io/handbook/values)).

Harbinger will cover every category in time. But it ships its own version of something only when that version can be
exceptional, never a stab at it. Until then, an integration fills the gap: a business can always use a connector for a
category or a kind of business before Harbinger makes its own.

So the first suites ship first and are made great: the CRM, then field operations, with placement taking field
operations' place only if a design partner commits to it. Wider coverage comes as those are
great and as we have the hands for it. Integrations carry the rest meanwhile, which is why the connector framework comes
before the breadth. The waves in [Core and apps](core-and-apps.md#sequencing) are an order of intent, not a promise.

## Cloud first

Most businesses want the work done, not a system to run. Cloud is the whole suite, hosted by the people who build it,
with a free allowance every month, so it's the path the site and the docs put first:

- **Every primary call to action** goes to signing up for Cloud.
- **The docs open with Cloud**: get started is sign up, make a workspace, invite your team. Self-hosting is a page you
  can find, not the opening.
- **Pricing is Cloud's.** How it works, and why, is [Pricing](pricing.md); every other page links there rather than
  repeating a rate.

## Open source, as a fact

The repository is open source under the MIT License, every line of it. We say so wherever it's relevant (the footer,
the open source page, a pricing question, the README) and never hide it, soften it or put it behind a form. We also
don't make it the headline: it's how Harbinger is built, not what it's for.

When the site talks about self-hosting, it's honest about what that takes: your own infrastructure, your own AI keys,
email provider and storage, and community support with no guarantees.

## No gated features

There are no cloud-only features, and there never will be: no enterprise edition, no separately licensed code, nothing
held back. Self-hosted gets every Harbinger app and every feature, single sign-on, SCIM and audit logs included. Cloud is how
we host Harbinger, not what unlocks it. Cloud's two plans, Free and pay as you go, differ in capacity, never features:
Free holds up to three members, and pay as you go any number, never priced per seat. Packages and Enterprise sell care,
commitments and a fixed bill, never code.

So no page, ours or an app's, may describe a feature as available only on Cloud, only on a plan, only with a package
or only on Enterprise. If a feature exists, everyone has it.

## Support by plan

| Who                                | Support                                                                                                                 |
| ---------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Every Cloud workspace, on any plan | Community, on [Discord](https://discord.gg/dtYQs6rPXN): the team and other users. Security reports are always answered. |
| Pay as you go                      | Email as well, with a reply within one business day.                                                                    |
| The Support package                | Response-time targets, a private channel and onboarding help, on top of pay as you go.                                  |
| Self-hosted installations          | The same community, with no guarantees.                                                                                 |
| Enterprise                         | Dedicated support, shared channels included, on the terms set in its contract.                                          |

Support is one of the ways the plans differ, with capacity; features never are. Faster, committed support is sold as
service (the Support package, or Enterprise's contract), never by holding a feature back.

## What it can be

Breadth is what sets Harbinger apart: one core under very different software, so a business doesn't outgrow it when
it changes. We show that breadth by the patterns a business runs, the archetypes in
[Universal capabilities](universal-capabilities.md#the-archetypes):

- a marketing-and-sales suite;
- field-service operations;
- a general CRM;
- customer journeys across channels;
- ERP-style operations;
- filling openings from a pool of people.

Copy names the pattern, never an industry that runs it or another product that serves it. And it says what can be
built on the core, never that an archetype ships: what's being built is the apps on the site, each saying how far
along it is.

## How each surface says it

| Surface          | Leads with                         | Says about open source                                 | Says about support                               |
| ---------------- | ---------------------------------- | ------------------------------------------------------ | ------------------------------------------------ |
| The site's pages | Cloud, and signing up              | A line in the footer; the open source page; a question | Discord for everyone; Enterprise through contact |
| Pricing          | Free, then pay as you go           | One question, with self-hosting's caveats              | One question: what each plan and package adds    |
| The public docs  | Getting started on Cloud           | Self-hosting, a short honest page                      | Support and community, a page of its own         |
| The README       | Building Harbinger, for developers | The license, plainly                                   | A line pointing to Discord, and one to Cloud     |

Copy follows the [voice](../../web/docs/content/docs/brand/voice.mdx): say what's true, without gush. Open source is
never "the real reason to choose us", and Cloud is never "the full experience".
