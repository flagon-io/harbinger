import assert from "node:assert/strict";
import { test } from "node:test";

import { accountOf, displayName, initials, isSignUp } from "./account.ts";

test("an avatar shows the first and last names' first letters, or the email's first", () => {
  assert.equal(initials("Casey Morgan", "casey@example.com"), "CM");
  assert.equal(initials("Ana María de la Cruz", "ana@example.com"), "AC");
  assert.equal(initials("sam", "sam@example.com"), "S");
  assert.equal(initials("  Riley   Chen ", "riley@example.com"), "RC");
  assert.equal(initials(null, "jordan@example.com"), "J");
  assert.equal(initials("   ", "jordan@example.com"), "J");
  // A letter outside the basic plane is one letter, never half of one.
  assert.equal(initials("𝒜da Lovelace", "ada@example.com"), "𝒜L");
});

test("someone is called by their name, or their email without one", () => {
  assert.equal(displayName("Casey Morgan", "casey@example.com"), "Casey Morgan");
  assert.equal(displayName(null, "casey@example.com"), "casey@example.com");
  assert.equal(displayName(" ", "casey@example.com"), "casey@example.com");
});

test("someone's picture is the API's URL as it is, and anything but http(s) is none", () => {
  const user = { id: "019b0a4e-0000-7000-8000-000000000001", name: "Casey", email: "casey@example.com" };
  const url = "https://harbingerusercontent.com/avatars/019b0a4e.webp?v=2";
  assert.deepEqual(accountOf({ ...user, avatar_url: url }), { ...user, avatar_url: url });
  assert.equal(accountOf({ ...user, avatar_url: null }).avatar_url, null);
  assert.equal(accountOf(user).avatar_url, null);
  assert.equal(accountOf({ ...user, avatar_url: "javascript:alert(1)" }).avatar_url, null);
});

test("a sign-in from the sign-up form is a sign-up only for an account made within the hour", () => {
  const now = Date.parse("2026-12-09T12:00:00Z");
  assert.equal(isSignUp(true, "2026-12-09T11:55:00Z", now), true);
  assert.equal(isSignUp(true, "2026-12-01T11:55:00Z", now), false);
  assert.equal(isSignUp(false, "2026-12-09T11:55:00Z", now), false);
  assert.equal(isSignUp(true, "not a time", now), false);
});
