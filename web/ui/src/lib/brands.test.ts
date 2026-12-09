// The brand on <html> is the default, except on a machine of your own, where the preview cookie may name another: it
// fails closed everywhere else, and on any name that isn't a brand.
import assert from "node:assert/strict";
import { test } from "node:test";

import { preferenceCookieName } from "@harbinger/config";

import { brandCookieName, brands, chosenBrand, defaultBrand } from "./brands.ts";

test("the default is Flare, one of the brands", () => {
  assert.equal(defaultBrand, "flare");
  assert.ok(brands.includes(defaultBrand));
});

test("the preview cookie is a shared preference cookie", () => {
  assert.equal(brandCookieName, preferenceCookieName("brand"));
});

test("locally, the cookie picks any brand there is, and nothing else", () => {
  for (const brand of brands) assert.equal(chosenBrand(brand, "local"), brand);
  for (const value of [undefined, "", "Flare", "v2", "flare "]) {
    assert.equal(chosenBrand(value, "local"), defaultBrand, String(value));
  }
});

test("anywhere but local, the cookie is ignored", () => {
  for (const env of ["test", "staging", "production", undefined, ""]) {
    for (const brand of [...brands, "v2"]) assert.equal(chosenBrand(brand, env), defaultBrand, `${brand} in ${env}`);
  }
});
