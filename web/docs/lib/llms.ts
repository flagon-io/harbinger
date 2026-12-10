// The docs' files for agents: llms.txt, the index of every page this environment shows by section, each page's
// markdown and llms-full.txt, every page in one file. Built from what the routes hand over (app/llms.txt,
// app/llms-full.txt, app/llms.mdx), so node --test runs it as it is. Every address is this environment's: an agent
// handed one of the files alone can follow it.

import type { SiteUrls } from "@harbinger/config";
import { llmsTxt, type LlmsLink, type LlmsSection } from "@harbinger/config/llms";

import { isReferencePage } from "./reference/pages.ts";
import { sectionOf, type Section } from "./sections.ts";

/**
 * The address of a page's markdown, for a path that's a page of the docs' sections (/get-started/support.md), or null:
 * the home page, the reference's pages (rendered from the API's document, with no markdown of their own), a file, and
 * anything outside the sections have none.
 */
export function markdownPath(pathname: string): string | null {
  if (!sectionOf(pathname) || isReferencePage(pathname) || /\.\w+$/.test(pathname) || pathname.endsWith("/")) {
    return null;
  }
  return `${pathname}.md`;
}

/** A page, as the files name it: its address on the site, its title and its line on what it covers. */
export type DocsPage = { url: string; title: string; description?: string };

type Here = SiteUrls & { docs: string };

/** A node of the page tree (fumadocs-core/page-tree), as much of one as the order needs. */
type TreeNode = { type: string; url?: string; index?: { url: string }; children?: readonly TreeNode[] };

/** Every page's address in a page tree, in the order the sidebars show them: a folder's index before its pages. */
export function treeOrder(root: { children: readonly TreeNode[] }): string[] {
  const order: string[] = [];
  const walk = (node: TreeNode) => {
    if (node.type === "page" && node.url) order.push(node.url);
    if (node.type === "folder") {
      if (node.index) order.push(node.index.url);
      node.children?.forEach(walk);
    }
  };
  root.children.forEach(walk);
  return order;
}

/** pages in the order the sidebars show them (order, every page's address in turn), any it doesn't name last. */
export function inOrder<P extends { url: string }>(pages: readonly P[], order: readonly string[]): P[] {
  const at = (p: P) => {
    const i = order.indexOf(p.url);
    return i === -1 ? order.length : i;
  };
  return [...pages].sort((a, b) => at(a) - at(b));
}

/** A page's markdown, at its own address with .md. */
export const markdownUrl = (here: Here, url: string) => `${here.docs}${url}.md`;

/** The heading a page's markdown starts with: its title, and its address, so a file read alone says where it's from. */
export const pageHeading = (here: Here, page: DocsPage) => `# ${page.title} (${here.docs}${page.url})`;

/**
 * The docs' llms.txt: what Harbinger is and how to read the docs, then a section for each of sections (the ones this
 * environment shows, never the team's in production) listing its pages' markdown, the API's own document beside the
 * API's pages, and, as optional, everything in one file and the public site's own llms.txt.
 */
export function docsLlmsTxt(here: Here, sections: readonly Section[], pages: readonly DocsPage[]): string {
  const docsSections: LlmsSection[] = sections.map((section) => {
    const links: LlmsLink[] = pages
      .filter((p) => p.url === section.url || p.url.startsWith(`${section.url}/`))
      .map((p) => ({ name: p.title, url: markdownUrl(here, p.url), notes: p.description }));
    if (section.url === "/api") {
      links.push(
        {
          name: "OpenAPI document",
          url: `${here.api}/openapi.json`,
          notes: "Every operation, its parameters, its responses and the scopes it needs, from the running API.",
        },
        {
          name: "API reference",
          url: `${here.docs}/api/reference`,
          notes: "The same document, rendered as pages, an operation a section.",
        },
      );
    }
    return { title: section.title, summary: section.description, links };
  });
  const optional: LlmsLink[] = [
    {
      name: "Every page in full",
      url: `${here.docs}/llms-full.txt`,
      notes: "Each page above, as markdown, in one file: large, for when there's room for all of it.",
    },
  ];
  if (here.www) {
    optional.push({
      name: "Harbinger",
      url: `${here.www}/llms.txt`,
      notes: "The public site's own: the product, Harbinger Cloud and its pricing.",
    });
  }
  return llmsTxt({
    title: "Harbinger Docs",
    summary:
      "Harbinger is the platform a business runs on, whatever the business: a core every business needs (its " +
      "people, who can do what, its data, and an API for all of it) with modules on top. It's open source under the " +
      "MIT License, and Harbinger Cloud runs it for you. These are its docs: how to use it, build on it, run it " +
      "yourself and reach it from your code.",
    details: [
      "Each link below is a page's markdown: any page's address with .md added is its markdown, and a request for " +
        "a page that accepts text/markdown gets it at the page's own address.",
      `An agent acts in Harbinger through the API (${here.api}), with a token, or through the MCP server ` +
        `(${here.mcp}), as the person who connected it. The API's root lists every route it has.`,
    ],
    sections: docsSections,
    optional,
  });
}

/** A page's markdown, as /<page>.md serves it: its heading, then its text. */
export function pageMarkdown(here: Here, page: DocsPage, markdown: string): string {
  return `${pageHeading(here, page)}\n\n${markdown}`;
}
