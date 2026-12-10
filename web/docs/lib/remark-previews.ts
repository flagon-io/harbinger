import { readFileSync } from "node:fs";
import { join } from "node:path";

// The remark plugin behind the design system's live examples. A page writes <ComponentPreview name="button/demo" />;
// as it compiles, this reads examples/button/demo.tsx and hands the preview its source, as text to copy and as a code
// block, highlighted like every other. The preview loads the same file to render it (components/gallery/preview.tsx),
// so the code beside a preview is always the code that drew it. Never imported here: an import in a page's MDX would
// put every example in the JavaScript every page loads first.
interface Attribute {
  type: string;
  name?: string;
  value?: unknown;
}

interface Node {
  type: string;
  name?: string | null;
  attributes?: Attribute[];
  children?: Node[];
  value?: string;
  lang?: string;
  meta?: string;
}

/** The element a page writes for a live example. */
export const previewElement = "ComponentPreview";

/** Where the examples are, from this app's root. */
export const examplesDir = "examples";

/** An example's name, as a page writes it: its folder (the component's page) and its file, without the extension. */
export const examplePattern = /^[a-z0-9-]+\/[a-z0-9-]+$/;

/** The examples a page's MDX names, in order. Never one written in code. */
export function previewNames(mdx: string): string[] {
  const prose = mdx.replace(/^```[\s\S]*?^```/gm, "").replace(/`[^`\n]*`/g, "");
  return [...prose.matchAll(new RegExp(`<${previewElement}\\b[^>]*?\\bname="([^"]+)"`, "g"))].map((m) => m[1]);
}

function attribute(node: Node, name: string): string | undefined {
  const found = node.attributes?.find((a) => a.type === "mdxJsxAttribute" && a.name === name);
  return typeof found?.value === "string" ? found.value : undefined;
}

/** root: the app's root, where examples/ is. */
export function remarkPreviews({ root }: { root: string }) {
  return (tree: Node, file: { path?: string }) => {
    const visit = (node: Node) => {
      if (node.type === "mdxJsxFlowElement" && node.name === previewElement) {
        const name = attribute(node, "name");
        if (!name || !examplePattern.test(name)) {
          throw new Error(`${file.path}: <${previewElement}> needs a name like "button/demo", not ${name ?? "none"}`);
        }
        let source: string;
        try {
          source = readFileSync(join(root, examplesDir, `${name}.tsx`), "utf8").trimEnd();
        } catch {
          throw new Error(`${file.path}: <${previewElement} name="${name}"> has no ${examplesDir}/${name}.tsx`);
        }
        node.attributes = [...(node.attributes ?? []), { type: "mdxJsxAttribute", name: "source", value: source }];
        // Without a copy button of its own: the preview has one, beside its tabs.
        node.children = [{ type: "code", lang: "tsx", meta: "noCopy", value: source }];
        return;
      }
      node.children?.forEach(visit);
    };
    visit(tree);
  };
}
