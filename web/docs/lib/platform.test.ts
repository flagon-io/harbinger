import assert from "node:assert/strict";
import { test } from "node:test";

import { isApple } from "./platform.ts";

test("Apple's platforms are told apart, by either name the browser may give", () => {
  assert.ok(isApple("macOS"));
  assert.ok(isApple("MacIntel"));
  assert.ok(isApple("iPhone"));
  assert.ok(!isApple("Windows"));
  assert.ok(!isApple("Linux x86_64"));
  assert.ok(!isApple(""));
});
