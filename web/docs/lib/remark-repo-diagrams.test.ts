import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { diagram, type Node, remarkRepoDiagrams } from "./remark-repo-diagrams.ts";

const repo = join(import.meta.dirname, "..", "..", "..");
const page = join(repo, "docs", "engineering", "architecture.md");

function svgs(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? svgs(path) : name.endsWith(".svg") ? [path] : [];
  });
}

test("a diagram alone in its paragraph is drawn into the page, named by its alt text", () => {
  const image = { type: "image", url: "diagrams/the-shape.svg", alt: "The shape" };
  const paragraph: Node = { type: "paragraph", children: [image] };
  remarkRepoDiagrams({ repo })({ type: "root", children: [paragraph] }, { path: page });
  assert.equal(paragraph.data?.hName, "figure");
  const [svg] = paragraph.data?.hChildren as ReturnType<typeof diagram>[];
  assert.equal(svg.tagName, "svg");
  assert.equal(svg.properties.role, "img");
  assert.equal(svg.properties.ariaLabel, "The shape");
  assert.equal(svg.properties.ariaLabelledBy, undefined);
});

test("an image among text, an address, or a file that isn't an SVG stays an image", () => {
  const paragraphs: Node[] = [
    { type: "paragraph", children: [{ type: "text" }, { type: "image", url: "diagrams/the-shape.svg" }] },
    { type: "paragraph", children: [{ type: "image", url: "https://example.com/a.svg" }] },
    { type: "paragraph", children: [{ type: "image", url: "/icon.svg" }] },
    { type: "paragraph", children: [{ type: "image", url: "photo.png" }] },
  ];
  remarkRepoDiagrams({ repo })({ type: "root", children: paragraphs }, { path: page });
  for (const p of paragraphs) assert.equal(p.data, undefined);
});

// A diagram is read aloud by its alt text on the site, and by its own title and description where it's opened alone.
test("every diagram in docs/ is an svg with a title and a description", () => {
  const files = svgs(join(repo, "docs"));
  assert.ok(files.length > 0);
  for (const file of files) {
    const svg = diagram(readFileSync(file, "utf8"), "");
    const names = svg.children.flatMap((n) => (n.type === "element" ? [n.tagName] : []));
    assert.ok(names.includes("title") && names.includes("desc"), `${file} needs a <title> and a <desc>`);
  }
});
