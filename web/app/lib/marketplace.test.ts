import assert from "node:assert/strict";
import { test } from "node:test";

import {
  homeSections,
  installationsLabel,
  type Listing,
  type ListingCategory,
  listingHref,
  listingRevisionBody,
  listingsPath,
  marketplaceHref,
  marketplaceQuery,
  narrowed,
  PER_CATEGORY,
  resultsHeading,
  revisionStateLabel,
  sortOptions,
  typeLine,
  view,
} from "./marketplace.ts";

const listing = (slug: string, more: Partial<Listing> = {}): Listing => ({
  id: `app_${slug}`,
  slug,
  name: slug,
  summary: "",
  description: "",
  categories: ["sales"],
  kind: "app",
  by_harbinger: true,
  publisher: { workspace_id: null, name: "Harbinger", verified: true },
  featured: false,
  installations: 0,
  published_at: "2026-12-01T00:00:00Z",
  installation_id: null,
  progress: "",
  adds: { records: [], pages: [], tools: [], extensions: [] },
  ...more,
});

const category = (slug: string, listings = 0): ListingCategory => ({ slug, name: slug, summary: "", listings });

test("an address's view keeps what the marketplace has, and drops the rest", () => {
  assert.deepEqual(
    marketplaceQuery({
      q: "  pipe  ",
      category: "sales",
      publisher: "official",
      installed: "false",
      adds: "tools",
      kind: "bundle",
      sort: "recent",
    }),
    {
      q: "pipe",
      category: "sales",
      publisher: "official",
      installed: "false",
      adds: "tools",
      kind: "bundle",
      sort: "recent",
    },
  );
  assert.deepEqual(
    marketplaceQuery({ q: ["a", "b"], category: "Not A Slug!", publisher: "everyone", sort: "random" }),
    { q: "a", category: "", publisher: "", installed: "", adds: "", kind: "", sort: "" },
  );
  assert.equal(
    marketplaceQuery({ kind: "foundation" }).kind,
    "",
    "the foundation apps are part of Harbinger, never a kind of listing",
  );
  assert.equal(marketplaceQuery({ q: "x".repeat(150) }).q.length, 100);
});

test("the view is the home, a category, or results", () => {
  const none = marketplaceQuery({});
  assert.equal(view(none), "home");
  assert.equal(narrowed(none), false);
  assert.equal(view({ ...none, category: "sales" }), "category");
  assert.equal(view({ ...none, category: "sales", sort: "name" }), "category");
  assert.equal(view({ ...none, sort: "name" }), "results");
  assert.equal(view({ ...none, q: "pipe" }), "results");
  assert.equal(view({ ...none, category: "sales", installed: "true" }), "results");
});

test("a view's listings are asked for with its query, and links keep it", () => {
  assert.equal(
    listingsPath("workspace_1", { q: "deal stage", category: "sales", sort: "" }),
    "/workspaces/workspace_1/listings?q=deal+stage&category=sales&limit=100",
  );
  assert.equal(
    listingsPath("workspace_1", {}, { featured: true, limit: 6 }),
    "/workspaces/workspace_1/listings?featured=true&limit=6",
  );
  assert.equal(marketplaceHref("acme"), "/acme/apps");
  assert.equal(marketplaceHref("acme", { category: "sales", kind: "" }), "/acme/apps?category=sales");
});

test("the home's sections come from one catalog", () => {
  const all = [
    listing("pipeline", { featured: true, published_at: "2026-12-02T00:00:00Z" }),
    listing("crm-bundle", { kind: "bundle", categories: ["sales", "service"] }),
    ...Array.from({ length: 6 }, (_, i) => listing(`sales-${i}`)),
    listing("time", { categories: ["work"], published_at: "2026-12-03T00:00:00Z" }),
  ];
  const home = homeSections(all, [category("sales"), category("service"), category("people"), category("work")]);
  assert.deepEqual(
    home.featured.map((l) => l.slug),
    ["pipeline"],
  );
  assert.deepEqual(
    home.recent.slice(0, 2).map((l) => l.slug),
    ["time", "pipeline"],
  );
  assert.equal(home.recent.length, 6);
  assert.deepEqual(
    home.bundles.map((l) => l.slug),
    ["crm-bundle"],
  );
  assert.deepEqual(
    home.categories.map((c) => [c.category.slug, c.listings.length]),
    [
      ["sales", PER_CATEGORY],
      ["service", 1],
      ["work", 1],
    ],
  );
});

test("a card says what it is and who it's by", () => {
  assert.equal(typeLine(listing("pipeline")), "App by Harbinger");
  assert.equal(typeLine(listing("crm-bundle", { kind: "bundle" })), "Bundle by Harbinger");
  assert.equal(
    typeLine(
      listing("form-relay", {
        by_harbinger: false,
        publisher: { workspace_id: "workspace_1", name: "Kestrel Labs", verified: false },
      }),
    ),
    "App by Kestrel Labs",
  );
  assert.equal(installationsLabel(0), null);
  assert.equal(installationsLabel(1000), "1,000+ workspaces");
});

test("a card goes to its install screen, or an installed connector to settings › Integrations", () => {
  const relay = { slug: "form-relay", categories: ["integrations", "marketing"], installation_id: null };
  assert.equal(listingHref("northwind", relay), "/northwind/apps/form-relay");
  assert.equal(
    listingHref("northwind", { ...relay, installation_id: "install_1" }),
    "/northwind/settings/integrations",
  );
  assert.equal(
    listingHref("northwind", { ...relay, categories: ["marketing", "integrations"], installation_id: "install_1" }),
    "/northwind/apps/form-relay",
  );
});

test("results say how many, and for what", () => {
  assert.equal(resultsHeading({ q: "pipe" }, 1, false), "1 result for “pipe”");
  assert.equal(resultsHeading({ q: "pipe" }, 100, true), "100+ results for “pipe”");
  assert.equal(resultsHeading({ q: "" }, 3, false), "3 apps");
  assert.deepEqual(
    sortOptions({ q: "" }).map((o) => o.label),
    ["Most installed", "Recently added", "Name"],
  );
  assert.deepEqual(
    sortOptions({ q: "pipe" }).map((o) => [o.value, o.label]),
    [
      ["", "Relevance"],
      ["installations", "Most installed"],
      ["recent", "Recently added"],
      ["name", "Name"],
    ],
  );
});

test("a listing's form is sent with its primary category first, each once", () => {
  const form = new FormData();
  form.set("name", " Form Relay ");
  form.set("summary", "Forms in, records out");
  form.set("description", "");
  form.set("primary_category", "marketing");
  form.append("categories", "work");
  form.append("categories", "marketing");
  assert.deepEqual(listingRevisionBody(form), {
    name: "Form Relay",
    summary: "Forms in, records out",
    description: "",
    categories: ["marketing", "work"],
  });
  assert.equal(revisionStateLabel("changes_requested"), "Changes requested");
});
