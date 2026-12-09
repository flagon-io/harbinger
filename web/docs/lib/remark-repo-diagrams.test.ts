import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { fromHtml } from "hast-util-from-html";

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

const stylesheet = readFileSync(join(import.meta.dirname, "..", "app", "diagrams.css"), "utf8");
const lines = (css: string) =>
  css
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean)
    .join("\n");

type Element = ReturnType<typeof diagram>;
function elements(node: Element): Element[] {
  return [node, ...node.children.flatMap((n) => (n.type === "element" ? elements(n) : []))];
}
function raw(file: string): Element {
  const svg = fromHtml(readFileSync(file, "utf8"), { fragment: true }).children.find(
    (n): n is Element => n.type === "element" && n.tagName === "svg",
  );
  assert.ok(svg, `${file} has no svg element`);
  return svg;
}

// The site's Content-Security-Policy refuses a style element without the page's nonce: in the page, none at all.
test("a diagram is drawn into the page without its style element or its fixed size", () => {
  for (const file of svgs(join(repo, "docs"))) {
    const svg = diagram(readFileSync(file, "utf8"), "");
    assert.deepEqual(
      elements(svg).filter((e) => e.tagName === "style"),
      [],
      `${file}'s style element is in the page`,
    );
    assert.equal(svg.properties.width, undefined);
    assert.equal(svg.properties.height, undefined);
    assert.ok(svg.properties.viewBox, `${file} needs a viewBox, to keep its proportions as the page sizes it`);
  }
});

// One source for how a diagram looks: app/diagrams.css, which the site reads, and each SVG's copy of it, which draws it
// alone (on GitHub, or opened directly). Its colors live in its classes, never a style attribute of its own.
test("every diagram carries app/diagrams.css as its style element, and styles nothing else", () => {
  assert.doesNotMatch(stylesheet, /[<&]/, "an SVG's style element is XML: no < or & in app/diagrams.css");
  for (const file of svgs(join(repo, "docs"))) {
    const all = elements(raw(file));
    const styles = all.filter((e) => e.tagName === "style");
    assert.equal(styles.length, 1, `${file} needs one style element`);
    const copy = styles[0].children.map((n) => (n.type === "text" ? n.value : "")).join("");
    assert.equal(lines(copy), lines(stylesheet), `${file}'s style element must be app/diagrams.css, copied whole`);
    for (const e of all) assert.equal(e.properties.style, undefined, `${file}: a <${e.tagName}> has a style attribute`);
  }
});

test("every class a diagram uses has a rule in app/diagrams.css", () => {
  for (const file of svgs(join(repo, "docs"))) {
    const svg = raw(file);
    const own = (svg.properties.className as string[] | undefined) ?? [];
    assert.ok(own.includes("hb-diagram"), `${file}'s svg element needs the class hb-diagram`);
    const classes = new Set(elements(svg).flatMap((e) => (e.properties.className as string[] | undefined) ?? []));
    for (const name of classes) {
      assert.match(stylesheet, new RegExp(`\\.${name}(?![\\w-])`), `${file} uses .${name}, which has no rule`);
    }
  }
});

// The page stops shrinking a diagram at 36rem (576px) and scrolls it instead: drawn no wider than 640 with no text
// under 12px, its smallest text is still about 11px there.
test("every diagram stays legible where the page stops shrinking it", () => {
  for (const size of stylesheet.matchAll(/font-size: ([\d.]+)px/g)) {
    assert.ok(Number(size[1]) >= 12, `app/diagrams.css sets text at ${size[1]}px, under 12px`);
  }
  for (const file of svgs(join(repo, "docs"))) {
    const all = elements(raw(file));
    for (const e of all) assert.equal(e.properties.fontSize, undefined, `${file}: size text with app/diagrams.css`);
    const [, , width] = String(all[0].properties.viewBox)
      .split(/[\s,]+/)
      .map(Number);
    assert.ok(width <= 640, `${file} is drawn ${width} wide: draw it on a viewBox 640 wide`);
  }
});

// Unlayered, as the copy in an SVG is: in a layer, Tailwind's utilities would outrank it.
test("the site's stylesheet reads app/diagrams.css outside any layer", () => {
  const global = readFileSync(join(import.meta.dirname, "..", "app", "global.css"), "utf8");
  assert.match(global, /^@import "\.\/diagrams\.css";$/m);
});
