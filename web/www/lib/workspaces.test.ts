import assert from "node:assert/strict";
import { test } from "node:test";

import type { Result } from "./result.ts";
import { roleLabel, workspaceFromList } from "./workspaces.ts";

type W = { slug: string; name: string };
const acme: W = { slug: "acme", name: "Acme" };
const globex: W = { slug: "globex", name: "Globex" };
const list = (data: W[], next?: string): Result<W[]> =>
  next ? { ok: true, status: 200, data, next } : { ok: true, status: 200, data };

test("a workspace in your list is found there, with no call of its own", () => {
  assert.deepEqual(workspaceFromList(list([acme, globex]), "globex"), { ok: true, status: 200, data: globex });
});

test("a slug that isn't in a whole list is 404: someone else's and none at all alike", () => {
  assert.deepEqual(workspaceFromList(list([acme]), "initech"), {
    ok: false,
    status: 404,
    error: { message: "There's nothing here." },
  });
  assert.equal(workspaceFromList(list([]), "acme")?.status, 404);
});

test("a slug that isn't on the first of several pages is asked for by itself", () => {
  assert.equal(workspaceFromList(list([acme], "http://api/workspaces?cursor=x"), "initech"), null);
  // Found on the first page, it's found, however many pages follow.
  assert.equal(workspaceFromList(list([acme], "http://api/workspaces?cursor=x"), "acme")?.ok, true);
});

test("the list's failure is the answer: signed out stays 401, an outage stays an outage", () => {
  const refused: Result<W[]> = { ok: false, status: 401, error: { message: "Sign in." } };
  assert.equal(workspaceFromList(refused, "acme"), refused);
  const down: Result<W[]> = { ok: false, status: 0, error: { message: "Down." } };
  assert.equal(workspaceFromList(down, "acme"), down);
});

test("a role reads as a word, and one www does not know yet as the API wrote it", () => {
  assert.equal(roleLabel("owner"), "Owner");
  assert.equal(roleLabel("admin"), "Admin");
  assert.equal(roleLabel("member"), "Member");
  assert.equal(roleLabel("billing"), "billing");
  assert.equal(roleLabel("constructor"), "constructor");
});
