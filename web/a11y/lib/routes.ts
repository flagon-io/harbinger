// Where the pages come from: each app's routes, read from its app/ folder as Next.js reads them, and the design
// system's gallery, read from its meta.json files as Fumadocs does. pages.ts says how to visit each, and its test fails
// when a route or a gallery page has no say there, so a new page can't go unscanned without anyone noticing.
// Dependency-free, so node --test runs it as it is.
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

/** The web folder: the apps are its folders. */
export const web = join(import.meta.dirname, "..", "..");

/**
 * Every page route of a Next.js app, as its pattern ("/", "/settings/tokens/[tokenId]"), sorted: each folder under
 * app/ holding a page.tsx, its route groups ("(site)") left out of the path and its private folders ("_auth") left out
 * altogether, as Next.js does.
 */
export function appRoutes(app: string): string[] {
  const routes: string[] = [];
  const walk = (dir: string, segments: string[]) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      if (entry.isFile() && /^page\.(tsx|ts|jsx|js|mdx)$/.test(entry.name)) {
        routes.push("/" + segments.join("/"));
      }
      if (!entry.isDirectory() || entry.name.startsWith("_") || entry.name.startsWith("@")) {
        continue;
      }
      const group = /^\(.+\)$/.test(entry.name);
      walk(join(dir, entry.name), group ? segments : [...segments, entry.name]);
    }
  };
  walk(join(web, app, "app"), []);
  return [...new Set(routes)].sort();
}

/** A folder's pages in Fumadocs' order: its meta.json's, without separators and links, or else its files, by name. */
export function metaPages(dir: string): string[] {
  const meta = join(dir, "meta.json");
  const listed = existsSync(meta) ? (JSON.parse(readFileSync(meta, "utf8")) as { pages?: unknown[] }).pages : undefined;
  if (listed) {
    return listed
      .filter((p): p is string => typeof p === "string")
      .filter((p) => !/^\[|^external:|^---|^\.\.\./.test(p))
      .map((p) => p.replace(/^!/, ""));
  }
  return readdirSync(dir, { withFileTypes: true })
    .filter((e) => e.isDirectory() || /\.mdx?$/.test(e.name))
    .map((e) => e.name.replace(/\.mdx?$/, ""))
    .sort((a, b) => (a === "index" ? -1 : b === "index" ? 1 : a.localeCompare(b)));
}

/** The docs' content, where a page's path is its URL. */
export const docsContent = join(web, "docs", "content", "docs");

/**
 * Every page under one of the docs' folders, as its URL ("/design-system/components/button"), in the sidebar's
 * order, its subfolders' included: a folder's index is the folder's own URL.
 */
export function docsPages(folder: string): string[] {
  const pages: string[] = [];
  const walk = (url: string) => {
    const dir = join(docsContent, url);
    for (const name of metaPages(dir)) {
      if (existsSync(join(dir, name)) && !existsSync(join(dir, `${name}.mdx`))) {
        walk(`${url}/${name}`);
      } else {
        pages.push(name === "index" ? url : `${url}/${name}`);
      }
    }
  };
  walk(folder);
  return pages;
}

/** The .mdx files under one of the docs' folders, as URLs, whether or not a meta.json lists them. */
export function docsFiles(folder: string): string[] {
  const files: string[] = [];
  const walk = (url: string) => {
    for (const entry of readdirSync(join(docsContent, url), { withFileTypes: true })) {
      if (entry.isDirectory()) {
        walk(`${url}/${entry.name}`);
      } else if (entry.name.endsWith(".mdx")) {
        const name = entry.name.slice(0, -".mdx".length);
        files.push(name === "index" ? url : `${url}/${name}`);
      }
    }
  };
  walk(folder);
  return files.sort();
}
