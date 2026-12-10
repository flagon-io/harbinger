import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Address,
  COUNTRIES,
  CUSTOMER_ROLES,
  addressFrom,
  addressLine,
  addressLines,
  countryName,
  currencies,
  currencyLabel,
  isCountry,
  optional,
  roleDescription,
  roleLabel,
} from "./customers.ts";

const denver: Address = {
  country: "US",
  lines: ["1550 Market St", "Suite 200"],
  dependent_locality: null,
  locality: "Denver",
  region: "CO",
  postal_code: "80202",
  sorting_code: null,
};

test("every role reads as words, with what it allows; one the app doesn't know as the API wrote it", () => {
  for (const role of CUSTOMER_ROLES) {
    assert.notEqual(roleLabel(role), role);
    assert.notEqual(roleDescription(role), "");
  }
  assert.equal(roleLabel("read_only"), "Read-only");
  assert.equal(roleLabel("guardian"), "guardian");
  assert.equal(roleDescription("guardian"), "");
  assert.equal(roleLabel("constructor"), "constructor");
});

test("an address is written as on an envelope, and on one line for a row", () => {
  assert.deepEqual(addressLines(denver), ["1550 Market St", "Suite 200", "Denver, CO 80202", "United States"]);
  assert.equal(
    addressLine({ ...denver, lines: ["1 Main St"], region: null }),
    "1 Main St, Denver, 80202, United States",
  );
  assert.deepEqual(
    addressLines({
      ...denver,
      lines: ["10 Rue de Rivoli"],
      locality: "Paris",
      region: null,
      postal_code: "75001",
      country: "FR",
    }),
    ["10 Rue de Rivoli", "Paris, 75001", "France"],
  );
});

test("countries are every ISO code, by name, and a code that isn't one stays as it is", () => {
  assert.ok(COUNTRIES.length > 240);
  assert.equal(countryName("GB"), "United Kingdom");
  assert.equal(countryName("??"), "??");
  assert.ok(isCountry("US"));
  assert.ok(!isCountry("XX"));
  const names = COUNTRIES.map((c) => c.name);
  assert.deepEqual(
    names,
    [...names].sort((a, b) => a.localeCompare(b, "en")),
  );
});

test("an address is read from a form: country upper-cased, empty lines and parts dropped", () => {
  const form = new FormData();
  form.set("country", " us ");
  form.append("line", "1550 Market St");
  form.append("line", "  ");
  form.set("locality", "Denver");
  form.set("region", "");
  form.set("postal_code", "80202");
  assert.deepEqual(addressFrom(form), {
    country: "US",
    lines: ["1550 Market St"],
    dependent_locality: null,
    locality: "Denver",
    region: null,
    postal_code: "80202",
    sorting_code: null,
  });
  assert.equal(optional(null), null);
  assert.equal(optional(" x "), "x");
});

test("currencies are the runtime's, named", () => {
  assert.ok(currencies().some((c) => c.code === "USD"));
  assert.equal(currencyLabel("EUR"), "EUR, Euro");
  assert.equal(currencyLabel("ZZZ"), "ZZZ");
});
