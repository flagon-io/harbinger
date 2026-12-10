import assert from "node:assert/strict";
import { test } from "node:test";

import { parseLlmsTxt } from "@harbinger/config/llms";

import { docsLlmsTxt, inOrder, markdownPath, pageMarkdown, treeOrder } from "./llms.ts";
import { sections } from "./sections.ts";
import { installs } from "./sites.fixture.ts";

// A page in each section, the team's included, as the docs' source hands them over.
const pages = [
  { url: "/get-started", title: "Get started", description: "Sign up and make a workspace." },
  { url: "/get-started/support", title: "Support", description: "Where to get help." },
  { url: "/platform", title: "Platform", description: "The core." },
  { url: "/api", title: "The API", description: "Everything, over HTTPS." },
  { url: "/api/mcp", title: "Connect an MCP client", description: "As you." },
  { url: "/brand", title: "Brand", description: "The mark." },
  { url: "/engineering/architecture", title: "Architecture", description: "How it's built." },
  { url: "/design-system", title: "Design system", description: "The components." },
];

// The sections each environment shows (lib/team.ts): every one on staging, never the team's in production.
const shown = (team: boolean) => sections.filter((s) => team || !s.team);

test("the docs' llms.txt has a title, a summary, a section of pages each, and links an agent can follow alone", () => {
  for (const [name, here] of Object.entries(installs)) {
    const parsed = parseLlmsTxt(docsLlmsTxt(here, shown(true), pages));
    assert.equal(parsed.title, "Harbinger Docs");
    assert.match(parsed.summary ?? "", /platform a business runs on/);
    assert.ok(parsed.details.includes(here.api) && parsed.details.includes(here.mcp), name);
    for (const section of parsed.sections) {
      assert.ok(section.links.length > 0, `${section.title} lists something`);
      for (const link of section.links) {
        assert.ok(URL.canParse(link.url), `${link.url} is absolute`);
        assert.ok(
          link.url.startsWith(`${here.docs}/`) ||
            link.url.startsWith(`${here.api}/`) ||
            link.url.startsWith(`${here.www}/`),
          `${link.url} is ${name}'s`,
        );
      }
    }
  }
});

test("each page is its markdown, with its description, under its section", () => {
  const parsed = parseLlmsTxt(docsLlmsTxt(installs.staging, shown(true), pages));
  const started = parsed.sections.find((s) => s.title === "Get started");
  assert.deepEqual(started?.links, [
    {
      name: "Get started",
      url: "https://docs.useharbinger.dev/get-started.md",
      notes: "Sign up and make a workspace.",
    },
    { name: "Support", url: "https://docs.useharbinger.dev/get-started/support.md", notes: "Where to get help." },
  ]);
  const api = parsed.sections.find((s) => s.title === "API");
  assert.ok(
    api?.links.some((l) => l.url === "https://api.useharbinger.dev/openapi.json"),
    "the API's own document",
  );
  const optional = parsed.sections.at(-1);
  assert.equal(optional?.title, "Optional");
  assert.deepEqual(
    optional?.links.map((l) => l.url),
    ["https://docs.useharbinger.dev/llms-full.txt", "https://useharbinger.dev/llms.txt"],
  );
});

test("the team's sections are there on staging, and never in production", () => {
  const team = sections.filter((s) => s.team).map((s) => s.title);
  const staging = parseLlmsTxt(docsLlmsTxt(installs.staging, shown(true), pages));
  const engineering = staging.sections.find((s) => s.title === "Engineering");
  assert.deepEqual(
    engineering?.links.map((l) => l.url),
    ["https://docs.useharbinger.dev/engineering/architecture.md"],
  );
  assert.ok(staging.sections.some((s) => s.title === "Design system"));
  const text = docsLlmsTxt(installs.production, shown(false), pages);
  const production = parseLlmsTxt(text);
  for (const title of team) {
    assert.ok(!production.sections.some((s) => s.title === title), `no ${title} in production`);
  }
  assert.ok(!/engineering|design-system/.test(text), "no team page's address in production");
});

test("an install without a public site leaves its llms.txt out", () => {
  const parsed = parseLlmsTxt(docsLlmsTxt({ ...installs.staging, www: null }, shown(false), pages));
  assert.deepEqual(
    parsed.sections.at(-1)?.links.map((l) => l.url),
    ["https://docs.useharbinger.dev/llms-full.txt"],
  );
});

test("pages are listed in their sidebar's order, any it doesn't name last", () => {
  const order = ["/brand", "/get-started", "/get-started/support"];
  assert.deepEqual(
    inOrder(pages, order)
      .slice(0, 4)
      .map((p) => p.url),
    ["/brand", "/get-started", "/get-started/support", "/platform"],
  );
  const tree = {
    children: [
      {
        type: "folder",
        index: { url: "/get-started" },
        children: [
          { type: "page", url: "/get-started/support" },
          { type: "separator" },
          { type: "folder", children: [{ type: "page", url: "/get-started/self-hosting/install" }] },
        ],
      },
      { type: "page", url: "/platform" },
    ],
  };
  assert.deepEqual(treeOrder(tree), [
    "/get-started",
    "/get-started/support",
    "/get-started/self-hosting/install",
    "/platform",
  ]);
});

test("a page's markdown says where the page is", () => {
  assert.ok(
    pageMarkdown(installs.staging, { url: "/get-started", title: "Get started" }, "Text.").startsWith(
      "# Get started (https://docs.useharbinger.dev/get-started)\n\nText.",
    ),
  );
});

test("only the sections' pages have markdown: not the home page, the reference or a file", () => {
  assert.equal(markdownPath("/get-started"), "/get-started.md");
  assert.equal(markdownPath("/api/mcp"), "/api/mcp.md");
  for (const path of ["/", "/api/reference", "/api/reference/workspaces", "/get-started.md", "/llms.txt", "/og/x"]) {
    assert.equal(markdownPath(path), null, path);
  }
});
