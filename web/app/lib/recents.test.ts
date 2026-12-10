import assert from "node:assert/strict";
import { test } from "node:test";

import {
  addRecent,
  forgetRecents,
  MAX_RECENTS,
  parseRecents,
  RECENTS_PREFIX,
  recentPathFor,
  recentsKey,
} from "./recents.ts";

test("recents are kept per person and per workspace, never shared between them", () => {
  const mine = recentsKey("user_1", "ws_a");
  assert.equal(mine, `${RECENTS_PREFIX}user_1:ws_a`);
  assert.notEqual(mine, recentsKey("user_2", "ws_a"), "another person's are their own");
  assert.notEqual(mine, recentsKey("user_1", "ws_b"), "another workspace's are its own");
});

test("a page opened now goes first, once, and the list stays short", () => {
  assert.deepEqual(addRecent(["teams", "members"], "members"), ["members", "teams"]);
  assert.deepEqual(addRecent([], "settings/webhooks"), ["settings/webhooks"]);
  let list: string[] = [];
  for (let i = 0; i < 40; i++) list = addRecent(list, `page-${i}`);
  assert.equal(list.length, MAX_RECENTS * 2);
  assert.equal(list[0], "page-39");
});

test("what's read back is paths, each once, or nothing", () => {
  assert.deepEqual(parseRecents(JSON.stringify(["teams", "teams", "members"])), ["teams", "members"]);
  assert.deepEqual(parseRecents(null), []);
  assert.deepEqual(parseRecents("not json"), []);
  assert.deepEqual(parseRecents(JSON.stringify({ teams: 1 })), []);
  assert.deepEqual(parseRecents(JSON.stringify(["/elsewhere", 4, "teams", "x".repeat(300)])), ["teams"]);
});

const pages = [
  { path: "" },
  { path: "members" },
  { path: "members/invitations" },
  { path: "teams" },
  { path: "settings/webhooks" },
];

test("a page is noted as the palette's page it is, or is under; the overview and anywhere else aren't", () => {
  assert.equal(recentPathFor(pages, "acme", "/acme/teams"), "teams");
  assert.equal(recentPathFor(pages, "acme", "/acme/teams/design"), "teams");
  assert.equal(recentPathFor(pages, "acme", "/acme/members/invitations"), "members/invitations");
  assert.equal(recentPathFor(pages, "acme", "/acme/settings/webhooks/wh_1/"), "settings/webhooks");
  assert.equal(recentPathFor(pages, "acme", "/acme"), null, "the overview is where everyone starts");
  assert.equal(recentPathFor(pages, "acme", "/acme/teamsters"), null, "whole segments only");
  assert.equal(recentPathFor(pages, "acme", "/other/teams"), null, "another workspace's");
  assert.equal(recentPathFor(pages, "acme", "/settings/profile"), null, "a person's own settings");
});

test("signing out forgets everyone's recents, and nothing else", () => {
  const kept = new Map<string, string>([
    [recentsKey("user_1", "ws_a"), "[]"],
    [recentsKey("user_2", "ws_b"), "[]"],
    ["theme", "dark"],
  ]);
  const storage = {
    get length() {
      return kept.size;
    },
    key: (i: number) => [...kept.keys()][i] ?? null,
    removeItem: (k: string) => void kept.delete(k),
  };
  forgetRecents(storage);
  assert.deepEqual([...kept.keys()], ["theme"]);
});
