import assert from "node:assert/strict";
import { test } from "node:test";

import {
  PASSWORD_MAX_LENGTH,
  PASSWORD_MIN_LENGTH,
  passwordHint,
  passwordHintText,
  passwordLength,
} from "./password.ts";

test("the rule is the API's: 15 to 1,024 characters", () => {
  assert.equal(PASSWORD_MIN_LENGTH, 15);
  assert.equal(PASSWORD_MAX_LENGTH, 1024);
});

test("length counts code points, as the API does, so an emoji is one character", () => {
  assert.equal(passwordLength(""), 0);
  assert.equal(passwordLength("plum kettle"), 11);
  assert.equal(passwordLength("🔑🔑🔑"), 3);
  assert.equal(passwordLength("café"), 4);
});

test("an empty password asks for the minimum", () => {
  const hint = passwordHint("");
  assert.deepEqual(hint, { length: 0, ok: false, needed: 15, tooLong: false });
  assert.equal(passwordHintText(hint), "At least 15 characters");
});

test("a short one says how many more it needs", () => {
  assert.equal(passwordHintText(passwordHint("plum kettle")), "4 more characters");
  assert.equal(passwordHintText(passwordHint("plum kettle or")), "1 more character");
});

test("14 emoji are 14 characters, short of the rule, though JavaScript counts 28", () => {
  const hint = passwordHint("🔑".repeat(14));
  assert.equal(hint.ok, false);
  assert.equal(hint.needed, 1);
});

test("15 characters, spaces included, is enough", () => {
  const hint = passwordHint("plum kettle orb");
  assert.deepEqual(hint, { length: 15, ok: true, needed: 0, tooLong: false });
  assert.equal(passwordHintText(hint), "Long enough");
});

test("past 1,024 characters is too long", () => {
  assert.equal(passwordHint("a".repeat(1024)).ok, true);
  const hint = passwordHint("a".repeat(1025));
  assert.equal(hint.ok, false);
  assert.equal(hint.tooLong, true);
  assert.equal(passwordHintText(hint), "At most 1,024 characters");
});
