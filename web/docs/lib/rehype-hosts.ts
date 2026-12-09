import { relative } from "node:path";

import { type Environment, localizeText, productionHost } from "@harbinger/config";

// The rehype plugin that lets a page name this environment's addresses. Pages are written with production's
// (https://api.useharbinger.com, useharbinger.com/signup), as their links already are, so they read the same on
// GitHub, in an editor and as markdown. Pages are compiled once, at build, and one image runs in every environment,
// so the host can't be written in then: each address in the page's text becomes a <Host> element instead, rendered
// as the page is served, from APP_ENV (components/mdx.tsx). It runs after the code blocks are highlighted, so it finds
// an address in a curl command or a JSON example as it does in a sentence or inline code.
//
// A page that says which environment lives where (production on useharbinger.com, staging on useharbinger.dev) keeps
// its addresses as written: it's in literalHostPages. Headings keep theirs too, since the table of contents is read
// from them as text.

/**
 * The team's pages that describe the environments themselves, where an address means that environment, from the
 * repository's root. Every other page's addresses follow the environment it's served in.
 */
export const literalHostPages = new Set([
  "docs/engineering/apps.md",
  "docs/engineering/architecture.md",
  "docs/engineering/deployment.md",
  "docs/engineering/go-live.md",
  "docs/engineering/open-work.md",
]);

/** The MDX component each address becomes (components/mdx.tsx), given the address as production's. */
export const hostComponent = "Host";

interface Node {
  type: string;
  tagName?: string;
  value?: string;
  children?: Node[];
  [key: string]: unknown;
}

/** A text's value split around production's addresses: each address as a <Host>, the text between as it was. */
export function splitHosts(value: string): Node[] {
  const nodes: Node[] = [];
  let last = 0;
  for (const match of value.matchAll(productionHost)) {
    if (match.index > last) nodes.push({ type: "text", value: value.slice(last, match.index) });
    nodes.push({
      type: "mdxJsxTextElement",
      name: hostComponent,
      attributes: [{ type: "mdxJsxAttribute", name: "address", value: match[0] }],
      children: [],
    });
    last = match.index + match[0].length;
  }
  if (last === 0) return [];
  if (last < value.length) nodes.push({ type: "text", value: value.slice(last) });
  return nodes;
}

const headings = new Set(["h1", "h2", "h3", "h4", "h5", "h6"]);

/** Every address in tree's text, outside headings, as a <Host>. */
export function localizeHosts(tree: Node): void {
  const visit = (node: Node) => {
    if (!node.children || (node.type === "element" && headings.has(node.tagName ?? ""))) return;
    node.children = node.children.flatMap((child) => {
      if (child.type === "text" && child.value) {
        const split = splitHosts(child.value);
        return split.length > 0 ? split : [child];
      }
      visit(child);
      return [child];
    });
  };
  visit(tree);
}

/**
 * A page's markdown, as /<page>.md and llms-full.txt serve it, with this environment's addresses, as its page shows
 * them. path is its file's, from the repository's root.
 */
export function localizeMarkdown(markdown: string, path: string, environment: Environment): string {
  return literalHostPages.has(path) ? markdown : localizeText(markdown, environment);
}

/** The plugin: repo is the repository's root, which literalHostPages's paths are from. */
export function rehypeHosts({ repo }: { repo: string }) {
  return (tree: Node, file: { path?: string }) => {
    if (file.path && literalHostPages.has(relative(repo, file.path).replaceAll("\\", "/"))) return;
    localizeHosts(tree);
  };
}
