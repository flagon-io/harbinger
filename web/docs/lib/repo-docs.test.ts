import assert from "node:assert/strict";
import { readdirSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { type Lookup, resolveRepoLink } from "./repo-docs.ts";
import { sections } from "./sections.ts";

const repo = join(import.meta.dirname, "..", "..", "..");

const tree: Record<string, "file" | "dir"> = {
  "docs/engineering": "dir",
  "docs/product": "dir",
  "docs/engineering/deployment.md": "file",
  "internal/httpapi": "dir",
  "internal/httpapi/etag.go": "file",
  "AGENTS.md": "file",
};
const lookup: Lookup = (path) => tree[path];
const from = "docs/engineering/architecture.md";

test("a link to another doc goes to its page on the site, keeping its anchor", () => {
  assert.equal(resolveRepoLink(from, "deployment.md", lookup), "/engineering/deployment");
  assert.equal(resolveRepoLink(from, "./deployment.md#rolling-back", lookup), "/engineering/deployment#rolling-back");
  assert.equal(
    resolveRepoLink(from, "apps.md#decided-and-when-to-revisit", lookup),
    "/engineering/apps#decided-and-when-to-revisit",
  );
  assert.equal(resolveRepoLink(from, "index.md", lookup), "/engineering");
  assert.equal(resolveRepoLink(from, "../product/index.md", lookup), "/product");
  assert.equal(resolveRepoLink(from, "../product/", lookup), "/product");
  assert.equal(
    resolveRepoLink("docs/product/index.md", "../engineering/deployment.md", lookup),
    "/engineering/deployment",
  );
});

test("so does a link to one of the site's own pages, in content/docs", () => {
  const design = "docs/design/index.md";
  assert.equal(
    resolveRepoLink(design, "../../web/docs/content/docs/design-system/index.mdx", lookup),
    "/design-system",
  );
  assert.equal(
    resolveRepoLink(design, "../../web/docs/content/docs/design-system/baselines.mdx#type", lookup),
    "/design-system/baselines#type",
  );
});

test("a link to anything else in the repository goes to it on GitHub", () => {
  const github = "https://github.com/flagon-io/harbinger";
  assert.equal(resolveRepoLink(from, "../../AGENTS.md", lookup), `${github}/blob/main/AGENTS.md`);
  assert.equal(resolveRepoLink(from, "../../internal/httpapi", lookup), `${github}/tree/main/internal/httpapi`);
  assert.equal(
    resolveRepoLink(from, "../../internal/httpapi/etag.go#L10", lookup),
    `${github}/blob/main/internal/httpapi/etag.go#L10`,
  );
});

test("an address, a path from the site's root, an anchor, or a link out of the repository is left alone", () => {
  for (const href of ["https://fly.io", "mailto:a@b.co", "/api#errors", "#the-shape", "", "../../../outside.md"]) {
    assert.equal(resolveRepoLink(from, href, lookup), undefined, href);
  }
});

// Each folder of docs/ is a team section: it's hidden in production only by being one (lib/team.ts), so a folder
// without a section, or a page loose in docs/ itself, would be public.
test("every folder in docs/ is one of the team's sections, and every doc is in one", () => {
  const docs = join(repo, "docs");
  for (const name of readdirSync(docs)) {
    if (statSync(join(docs, name)).isDirectory()) {
      const section = sections.find((s) => s.url === `/${name}`);
      assert.ok(section?.team, `docs/${name} is no team section in lib/sections.ts`);
    } else {
      assert.ok(!/\.mdx?$/.test(name), `docs/${name} is in no section: move it into one of docs/'s folders`);
    }
  }
});
