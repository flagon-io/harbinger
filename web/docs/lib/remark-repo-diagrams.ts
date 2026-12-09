import { readFileSync } from "node:fs";
import { dirname, relative, resolve } from "node:path";

import { fromHtml } from "hast-util-from-html";

// The remark plugin that draws a repository doc's diagrams into its page. A diagram is an SVG file beside the docs,
// put in a page as an image alone in its paragraph (`![What it shows](diagrams/the-shape.svg)`), so GitHub shows it as
// one. Here its markup goes into the page itself: its text stays text, and its colors follow the site's theme toggle,
// as the SVG reads the theme's variables (--foreground, --card, ...) and falls back to its own only when shown alone.
// Its own style element, which draws it alone, is left out: the site's Content-Security-Policy refuses a style element
// without the page's nonce, so the site's stylesheet carries the same rules (app/diagrams.css). So are its width and
// height: the page sizes it (app/global.css). repo is the repository's root.
export interface Node {
  type: string;
  url?: string;
  alt?: string | null;
  children?: Node[];
  data?: Record<string, unknown>;
}

type Svg = Extract<ReturnType<typeof fromHtml>["children"][number], { type: "element" }>;

// The tree without its style elements, at any depth.
function unstyled(element: Svg): Svg {
  element.children = element.children.filter((child) => !(child.type === "element" && child.tagName === "style"));
  for (const child of element.children) if (child.type === "element") unstyled(child);
  return element;
}

/** An SVG file's markup as the page's tree: its svg element, an image named by alt. */
export function diagram(markup: string, alt: string): Svg {
  const svg = fromHtml(markup, { fragment: true }).children.find(
    (node): node is Svg => node.type === "element" && node.tagName === "svg",
  );
  if (!svg) throw new Error("no svg element in the diagram's file");
  // Named by the page's alt text: its own title names it where it's shown alone.
  delete svg.properties.ariaLabelledBy;
  delete svg.properties.width;
  delete svg.properties.height;
  Object.assign(svg.properties, { role: "img", ariaLabel: alt });
  return unstyled(svg);
}

export function remarkRepoDiagrams({ repo }: { repo: string }) {
  return (tree: Node, file: { path?: string }) => {
    const from = file.path;
    if (!from) return;
    const visit = (node: Node) => {
      for (const child of node.children ?? []) {
        const [image] = child.children ?? [];
        const url = image?.url ?? "";
        const local = !/^[a-z][a-z0-9+.-]*:|^\//i.test(url) && /\.svg$/i.test(url);
        if (child.type !== "paragraph" || child.children?.length !== 1 || image.type !== "image" || !local) {
          visit(child);
          continue;
        }
        const path = resolve(dirname(from), decodeURI(url));
        if (relative(repo, path).startsWith("..")) continue;
        child.data = {
          hName: "figure",
          hProperties: { className: ["diagram"] },
          hChildren: [diagram(readFileSync(path, "utf8"), image.alt ?? "")],
        };
        child.children = [];
      }
    };
    visit(tree);
  };
}
