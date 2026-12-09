import assert from "node:assert/strict";
import { test } from "node:test";

import { localizeText, productionText } from "@harbinger/config";

import { emailRecords } from "./emails.ts";
import { installs } from "./sites.fixture.ts";
import type { OperationResult } from "./reference/search.ts";
import {
  groupResults,
  highlightParts,
  type IndexRecord,
  limits,
  localizeGroups,
  looksLikeEndpoint,
  type PageInfo,
  referenceSection,
  snippet,
} from "./search.ts";

const pages: Record<string, PageInfo> = {
  "/engineering/architecture": {
    title: "Architecture",
    description: "How it's built, and why.",
    headings: { tenancy: "Tenancy", "the-shape": "The shape" },
  },
  "/platform": { title: "The platform", headings: { tenants: "Tenants" } },
  "/design-system/emails/tenants/invitation": { title: "Invitation", headings: {} },
};
const page = (url: string) => pages[url];

const records: IndexRecord[] = [
  {
    id: "/engineering/architecture",
    type: "page",
    content: "Architecture",
    breadcrumbs: ["Docs", "Engineering"],
    url: "/engineering/architecture",
  },
  {
    id: "/engineering/architecture#1",
    type: "text",
    content:
      "A **tenant** is a company using Harbinger. Its data lives in shared tables, every row carrying `tenant_id`.",
    url: "/engineering/architecture#tenancy",
  },
  {
    id: "/engineering/architecture#2",
    type: "text",
    content: "Another tenant's resource is 404.",
    url: "/engineering/architecture#tenancy",
  },
  {
    id: "/engineering/architecture#3",
    type: "text",
    content: "![One schema per service, rows isolated by tenant](diagrams/the-shape.svg)",
    url: "/engineering/architecture#the-shape",
  },
  { id: "/platform", type: "page", content: "The platform", breadcrumbs: ["Docs", "Platform"], url: "/platform" },
  { id: "/platform#1", type: "heading", content: "Tenants", url: "/platform#tenants" },
  {
    id: "/design-system/emails/tenants/invitation",
    type: "page",
    content: "Invitation",
    breadcrumbs: ["Docs", "Design system", "Emails", "Tenants"],
    url: "/design-system/emails/tenants/invitation",
  },
  {
    id: "/design-system/emails/tenants/invitation#1",
    type: "text",
    content: '<EmailFrame service="tenants" id="invitation" />',
    url: "/design-system/emails/tenants/invitation#as-it-renders",
  },
];

const operations: OperationResult[] = [
  {
    id: "/api/reference/workspaces#list-workspaces",
    type: "heading",
    content: "List your workspaces · GET /workspaces",
    breadcrumbs: ["API reference", "Workspaces"],
    url: "/api/reference/workspaces#list-workspaces",
    description: "Every workspace you belong to. Newest first.",
    method: "get",
    path: "/workspaces",
  },
  {
    id: "/api/reference/workspaces",
    type: "page",
    content: "Workspaces",
    breadcrumbs: ["API reference"],
    url: "/api/reference/workspaces",
    description: "Where a business's data lives.",
  },
];

test("results are grouped by section, each page followed by its headings, with breadcrumbs and snippets", () => {
  const groups = groupResults(records, [], "tenant", page);
  assert.deepEqual(
    groups.map((g) => g.section),
    ["Engineering", "Platform"],
  );
  const [architecture, tenancy, shape] = groups[0].hits;
  assert.deepEqual(architecture, {
    id: "/engineering/architecture",
    kind: "page",
    title: "Architecture",
    url: "/engineering/architecture",
    breadcrumbs: ["Engineering"],
    snippet: "How it's built, and why.",
  });
  assert.equal(tenancy.kind, "heading");
  assert.equal(tenancy.title, "Tenancy");
  assert.equal(tenancy.url, "/engineering/architecture#tenancy");
  assert.deepEqual(tenancy.breadcrumbs, ["Engineering", "Architecture"]);
  // The first paragraph under a heading is its snippet, without markdown's marks.
  assert.equal(
    tenancy.snippet,
    "A tenant is a company using Harbinger. Its data lives in shared tables, every row carrying tenant_id.",
  );
  assert.equal(shape.snippet, "One schema per service, rows isolated by tenant");
  // A heading that matched itself is a hit under its page.
  assert.deepEqual(
    groups[1].hits.map((h) => [h.kind, h.title]),
    [
      ["page", "The platform"],
      ["heading", "Tenants"],
    ],
  );
});

test("a page whose only matches are a component's tag is left out, unless its title matches", () => {
  assert.ok(!JSON.stringify(groupResults(records, [], "tenant", page)).includes("Invitation"));
  const invitation = records.filter((r) => r.url.startsWith("/design-system/"));
  const titled = groupResults(invitation, [], "invitation", page);
  assert.deepEqual(titled[0].hits[0].breadcrumbs, ["Design system", "Emails", "Tenants"]);
});

test("an email the search finds is the gallery showing it, under its section, its subject the snippet", () => {
  const email = {
    service: "identity",
    id: "sign-in-code",
    name: "Sign-in code",
    description: "Sent when someone asks to sign in with a code.",
    to: "alex@example.com",
    subject: "Your Harbinger sign-in code",
    text: "",
    html: "",
  };
  const groups = groupResults(emailRecords([email], "sign-in code"), [], "sign-in code", page);
  assert.deepEqual(groups, [
    {
      section: "Design system",
      hits: [
        {
          id: "/design-system/emails?email=identity/sign-in-code",
          kind: "page",
          title: "Sign-in code",
          url: "/design-system/emails?email=identity/sign-in-code",
          breadcrumbs: ["Design system", "Emails"],
          snippet: "Your Harbinger sign-in code",
        },
      ],
    },
  ]);
});

test("the API reference's operations carry their method and path, last unless the query reads as an endpoint", () => {
  const groups = groupResults(records, operations, "tenant", page);
  assert.equal(groups.at(-1)?.section, referenceSection);
  const [operation, group] = groups.at(-1)!.hits;
  assert.deepEqual(operation, {
    id: "/api/reference/workspaces#list-workspaces",
    kind: "operation",
    title: "List your workspaces",
    url: "/api/reference/workspaces#list-workspaces",
    breadcrumbs: ["API reference", "Workspaces"],
    snippet: "Every workspace you belong to.",
    method: "get",
    path: "/workspaces",
  });
  assert.equal(group.kind, "page");
  assert.equal(groupResults(records, operations, "GET /workspaces", page)[0].section, referenceSection);
  assert.ok(looksLikeEndpoint("/workspaces"));
  assert.ok(looksLikeEndpoint("delete member"));
  assert.ok(!looksLikeEndpoint("tenancy"));
});

test("results are capped: headings under a page, hits in a section, and hits in all", () => {
  const many: IndexRecord[] = [];
  for (let p = 0; p < 12; p++) {
    const url = `/engineering/page-${p}`;
    many.push({ id: url, type: "page", content: `Page ${p}`, breadcrumbs: ["Docs", "Engineering"], url });
    for (let h = 0; h < 5; h++) {
      many.push({ id: `${url}#${h}`, type: "heading", content: `Heading ${h}`, url: `${url}#h-${h}` });
    }
  }
  const [group] = groupResults(many, [], "heading", () => undefined);
  assert.equal(group.hits.length, limits.perSection);
  assert.equal(group.hits.filter((h) => h.kind === "heading").length, limits.headingsPerPage + 1);
  const sections = ["get-started", "platform", "api", "brand", "product", "engineering", "design"];
  const wide: IndexRecord[] = sections.flatMap((s) =>
    Array.from({ length: 6 }, (_, i) => ({
      id: `/${s}/p${i}`,
      type: "page" as const,
      content: `Heading ${i}`,
      url: `/${s}/p${i}`,
    })),
  );
  const total = groupResults(wide, [], "heading", () => undefined).reduce((n, g) => n + g.hits.length, 0);
  assert.equal(total, limits.total);
});

test("a snippet is cut to a window around the first match, and a table's row reads as its cells", () => {
  const long = `${"Words that come before the match. ".repeat(6)}Here the tenant is named, and more words follow it. ${"Trailing words. ".repeat(10)}`;
  const s = snippet({ content: long }, "tenant", 80) ?? "";
  assert.ok(s.startsWith("…") && s.endsWith("…"), s);
  assert.ok(s.includes("tenant"));
  assert.ok(s.length <= 82);
  assert.equal(
    snippet({ content: "| Service | Owns |\n| --- | --- |\n| `tenants` | Workspaces, **members** |", table: "t" }, "x"),
    "tenants · Workspaces, members",
  );
  assert.equal(snippet({ content: '<EmailText service="tenants" />' }, "tenants"), undefined);
  assert.equal(snippet({ content: "See [the API](/api) for more." }, "api"), "See the API for more.");
});

test("highlighting marks each word of the query, whatever its case", () => {
  assert.deepEqual(highlightParts("Tenants keep their tenant_id", "tenant ID"), [
    { text: "Tenant", match: true },
    { text: "s keep their ", match: false },
    { text: "tenant", match: true },
    { text: "_", match: false },
    { text: "id", match: true },
  ]);
  assert.deepEqual(highlightParts("a (b)", "(b"), [
    { text: "a ", match: false },
    { text: "(b", match: true },
    { text: ")", match: false },
  ]);
  assert.deepEqual(highlightParts("text", "  "), [{ text: "text", match: false }]);
});

// The index as the pages are written, naming production's addresses: a page whose addresses follow the environment,
// and one that keeps them as written (lib/rehype-hosts.ts's literalHostPages).
const hosts: IndexRecord[] = [
  { id: "/api", type: "page", content: "The API", breadcrumbs: ["Docs", "API"], url: "/api" },
  {
    id: "/api#1",
    type: "text",
    content: "Every request goes to `https://api.useharbinger.com`, as `curl https://api.useharbinger.com/users/me`.",
    url: "/api#requests",
  },
  {
    id: "/engineering/deployment",
    type: "page",
    content: "Deployment",
    breadcrumbs: ["Docs", "Engineering"],
    url: "/engineering/deployment",
  },
  {
    id: "/engineering/deployment#1",
    type: "text",
    content: "Production's API is api.useharbinger.com; staging's, api.useharbinger.dev.",
    url: "/engineering/deployment#environments",
  },
];
const hostPages: Record<string, PageInfo> = {
  "/api": { title: "The API", headings: { requests: "Requests" } },
  "/engineering/deployment": { title: "Deployment", headings: { environments: "Environments" } },
};
const hostOperations: OperationResult[] = [
  {
    id: "/api/reference/oauth#token",
    type: "heading",
    content: "Get a token · POST /oauth/token",
    breadcrumbs: ["API reference", "OAuth"],
    url: "/api/reference/oauth#token",
    description: "A token for https://api.useharbinger.com.",
    method: "post",
    path: "/oauth/token",
  },
];

// The route's search, as it runs in an environment: the query in production's addresses, the results in this one's.
function searchIn(environment: "production" | "staging" | "local", typed: string) {
  const query = productionText(typed, installs[environment]);
  // The index's search: each record holding every word of the query.
  const words = query.toLowerCase().split(/\s+/);
  const found = hosts.filter((r) => r.type === "page" || words.every((w) => r.content.toLowerCase().includes(w)));
  const groups = groupResults(found, hostOperations, query, (url) => hostPages[url]);
  return localizeGroups(groups, (text, page) =>
    page === "/engineering/deployment" ? text : localizeText(text, installs[environment]),
  );
}

const snippets = (groups: ReturnType<typeof searchIn>) =>
  groups.flatMap((g) => g.hits.filter((h) => h.snippet).map((h) => [h.url, h.snippet]));

test("each environment's address finds what production's does, and the results name that environment's", () => {
  const production = snippets(searchIn("production", "api.useharbinger.com"));
  assert.deepEqual(production, [
    [
      "/api#requests",
      "Every request goes to https://api.useharbinger.com, as curl https://api.useharbinger.com/users/me.",
    ],
    [
      "/engineering/deployment#environments",
      "Production's API is api.useharbinger.com; staging's, api.useharbinger.dev.",
    ],
    ["/api/reference/oauth#token", "A token for https://api.useharbinger.com."],
  ]);
  // On staging, its address finds the same hits; a page that keeps its addresses as written still shows production's.
  assert.deepEqual(snippets(searchIn("staging", "api.useharbinger.dev")), [
    [
      "/api#requests",
      "Every request goes to https://api.useharbinger.dev, as curl https://api.useharbinger.dev/users/me.",
    ],
    [
      "/engineering/deployment#environments",
      "Production's API is api.useharbinger.com; staging's, api.useharbinger.dev.",
    ],
    ["/api/reference/oauth#token", "A token for https://api.useharbinger.dev."],
  ]);
  // Locally, too.
  assert.deepEqual(snippets(searchIn("local", "localhost:8080")), [
    ["/api#requests", "Every request goes to http://localhost:8080, as curl http://localhost:8080/users/me."],
    [
      "/engineering/deployment#environments",
      "Production's API is api.useharbinger.com; staging's, api.useharbinger.dev.",
    ],
    ["/api/reference/oauth#token", "A token for http://localhost:8080."],
  ]);
});

test("a hit's title and breadcrumbs name this environment's addresses too, its other fields as they were", () => {
  const groups: Parameters<typeof localizeGroups>[0] = [
    {
      section: "Get started",
      hits: [
        { id: "/a", kind: "page", title: "Calling api.useharbinger.com", url: "/a", breadcrumbs: ["Get started"] },
        {
          id: "/a#b",
          kind: "heading",
          title: "Tokens",
          url: "/a#b",
          breadcrumbs: ["Get started", "Calling api.useharbinger.com"],
        },
      ],
    },
  ];
  const seen: string[] = [];
  const localized = localizeGroups(groups, (text, page) => {
    seen.push(page);
    return localizeText(text, installs.staging);
  });
  assert.deepEqual(localized[0].hits, [
    { id: "/a", kind: "page", title: "Calling api.useharbinger.dev", url: "/a", breadcrumbs: ["Get started"] },
    {
      id: "/a#b",
      kind: "heading",
      title: "Tokens",
      url: "/a#b",
      breadcrumbs: ["Get started", "Calling api.useharbinger.dev"],
    },
  ]);
  // Each text is localized by its page, without its anchor.
  assert.deepEqual([...new Set(seen)], ["/a"]);
});
