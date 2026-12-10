import assert from "node:assert/strict";
import { test } from "node:test";

import { isAnyTypeId, isTypeId, newTypeId, typeIdFromUuid } from "./typeid.ts";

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

test("a UUID is spelled as the API spells it", () => {
  assert.equal(typeIdFromUuid("user", "019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"), `user_${suffix}`);
  assert.equal(typeIdFromUuid("visit", "00000000-0000-0000-0000-000000000000"), "visit_00000000000000000000000000");
  assert.equal(typeIdFromUuid("visit", "ffffffff-ffff-ffff-ffff-ffffffffffff"), "visit_7zzzzzzzzzzzzzzzzzzzzzzzzz");
  assert.throws(() => typeIdFromUuid("visit", "nope"));
});

test("a new ID is a UUIDv7 of its type, its time first, so later ones sort after", () => {
  const id = newTypeId("agreement", 1_765_000_000_000);
  assert.ok(isTypeId("agreement", id), id);
  assert.ok(isTypeId("visitevent", newTypeId("visitevent")));
  assert.notEqual(newTypeId("agreement"), newTypeId("agreement"));
  assert.ok(newTypeId("agreement", 1_765_000_000_000) < newTypeId("agreement", 1_765_000_001_000));
  // The version nibble is 7: the 13th hex digit of the UUID, bits 48 to 51.
  const alphabet = "0123456789abcdefghjkmnpqrstvwxyz";
  const n = [...id.slice("agreement_".length)].reduce(
    (acc, c) => acc * BigInt(32) + BigInt(alphabet.indexOf(c)),
    BigInt(0),
  );
  assert.equal((n >> BigInt(76)) & BigInt(15), BigInt(7));
});
