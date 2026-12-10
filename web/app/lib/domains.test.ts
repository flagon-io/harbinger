import assert from "node:assert/strict";
import { test } from "node:test";

import { hostWithinDomain, isVerified, normalDomain, unverifiedFrom } from "./domains.ts";

test("a domain is written as the API keeps it", () => {
  assert.equal(normalDomain("  Example.COM. "), "example.com");
  assert.equal(normalDomain("example.com"), "example.com");
});

test("a record's name within its domain's zone", () => {
  assert.equal(hostWithinDomain("_harbinger-challenge.example.com", "example.com"), "_harbinger-challenge");
  // Never part of a longer name that merely ends the same way.
  assert.equal(
    hostWithinDomain("_harbinger-challenge.notexample.com", "example.com"),
    "_harbinger-challenge.notexample.com",
  );
});

test("a domain is verified once its record was found", () => {
  assert.equal(isVerified({ verified_at: null }), false);
  assert.equal(isVerified({ verified_at: "2026-12-08T09:30:00Z" }), true);
});

test("a domain whose record is gone stops being verified 72 hours on", () => {
  assert.equal(unverifiedFrom("2026-12-08T09:30:00Z"), "2026-12-11T09:30:00.000Z");
});
