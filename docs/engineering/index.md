---
title: Engineering
description: How Harbinger is built, run and changed, for the team. Never shown in production.
kind: explanation
owner: "@syntaqx"
reviewed: 2026-12-08
---

The engineering docs live with the code, where they change in the same pull request as what they describe. The rules
every change follows are in [AGENTS.md](../../AGENTS.md); the rest is here:

- [Architecture](architecture.md): how it's built, and why.
- [Deployment](deployment.md): the environments, and shipping to them.
- [Apps, authorization and MCP](apps.md): how apps reach a person's workspaces, by OAuth and the MCP server, and
  what grows from it ([ADR 0005](adr/0005-apps-and-oauth.md)).
- [Before real users](go-live.md): what's left to do before Harbinger is ready for real people.
- [Decisions](adr/README.md): where we depart from the playbook, and why.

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
