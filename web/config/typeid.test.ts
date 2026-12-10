import assert from "node:assert/strict";
import { test } from "node:test";

import { isAnyTypeId, isTypeId } from "./typeid.ts";

// The example every type's docs use (typeid.Example): 019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b.
const suffix = "01kc54x3swfmn9p7jcbnq7z2mv";

test("an ID of the type asked for is one", () => {
  assert.ok(isTypeId("invite", `invite_${suffix}`));
  assert.ok(isTypeId("workspace", "workspace_7zzzzzzzzzzzzzzzzzzzzzzzzz"));
  assert.ok(isTypeId("user", "user_00000000000000000000000000"));
  assert.ok(isTypeId("scimtoken", `scimtoken_${suffix}`));
});

test("anything else isn't: another type, a bare UUID, another case, a malformed suffix, a path", () => {
  for (const id of [
    `user_${suffix}`,
    `invites_${suffix}`,
    suffix,
    "019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b",
    `INVITE_${suffix}`,
    `invite_${suffix.toUpperCase()}`,
    "invite_8zzzzzzzzzzzzzzzzzzzzzzzzz", // past 128 bits
    "invite_0123456789abcdefghjkmnpqri", // i isn't in the alphabet
    `invite_${suffix}0`,
    `invite_${suffix.slice(1)}`,
    `invite_${suffix}/../x`,
    "",
  ]) {
    assert.equal(isTypeId("invite", id), false, id);
  }
});

test("any type's ID is an ID; a slug, a UUID or a word isn't", () => {
  for (const id of [`user_${suffix}`, `installreq_${suffix}`, `pre_fix_${suffix}`]) {
    assert.ok(isAnyTypeId(id), id);
  }
  for (const s of [
    "northwind-supply",
    "019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b",
    "members",
    `_${suffix}`,
    `x__${suffix}`,
  ]) {
    assert.equal(isAnyTypeId(s), false, s);
  }
});
