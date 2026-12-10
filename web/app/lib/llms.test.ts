import assert from "node:assert/strict";
import { test } from "node:test";

import { parseLlmsTxt } from "@harbinger/config/llms";

import { workspaceAt } from "./workspaces.ts";
import { appLlmsTxt } from "./llms.ts";

const staging = {
  app: "https://app.useharbinger.dev",
  www: "https://useharbinger.dev",
  docs: "https://docs.useharbinger.dev",
};

test("the app's llms.txt says its pages are a person's, and where an agent works instead", () => {
  const parsed = parseLlmsTxt(appLlmsTxt(staging));
  assert.equal(parsed.title, "Harbinger app");
  assert.match(parsed.summary ?? "", /needs a person signed in/);
  assert.match(parsed.details, /API/);
  assert.match(parsed.details, /MCP/);
  assert.deepEqual(
    parsed.sections.map((s) => s.title),
    ["App", "Docs", "Optional"],
  );
  const links = parsed.sections.flatMap((s) => s.links.map((l) => l.url));
  for (const url of [
    "https://app.useharbinger.dev/login",
    "https://docs.useharbinger.dev/llms.txt",
    "https://docs.useharbinger.dev/api/mcp.md",
    "https://useharbinger.dev/llms.txt",
  ]) {
    assert.ok(links.includes(url), url);
  }
  for (const url of links) {
    assert.ok(URL.canParse(url), `${url} is absolute`);
  }
});

test("an install without docs or a site names neither", () => {
  const text = appLlmsTxt({ app: staging.app, www: null, docs: null });
  const parsed = parseLlmsTxt(text);
  assert.deepEqual(
    parsed.sections.map((s) => s.title),
    ["App"],
  );
  assert.ok(!text.includes("useharbinger.dev/llms.txt") && !text.includes("docs."));
});

test("llms.txt is never taken for a workspace's address", () => {
  assert.equal(workspaceAt("/llms.txt"), null);
});
