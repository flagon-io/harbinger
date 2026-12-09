import assert from "node:assert/strict";
import { test } from "node:test";

import { RETURN_TO_MAX_LENGTH, safeReturnTo, withReturnTo } from "./return-to.ts";

test("a path on the app is a return path, query and all", () => {
  assert.equal(safeReturnTo("/settings"), "/settings");
  assert.equal(
    safeReturnTo("/oauth/authorize?response_type=code&client_id=harbinger-local&state=a%20b"),
    "/oauth/authorize?response_type=code&client_id=harbinger-local&state=a%20b",
  );
  assert.equal(safeReturnTo("/northwind#members"), "/northwind#members");
  // Resolved before it's returned, so what's checked is what's followed.
  assert.equal(safeReturnTo("/a/../settings"), "/settings");
});

test("anywhere else is no return path", () => {
  for (const value of [
    undefined,
    null,
    42,
    ["/settings"],
    "",
    "settings",
    "https://elsewhere.example/",
    "http:/elsewhere.example",
    "javascript:alert(1)",
    "data:text/html,hi",
    "//elsewhere.example",
    "///elsewhere.example",
    "/\\elsewhere.example",
    "\\\\elsewhere.example",
    "/\t/elsewhere.example",
    "/\n/elsewhere.example",
    "/ /elsewhere.example",
    "/\u0000",
    "/ /elsewhere.example",
    // Dot segments that resolve to two slashes: another site, once the browser reads it.
    "/.//elsewhere.example",
    "/x/..//elsewhere.example",
    `/${"a".repeat(RETURN_TO_MAX_LENGTH)}`,
  ]) {
    assert.equal(safeReturnTo(value), null, JSON.stringify(value));
  }
});

test("sign-in's own pages are never returned to", () => {
  for (const value of ["/login", "/login?return_to=/settings", "/login/expired", "/signup", "/signup#x", "/./login"]) {
    assert.equal(safeReturnTo(value), null, value);
  }
  // A workspace whose slug only starts the same is a page like any other.
  assert.equal(safeReturnTo("/logins"), "/logins");
});

test("a return path rides in a page's query, encoded, and only when it's safe", () => {
  assert.equal(
    withReturnTo("/login", "/oauth/authorize?client_id=a&state=b"),
    "/login?return_to=%2Foauth%2Fauthorize%3Fclient_id%3Da%26state%3Db",
  );
  assert.equal(withReturnTo("/login?x=1", "/settings"), "/login?x=1&return_to=%2Fsettings");
  assert.equal(withReturnTo("/login", "https://elsewhere.example"), "/login");
  assert.equal(withReturnTo("/login", undefined), "/login");
});
