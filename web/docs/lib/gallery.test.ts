import assert from "node:assert/strict";
import { existsSync, readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { metaPages } from "./links.ts";
import { examplePattern, examplesDir, previewNames, remarkPreviews } from "./remark-previews.ts";

const app = join(import.meta.dirname, "..");
const pagesDir = join(app, "content", "docs", "design-system", "components");
const examples = join(app, examplesDir);

const pages = readdirSync(pagesDir)
  .filter((f) => f.endsWith(".mdx"))
  .map((f) => f.slice(0, -".mdx".length));
const named = new Map(pages.map((p) => [p, previewNames(readFileSync(join(pagesDir, `${p}.mdx`), "utf8"))]));

test("a page's previews are the names it writes, in order", () => {
  const mdx =
    '<ComponentPreview name="button/demo" />\n\n<VariantsGrid>\n<ComponentPreview title="A" name="button/a" />';
  assert.deepEqual(previewNames(mdx), ["button/demo", "button/a"]);
});

test("the plugin hands a preview its example's source, to show and to copy, and imports nothing", () => {
  const preview = {
    type: "mdxJsxFlowElement",
    name: "ComponentPreview",
    attributes: [{ type: "mdxJsxAttribute", name: "name", value: "button/demo" }],
    children: [],
  };
  const tree = { type: "root", children: [{ type: "mdxJsxFlowElement", name: "VariantsGrid", children: [preview] }] };
  remarkPreviews({ root: app })(tree, { path: "button.mdx" });
  const source = readFileSync(join(examples, "button", "demo.tsx"), "utf8").trimEnd();
  assert.equal(tree.children.length, 1, "no import added");
  assert.deepEqual(preview.children, [{ type: "code", lang: "tsx", meta: "noCopy", value: source }]);
  assert.deepEqual(preview.attributes.at(-1), { type: "mdxJsxAttribute", name: "source", value: source });
});

test("the plugin fails the build on an example that isn't there", () => {
  const tree = {
    type: "root",
    children: [
      {
        type: "mdxJsxFlowElement",
        name: "ComponentPreview",
        attributes: [{ type: "mdxJsxAttribute", name: "name", value: "button/nothing" }],
      },
    ],
  };
  assert.throws(() => remarkPreviews({ root: app })(tree, { path: "button.mdx" }), /has no examples\/button\/nothing/);
});

// The gallery as it is: every preview's example exists and is in its own page's folder, and every example is shown.
test("every preview names an example that exists, and every example is on its page", () => {
  const problems: string[] = [];
  const shown = new Set<string>();
  for (const [page, names] of named) {
    for (const name of names) {
      shown.add(name);
      if (!examplePattern.test(name)) problems.push(`${page}.mdx: "${name}" isn't <component>/<example>`);
      else if (!existsSync(join(examples, `${name}.tsx`))) problems.push(`${page}.mdx: no ${examplesDir}/${name}.tsx`);
      else if (name.split("/")[0] !== page) problems.push(`${page}.mdx shows ${name}, another component's example`);
    }
  }
  for (const dir of readdirSync(examples)) {
    for (const file of readdirSync(join(examples, dir))) {
      const name = `${dir}/${file.replace(/\.tsx$/, "")}`;
      if (!shown.has(name)) problems.push(`${examplesDir}/${dir}/${file} is on no page`);
    }
  }
  assert.deepEqual(problems, []);
});

// A component added to web/ui, by shadcn's CLI or by hand, can't go undocumented: each file has its page, named for
// it. ThemeSync is ThemeProvider's own part, and documented on its page; LoadingRegion and SkeletonText (loading.tsx)
// are Skeleton's, and documented on its; RequestedPath is NotFound's, GlobalErrorPage ErrorState's, header-row's
// parts HeaderActions' and CodeView Code's, and search-command's parts the search dialog's, each documented on its
// page.
const coveredElsewhere: Record<string, string> = {
  "theme-sync": "theme-provider",
  loading: "skeleton",
  "requested-path": "not-found",
  "header-row": "header-actions",
  "code-view": "code",
  "global-error-page": "error-state",
  "search-command": "search-dialog",
};

test("every component in the design system has its page", () => {
  const ui = join(app, "..", "ui", "src", "components");
  const files = [...readdirSync(join(ui, "ui")), ...readdirSync(ui)].filter((f) => f.endsWith(".tsx"));
  assert.ok(files.length > 60, "web/ui's components aren't where this test looks: have they moved?");
  const missing = files
    .map((f) => f.slice(0, -".tsx".length))
    .filter((name) => !pages.includes(coveredElsewhere[name] ?? name))
    .map((name) => `${name}.tsx has no page: content/docs/design-system/components/${name}.mdx`);
  assert.deepEqual(missing, []);
});

test("every component page opens with a preview, and is in the sidebar under a group", () => {
  const meta = JSON.parse(readFileSync(join(pagesDir, "meta.json"), "utf8")) as { pages: string[] };
  const listed = metaPages(meta);
  assert.equal(meta.pages[0], "index");
  assert.match(meta.pages[1], /^---.+---$/, "the first component comes under a group");
  for (const page of pages) {
    assert.ok(listed.includes(page), `${page}.mdx isn't in the components' meta.json`);
    if (page === "index") continue;
    assert.ok((named.get(page) ?? []).length > 0, `${page}.mdx has no live preview`);
  }
});
