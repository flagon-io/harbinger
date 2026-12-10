import assert from "node:assert/strict";
import { test } from "node:test";

import { endsAtLatest, signInMethod } from "./sessions.ts";

test("how a session was started is said in words", () => {
  assert.equal(signInMethod("password"), "Password");
  assert.equal(signInMethod("email_code"), "Emailed code");
  assert.equal(signInMethod("sso"), "Single sign-on");
  assert.equal(signInMethod("recovery_code"), "Recovery code");
});

test("a session ends 90 days after its sign-in at the latest", () => {
  assert.equal(endsAtLatest("2026-12-08T09:30:00Z"), "2027-03-08T09:30:00.000Z");
});
