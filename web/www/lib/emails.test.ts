import assert from "node:assert/strict";
import { test } from "node:test";

import { emailDescription, emailState } from "./emails.ts";

test("an address is the primary, another way in, or waiting for its code", () => {
  const at = "2026-12-08T09:30:00Z";
  assert.equal(emailState({ is_primary: true, verified_at: at }), "primary");
  assert.equal(emailState({ is_primary: false, verified_at: at }), "verified");
  assert.equal(emailState({ is_primary: false, verified_at: null }), "unverified");
  // Never the case, but an unverified address is never treated as the primary.
  assert.equal(emailState({ is_primary: true, verified_at: null }), "unverified");
});

test("each state says what the address does now", () => {
  assert.match(emailDescription("primary"), /mail goes here/);
  assert.match(emailDescription("verified"), /signs you in/i);
  assert.match(emailDescription("unverified"), /neither signs you in nor gets your mail/);
});
