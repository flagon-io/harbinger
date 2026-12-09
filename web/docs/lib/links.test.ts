import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { test } from "node:test";

import {
  appRoutes,
  componentLinks,
  frontmatter,
  headingAnchors,
  isWellFormedExternal,
  markdownLinks,
  metaLinks,
  metaPages,
  pageUrl,
  referenceAnchors,
  slug,
} from "./links.ts";
import { slugify } from "./reference/operations.ts";
import { githubUrl, type Lookup, resolveRepoLink } from "./repo-docs.ts";
import { isTeamUrl } from "./sections.ts";

const app = join(import.meta.dirname, "..");
const repo = join(app, "..", "..");
const content = join(app, "content", "docs");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? files(path) : [path];
  });
}

test("a page's address drops content/docs, its extension and index (or README)", () => {
  assert.equal(pageUrl("design/index.mdx"), "/design");
  assert.equal(pageUrl("engineering/adr/README.md"), "/engineering/adr");
  assert.equal(pageUrl("design/baselines.mdx"), "/design/baselines");
  assert.equal(pageUrl("design\\components.md"), "/design/components");
});

test("a heading's anchor is github-slugger's, an explicit one wins, and a repeat is numbered", () => {
  assert.equal(slug("The API and webhooks"), "the-api-and-webhooks");
  assert.equal(slug("shadcn's stay shadcn's"), "shadcns-stay-shadcns");
  assert.equal(slug("`DELETE /sessions` ends it"), "delete-sessions-ends-it");
  assert.equal(slug("A [link](/x) and **bold**"), "a-link-and-bold");
  assert.equal(slug("Errors [#problems]"), "problems");
  const body = "# Title\n\n## Errors\n\n```md\n## Not a heading\n```\n\n## Errors\n";
  assert.deepEqual([...headingAnchors(body)], ["title", "errors", "errors-1"]);
});

test("a page's links are its markdown's and JSX's, never those in code", () => {
  const body = [
    "See [the API](/api#errors) and [`GET /`](https://api.useharbinger.com/ 'root').",
    "Inline `[not](/a-link)` code, and <https://example.com/x>.",
    '<a href="/design">Design</a>',
    "[ref]: /platform",
    "```md",
    "[also not](/in-a-fence)",
    "```",
  ].join("\n");
  assert.deepEqual(markdownLinks(body), [
    "/api#errors",
    "https://api.useharbinger.com/",
    "https://example.com/x",
    "/design",
    "/platform",
  ]);
});

test("a sidebar's links and pages are told apart from its separators and rest", () => {
  const meta = { pages: ["index", "!hidden", "---Guides---", "...", "[Reference](/api/reference)", "z...a"] };
  assert.deepEqual(metaLinks(meta), ["/api/reference"]);
  assert.deepEqual(metaPages(meta), ["index", "hidden"]);
});

test("a component's links are its string hrefs and another site's paths", () => {
  const source = 'href="/api#errors" x={{ href: `${www}/terms` }} <a href={`${api}/openapi.json`} href={node.url}';
  assert.deepEqual(componentLinks(source), [
    { site: "docs", href: "/api#errors" },
    { site: "www", href: "/terms" },
    { site: "api", href: "/openapi.json" },
  ]);
});

test("an external link must be well-formed https", () => {
  assert.equal(isWellFormedExternal("https://github.com/flagon-io/harbinger/blob/main/AGENTS.md"), true);
  assert.equal(isWellFormedExternal("mailto:security@useharbinger.com"), true);
  assert.equal(isWellFormedExternal("http://example.com"), false);
  assert.equal(isWellFormedExternal("https://localhost:3000"), false);
  assert.equal(isWellFormedExternal("https//example.com"), false);
  assert.equal(isWellFormedExternal("example.com"), false);
});

// The site as it is: every link resolves to a page it serves, and an anchor to a heading on that page.
test("every internal link in the docs goes to a real page and heading, and every external one is https", () => {
  const pages = new Map<string, Set<string>>();
  const sources: { from: string; url: string; links: string[] }[] = [];
  for (const file of files(content)) {
    const rel = relative(content, file).replaceAll("\\", "/");
    if (/\.mdx?$/.test(rel)) {
      const { body } = frontmatter(readFileSync(file, "utf8"));
      pages.set(pageUrl(rel), headingAnchors(body));
      sources.push({ from: `content/docs/${rel}`, url: pageUrl(rel), links: markdownLinks(body) });
    } else if (rel.endsWith("meta.json")) {
      const meta = JSON.parse(readFileSync(file, "utf8"));
      // The root's sidebar orders the sections, the team's docs' folders (in docs/) among them.
      const dirs = rel === "meta.json" ? [content, join(repo, "docs")] : [file.slice(0, -"meta.json".length)];
      for (const name of metaPages(meta)) {
        const exists = dirs.some((dir) => [`${name}.mdx`, `${name}.md`, name].some((f) => existsSync(join(dir, f))));
        assert.ok(exists, `content/docs/${rel} lists "${name}", which is no page or folder beside it`);
      }
      const url = pageUrl(rel.replace(/meta\.json$/, "index.mdx"));
      sources.push({ from: `content/docs/${rel}`, url, links: metaLinks(meta) });
    }
  }

  // The team's docs, in docs/: their relative links, as the site rewrites them (lib/repo-docs.ts).
  const lookup: Lookup = (path) => {
    try {
      return statSync(join(repo, path)).isDirectory() ? "dir" : "file";
    } catch {
      return undefined;
    }
  };
  for (const file of files(join(repo, "docs")).filter((f) => /\.mdx?$/.test(f))) {
    const rel = relative(repo, file).replaceAll("\\", "/");
    const url = pageUrl(rel.slice("docs/".length));
    const { body } = frontmatter(readFileSync(file, "utf8"));
    pages.set(url, headingAnchors(body));
    sources.push({
      from: rel,
      url,
      links: markdownLinks(body).map((href) => resolveRepoLink(rel, href, lookup) ?? href),
    });
  }

  const reference = referenceAnchors(repo, slugify);
  assert.ok(reference.size > 0, "the API's code names no tags or operations: has the way it registers them changed?");
  pages.set("/api/reference", new Set());
  for (const [group, ops] of reference) pages.set(`/api/reference/${group}`, ops);
  for (const route of appRoutes(join(app, "app"))) if (!pages.has(route)) pages.set(route, new Set());
  const www = appRoutes(join(repo, "web", "www", "app"));

  for (const dir of ["components", "app"]) {
    for (const file of files(join(app, dir)).filter((f) => /\.tsx?$/.test(f))) {
      for (const { site, href } of componentLinks(readFileSync(file, "utf8"))) {
        const from = relative(app, file).replaceAll("\\", "/");
        if (site === "www") assert.ok(www.has(href.split(/[?#]/)[0]), `${from} links to www's ${href}, which it lacks`);
        else if (site === "docs") sources.push({ from, url: "/", links: [href] });
        // The API's own addresses are its tests' to keep.
      }
    }
  }

  const broken: string[] = [];
  for (const { from, url, links } of sources) {
    for (const href of links) {
      if (/^[a-z][a-z0-9+.-]*:/i.test(href)) {
        if (!isWellFormedExternal(href)) broken.push(`${from}: ${href} isn't a well-formed https link`);
        // A file of this repository's, on GitHub, must be one it has.
        const ours = href.startsWith(githubUrl("")) || href.startsWith(githubUrl("", "dir"));
        const path = ours ? decodeURI(href.slice(githubUrl("").length).split(/[?#]/)[0]) : "";
        if (ours && !existsSync(join(repo, path))) broken.push(`${from}: ${href} is no file in the repository`);
        continue;
      }
      const [path, anchor] = href.split("#") as [string, string | undefined];
      const target = path === "" ? url : path.replace(/\.md$/, "").replace(/(.)\/$/, "$1");
      if (!target.startsWith("/")) {
        broken.push(`${from}: ${href} is relative; link from the site's root`);
        continue;
      }
      const anchors = pages.get(target);
      if (!anchors) broken.push(`${from}: ${href} goes to no page`);
      else if (anchor && !anchors.has(anchor)) broken.push(`${from}: ${href} goes to no heading on ${target}`);
      else if (!isTeamUrl(url) && isTeamUrl(target) && from.startsWith("content/")) {
        broken.push(`${from}: ${href} is a team page, which production doesn't serve`);
      }
    }
  }
  assert.deepEqual(broken, []);
});
