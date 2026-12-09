import assert from "node:assert/strict";
import { test } from "node:test";

import {
  PASSWORD_MAX_LENGTH,
  PASSWORD_MIN_LENGTH,
  PASSWORD_RULE,
  PASSWORD_SHORT_MIN_LENGTH,
  passwordHint,
  passwordHintText,
  passwordLength,
} from "./password.ts";

const ok = (password: string) => passwordHint(password).ok;

test("the rule is the API's: 15 characters, or 8 with a number and a lowercase letter, at most 1,024", () => {
  assert.equal(PASSWORD_MIN_LENGTH, 15);
  assert.equal(PASSWORD_SHORT_MIN_LENGTH, 8);
  assert.equal(PASSWORD_MAX_LENGTH, 1024);
  assert.equal(PASSWORD_RULE, "At least 15 characters, or 8 with a number and a lowercase letter.");
});

test("length counts code points, as the API does, so an emoji is one character", () => {
  assert.equal(passwordLength(""), 0);
  assert.equal(passwordLength("plum kettle"), 11);
  assert.equal(passwordLength("🔑🔑🔑"), 3);
  assert.equal(passwordLength("café"), 4);
});

test("15 plain letters, or 15 of anything, spaces included, keep to the rule", () => {
  assert.equal(ok("plumkettleorbit"), true);
  assert.equal(ok("PLUM KETTLE ORB"), true);
});

test("8 with a number and a lowercase letter keep to it", () => {
  assert.equal(ok("kettle42"), true);
  assert.equal(ok("KETTLE4é"), true, "a lowercase letter beyond ASCII");
  assert.equal(ok("kettle٤٢"), true, "numbers beyond ASCII");
});

test("8 without a number, or without a lowercase letter, don't", () => {
  assert.equal(ok("kettleab"), false);
  assert.equal(ok("KETTLE42"), false);
});

test("14 plain letters, and 7 with both, don't", () => {
  assert.equal(ok("plumkettleorbi"), false);
  assert.equal(ok("kettl42"), false);
});

test("14 emoji are 14 characters, short of the rule, though JavaScript counts 28", () => {
  assert.equal(ok("🔑".repeat(14)), false);
  assert.equal(ok("🔑".repeat(15)), true);
  assert.equal(ok("🔑🔑🔑🔑a1"), false, "6 characters, though JavaScript counts 10");
});

test("the hint is the rule, met or not", () => {
  assert.deepEqual(passwordHint(""), { length: 0, ok: false, tooLong: false });
  assert.equal(passwordHintText(passwordHint("")), PASSWORD_RULE);
  assert.equal(passwordHintText(passwordHint("kettle42")), PASSWORD_RULE);
});

test("past 1,024 characters is too long", () => {
  assert.equal(ok("a".repeat(1024)), true);
  const hint = passwordHint("a".repeat(1025));
  assert.equal(hint.ok, false);
  assert.equal(hint.tooLong, true);
  assert.equal(passwordHintText(hint), "At most 1,024 characters.");
});
