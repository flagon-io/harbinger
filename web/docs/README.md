# Harbinger's docs

The documentation site, served at `docs.` on each environment's domain. Fumadocs only compiles and indexes the
content (`fumadocs-core`, `fumadocs-mdx`); every page's UI is ours, from `@harbinger/ui`.

| Path                       | What                                                                                                                                |
| -------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| `content/docs/<section>`   | A public section each, its own sidebar: `meta.json` orders it                                                                       |
| `../../docs/<section>`     | The team's sections, plain markdown in the repository's `docs/` (`lib/repo-docs.ts`): relative links become the site's or GitHub's  |
| `lib/sections.ts`          | The sections, as the header's tabs: the public ones left, the team's (Product, Engineering, Design, Design system) right            |
| `lib/team.ts`              | Whether this server shows the team's sections: everywhere but production, read per request                                          |
| `lib/site.ts`              | Each environment's addresses, for links between the sites                                                                           |
| `lib/rehype-hosts.ts`      | Production's addresses in a page's text and code, shown as this environment's: write `https://api.useharbinger.com`, never `.dev`   |
| `lib/llms.ts`              | What agents read: `llms.txt`, each page's markdown (`/get-started.md`) and `llms-full.txt`, every link this environment's           |
| `components/site/`         | The header, tabs, sidebar, the phone's menu, table of contents, search, page actions and credits                                    |
| `scripts/page-history.mjs` | Who wrote each page and who last changed it, from git, into `.page-history.json`                                                    |
| `lib/links.test.ts`        | Every link in the pages, sidebars and components goes to a real page and heading; external ones are https                           |
| `lib/freshness.ts`         | Every page's kind, owner and review date; a stale page (a how-to after six months, an explanation after a year) gets a weekly issue |

Every page renders as it's served: one image runs in every environment, and the team's sections exist everywhere but
production, where their pages, markdown, search results and links are all absent (404 for a page).

Agents read the site as markdown, as [llmstxt.org](https://llmstxt.org) lays out: `llms.txt` lists every page by
section, each a link to its markdown, and the team's sections only where they show. A page's markdown is at its address
with `.md`, and at its own address for a request that accepts `text/markdown`; the page names it, and the `llms.txt`
covering it, in its `Link` header and as `<link rel="alternate" type="text/markdown">`. www, the app and the API each
serve an `llms.txt` of their own (`@harbinger/config/llms` writes the format), pointing here.

The team's docs are written in the repository's `docs/`, a folder a section, so they read the same on GitHub; how to
write one is in [docs/engineering/index.md](../../docs/engineering/index.md#writing-the-teams-docs).

`make dev` at the repository's root runs it on http://localhost:3001 beside the product.
