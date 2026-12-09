// What the link check (links.test.ts) reads: every page and heading the site serves, and every link its pages, their
// sidebars (meta.json) and our components make, worked out from the files alone, with no build, server or network,
// so node --test runs it as it is.
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative, sep } from "node:path";

/**
 * A page's address on the site, from its file in content/docs or docs/: design/index.mdx is /design,
 * design/baselines.mdx /design/baselines. A folder's README, as GitHub shows it, is its index too.
 */
export function pageUrl(file: string): string {
  const parts = file.replace(/\.mdx?$/, "").split(/[\\/]/);
  if (parts.at(-1) === "index" || parts.at(-1) === "README") parts.pop();
  return `/${parts.join("/")}`;
}

/** A page's frontmatter (the plain "key: value" lines Fumadocs reads) and its body. */
export function frontmatter(source: string): { data: Record<string, string>; body: string } {
  const match = /^---\r?\n([\s\S]*?)\r?\n---\r?\n?/.exec(source);
  if (!match) return { data: {}, body: source };
  const data: Record<string, string> = {};
  for (const line of match[1].split(/\r?\n/)) {
    const kv = /^([A-Za-z_][\w-]*):\s*(.*)$/.exec(line);
    if (kv) data[kv[1]] = kv[2].replace(/^(["'])(.*)\1$/, "$2");
  }
  return { data, body: source.slice(match[0].length) };
}

/** The lines of markdown outside its code fences, which hold code, not links or headings. */
function prose(body: string): string[] {
  const lines: string[] = [];
  let fence: string | undefined;
  for (const line of body.split(/\r?\n/)) {
    const marker = /^\s*(`{3,}|~{3,})/.exec(line)?.[1];
    if (fence) {
      if (marker && marker[0] === fence[0] && marker.length >= fence.length) fence = undefined;
    } else if (marker) {
      fence = marker;
    } else {
      lines.push(line);
    }
  }
  return lines;
}

/**
 * A heading's anchor, as Fumadocs makes it (github-slugger's rules): lowercase, punctuation dropped, spaces as
 * hyphens. An explicit one, as in "## Errors [#errors]", wins.
 */
export function slug(heading: string): string {
  const custom = /\s*\[#([^\]]+)\]\s*$/.exec(heading);
  if (custom) return custom[1];
  const text = heading
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, "$1") // a link or image: its text
    .replace(/[`*_~]/g, (c) => (c === "_" ? c : "")) // emphasis and code marks
    .replace(/<[^>]+>/g, "") // inline JSX or HTML
    .trim();
  return text
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "")
    .replace(/ /g, "-");
}

/** Every heading's anchor in a page's markdown, a repeated one numbered as github-slugger does (errors, errors-1). */
export function headingAnchors(body: string): Set<string> {
  const seen = new Map<string, number>();
  const anchors = new Set<string>();
  for (const line of prose(body)) {
    const heading = /^#{1,6}\s+(.+?)\s*#*\s*$/.exec(line)?.[1];
    if (!heading) continue;
    const base = slug(heading);
    const count = seen.get(base) ?? 0;
    seen.set(base, count + 1);
    anchors.add(count === 0 ? base : `${base}-${count}`);
  }
  return anchors;
}

/** Every link a page's markdown makes: inline, reference definitions, autolinks and JSX's href, outside code. */
export function markdownLinks(body: string): string[] {
  const links: string[] = [];
  for (const raw of prose(body)) {
    const line = raw.replace(/`[^`]*`/g, "code");
    for (const m of line.matchAll(/\]\(\s*<?([^)\s>]+)>?(?:\s+["'][^"']*["'])?\s*\)/g)) links.push(m[1]);
    for (const m of line.matchAll(/^\s*\[[^\]]+\]:\s*<?(\S+?)>?(?:\s|$)/g)) links.push(m[1]);
    for (const m of line.matchAll(/<((?:https?|mailto):[^>\s]+)>/g)) links.push(m[1]);
    for (const m of line.matchAll(/\bhref=["']([^"']+)["']/g)) links.push(m[1]);
  }
  return links;
}

/** The links a sidebar's meta.json makes: its "[Text](href)" entries. */
export function metaLinks(meta: { pages?: unknown[] }): string[] {
  return (meta.pages ?? [])
    .filter((p): p is string => typeof p === "string")
    .flatMap((p) => /^(?:external:)?\[[^\]]*\]\(([^)]+)\)$/.exec(p)?.[1] ?? []);
}

/** The pages a sidebar's meta.json names, which must each be a page or folder beside it. */
export function metaPages(meta: { pages?: unknown[] }): string[] {
  return (meta.pages ?? [])
    .filter((p): p is string => typeof p === "string")
    .filter((p) => !/^\[|^external:|^---|^\.\.\.|^z\.\.\.a$|^a\.\.\.z$/.test(p))
    .map((p) => p.replace(/^!/, ""));
}

/**
 * The links our components make: string hrefs ("/api#errors"), and another site's paths, as `${www}/terms`. A link
 * built from data (href={node.url}) comes from the pages and sidebars, checked there.
 */
export function componentLinks(source: string): { site: "docs" | "www" | "api"; href: string }[] {
  const links: { site: "docs" | "www" | "api"; href: string }[] = [];
  for (const m of source.matchAll(/\bhref(?:=|:\s*)["']([^"']+)["']/g)) links.push({ site: "docs", href: m[1] });
  for (const m of source.matchAll(/\bhref(?:=\{|:\s*)`\$\{(www|api|docs)\}([^`$]*)`/g)) {
    links.push({ site: m[1] as "docs" | "www" | "api", href: m[2] || "/" });
  }
  return links;
}

/** Whether an address outside the site is one a reader can follow: https (or mailto), and well formed. */
export function isWellFormedExternal(href: string): boolean {
  if (href.startsWith("mailto:")) return /^mailto:[^@\s]+@[^@\s]+\.[^@\s]+$/.test(href);
  if (!href.startsWith("https://")) return false;
  try {
    const url = new URL(href);
    return url.protocol === "https:" && url.hostname.includes(".") && !/\s/.test(href);
  } catch {
    return false;
  }
}

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

/**
 * A Next.js app's fixed addresses, from its app directory: each page and route handler, and the metadata routes
 * (robots.txt, sitemap.xml, the manifest). Route groups, as (docs), aren't in the address; a dynamic segment's
 * addresses come from elsewhere, so a route with one is left out.
 */
export function appRoutes(appDir: string): Set<string> {
  const metadata: Record<string, string> = {
    "robots.ts": "robots.txt",
    "sitemap.ts": "sitemap.xml",
    "manifest.ts": "manifest.webmanifest",
  };
  const routes = new Set<string>();
  for (const file of walk(appDir)) {
    const parts = relative(appDir, file).split(sep);
    const name = parts.pop()!;
    if (metadata[name]) parts.push(metadata[name]);
    else if (!/^(page|route)\.(tsx?|jsx?)$/.test(name)) continue;
    const segments = parts.filter((p) => !/^\(.*\)$/.test(p));
    if (segments.some((s) => s.startsWith("[") || s.startsWith("_") || s.startsWith("@"))) continue;
    routes.add(`/${segments.join("/")}`);
  }
  return routes;
}

/**
 * The API reference's pages and anchors (/api/reference/<group>#<operation>), read from the API's code: the services
 * cmd/harbinger hosts, and the platform's own operations in internal/httpapi. A file's tags name its groups (slugged
 * as the reference does) and its OperationIDs are their anchors. The reference itself is rendered from the running
 * API's OpenAPI document, which isn't here when the tests run.
 */
export function referenceAnchors(repo: string, slugify: (tag: string) => string): Map<string, Set<string>> {
  const main = readFileSync(join(repo, "cmd", "harbinger", "main.go"), "utf8");
  const hosted = [...main.matchAll(/"github\.com\/[^"]+\/services\/([\w-]+)"/g)].map((m) => m[1]);
  const dirs = [...hosted.map((s) => join(repo, "services", s)), join(repo, "internal", "httpapi")];
  const groups = new Map<string, Set<string>>();
  for (const file of dirs.filter(existsSync).flatMap(walk)) {
    if (!file.endsWith(".go") || file.endsWith("_test.go")) continue;
    const go = readFileSync(file, "utf8");
    const tags = [...go.matchAll(/(?:huma\.Tag\{Name:\s*|\b[Tt]ags\s*(?::=|=|:)\s*\[\]string\{)"([^"]+)"/g)].map(
      (m) => m[1],
    );
    const ops = [...go.matchAll(/OperationID:\s*"([^"]+)"/g)].map((m) => m[1]);
    if (ops.length === 0) continue;
    for (const tag of tags) {
      const group = groups.get(slugify(tag)) ?? new Set<string>();
      for (const op of ops) group.add(op);
      groups.set(slugify(tag), group);
    }
  }
  return groups;
}
