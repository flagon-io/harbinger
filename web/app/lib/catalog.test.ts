import assert from "node:assert/strict";
import { test } from "node:test";

import {
  catalogFilter,
  catalogPath,
  catalogQuery,
  fieldsOf,
  filtered,
  formatDuration,
  type Item,
  itemFields,
  itemPatch,
  kindLabel,
  newItemBody,
  taxBehaviorLabel,
} from "./catalog.ts";

const item: Item = {
  id: "item_01kc54x3swfmn9p7jcbnq7z2mv",
  kind: "service",
  name: "Tune-up",
  description: "Inspect and adjust.",
  unit_price: { amount: "12550", currency: "USD", per: "each" },
  tax_behavior: "exclusive",
  tax_code: "general",
  duration: 5400,
  active: true,
  registration_number: "",
  active_ingredient: "",
  version: 3,
  created_at: "2026-12-08T09:30:00Z",
  updated_at: "2026-12-08T09:30:00Z",
};

test("a kind and a tax behavior read as words, and one the app doesn't know as the API wrote it", () => {
  assert.equal(kindLabel("service"), "Service");
  assert.equal(kindLabel("product"), "Product");
  assert.equal(kindLabel("bundle"), "bundle");
  assert.equal(taxBehaviorLabel("exclusive"), "Tax added on top");
  assert.equal(taxBehaviorLabel("inclusive"), "Tax included in the price");
});

test("a duration reads in days, hours and minutes, leaving out what's zero", () => {
  assert.equal(formatDuration(5400), "1 h 30 min");
  assert.equal(formatDuration(2700), "45 min");
  assert.equal(formatDuration(7200), "2 h");
  assert.equal(formatDuration(86400), "1 d");
  assert.equal(formatDuration(90060), "1 d 1 h 1 min");
  assert.equal(formatDuration(20), "Under a minute");
});

test("a page's filters are what the API knows, and nothing else", () => {
  assert.deepEqual(catalogFilter({}), {});
  assert.deepEqual(catalogFilter({ kind: "service", active: "true", q: "  tune " }), {
    kind: "service",
    active: true,
    q: "tune",
  });
  assert.deepEqual(catalogFilter({ kind: "product", active: "false" }), { kind: "product", active: false });
  assert.deepEqual(catalogFilter({ kind: "bundle", active: "yes", q: "   " }), {});
  assert.deepEqual(catalogFilter({ kind: ["service", "product"], q: ["a", "b"] }), {});
  assert.equal(catalogFilter({ q: "x".repeat(300) }).q?.length, 200);
  assert.equal(filtered({}), false);
  assert.equal(filtered({ active: false }), true);
});

test("the list's query carries the filters and the cursor, each only when it's there", () => {
  assert.equal(catalogQuery({}), "");
  assert.equal(catalogQuery({ kind: "service" }), "?kind=service");
  assert.equal(catalogQuery({ active: false }), "?active=false");
  assert.equal(
    catalogQuery({ kind: "product", active: true, q: "a b&c" }, "x/y"),
    "?kind=product&active=true&q=a+b%26c&cursor=x%2Fy",
  );
  assert.equal(catalogQuery({}, "abc"), "?cursor=abc");
});

test("the API's paths name the workspace and the item", () => {
  assert.equal(catalogPath("workspace_1"), "/workspaces/workspace_1/catalog-items");
  assert.equal(catalogPath("workspace_1", "item_2"), "/workspaces/workspace_1/catalog-items/item_2");
});

test("an item's form starts with its price in major units and its duration in minutes", () => {
  assert.deepEqual(itemFields(item), {
    kind: "service",
    name: "Tune-up",
    description: "Inspect and adjust.",
    price: "125.50",
    currency: "USD",
    per: "each",
    duration: "90",
    tax_behavior: "exclusive",
    tax_code: "general",
    registration_number: "",
    active_ingredient: "",
  });
  assert.equal(itemFields({ ...item, duration: null }).duration, "");
});

test("a form's fields are trimmed, and one it didn't send is empty", () => {
  const form = new FormData();
  form.set("name", "  Tune-up ");
  form.set("price", " 12 ");
  const fields = fieldsOf(form);
  assert.equal(fields.name, "Tune-up");
  assert.equal(fields.price, "12");
  assert.equal(fields.duration, "");
});

test("a new item's body has its price in minor units, its duration in seconds, and leaves out what's empty", () => {
  const fields = { ...itemFields(item), description: "", price: "95", per: "hour", duration: "45" };
  assert.deepEqual(newItemBody(fields), {
    body: {
      kind: "service",
      name: "Tune-up",
      unit_price: { amount: "9500", currency: "USD", per: "hour" },
      tax_behavior: "exclusive",
      duration: 2700,
    },
  });
  const product = newItemBody({ ...fields, kind: "product", duration: "45", tax_behavior: "" });
  assert.ok("body" in product);
  assert.equal(product.body.duration, undefined);
  assert.equal(product.body.tax_behavior, undefined);
});

test("a new item's price and duration are checked before asking", () => {
  assert.deepEqual(newItemBody({ ...itemFields(item), price: "abc", duration: "0" }), {
    errors: {
      "unit_price.amount": "Enter a price of zero or more, such as 125.00.",
      duration: "Enter whole minutes, from 1 to 43,200.",
    },
  });
  assert.ok("errors" in newItemBody({ ...itemFields(item), duration: "1.5" }));
  assert.ok("errors" in newItemBody({ ...itemFields(item), duration: "43201" }));
});

test("an unchanged form is an empty patch, however its price is written", () => {
  assert.deepEqual(itemPatch(item, itemFields(item)), { patch: {} });
  assert.deepEqual(itemPatch(item, { ...itemFields(item), price: "125.5" }), { patch: {} });
  // A duration that isn't whole minutes is unchanged as long as its minutes are.
  assert.deepEqual(itemPatch({ ...item, duration: 5410 }, itemFields({ ...item, duration: 5410 })), { patch: {} });
});

test("a patch sends only what changed, clearing with null", () => {
  assert.deepEqual(itemPatch(item, { ...itemFields(item), name: "Tune-up plus", description: "" }), {
    patch: { name: "Tune-up plus", description: null },
  });
  assert.deepEqual(itemPatch(item, { ...itemFields(item), price: "130", per: "hour" }), {
    patch: { unit_price: { amount: "13000", currency: "USD", per: "hour" } },
  });
  assert.deepEqual(itemPatch(item, { ...itemFields(item), duration: "" }), { patch: { duration: null } });
  assert.deepEqual(itemPatch(item, { ...itemFields(item), kind: "product" }), {
    patch: { kind: "product", duration: null },
  });
  assert.deepEqual(itemPatch(item, { ...itemFields(item), tax_behavior: "inclusive", tax_code: "services" }), {
    patch: { tax_behavior: "inclusive", tax_code: "services" },
  });
  // A tax code left empty is no change: the API keeps one always.
  assert.deepEqual(itemPatch(item, { ...itemFields(item), tax_code: "" }), { patch: {} });
});

test("a patch's price and duration are checked before asking", () => {
  assert.ok("errors" in itemPatch(item, { ...itemFields(item), price: "-1" }));
  assert.ok("errors" in itemPatch(item, { ...itemFields(item), duration: "x" }));
});

test("a product carries its registration number and active ingredients; a service never does", () => {
  const product: Item = { ...item, kind: "product", duration: null };
  const fields = { ...itemFields(product), registration_number: "12345-678", active_ingredient: "Ingredient A 7.9%" };
  const made = newItemBody(fields);
  assert.ok("body" in made);
  assert.equal(made.body.registration_number, "12345-678");
  assert.equal(made.body.active_ingredient, "Ingredient A 7.9%");
  const service = newItemBody({ ...fields, kind: "service" });
  assert.ok("body" in service);
  assert.equal(service.body.registration_number, undefined);

  const regulated: Item = { ...product, registration_number: "12345-678", active_ingredient: "Ingredient A 7.9%" };
  assert.deepEqual(itemPatch(regulated, itemFields(regulated)), { patch: {} });
  assert.deepEqual(itemPatch(regulated, { ...itemFields(regulated), registration_number: "" }), {
    patch: { registration_number: null },
  });
  assert.deepEqual(itemPatch(regulated, { ...itemFields(regulated), kind: "service" }), {
    patch: { kind: "service", registration_number: null, active_ingredient: null },
  });
});
