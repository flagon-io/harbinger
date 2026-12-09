import assert from "node:assert/strict";
import { test } from "node:test";

import { commitDay, commitUrl, personOf, profileUrl, sameAuthor } from "./credits.ts";
import type { Change } from "./git-history.ts";

const change = (author: string, login?: string): Change => ({
  sha: "a".repeat(40),
  date: "2026-12-08T17:57:31-07:00",
  author,
  subject: "feat: start",
  ...(login && { login }),
});

test("the last change is the writer's own by username where both have one, and by name where not", () => {
  assert.equal(sameAuthor(change("Ada", "ada"), change("Ada L.", "Ada")), true);
  assert.equal(sameAuthor(change("Ada", "ada"), change("Ada", "grace")), false);
  assert.equal(sameAuthor(change("Ada", "ada"), change("Ada")), true);
  assert.equal(sameAuthor(change("Ada"), change("Grace")), false);
});

test("a name links to its profile only when the username is known", () => {
  assert.deepEqual(personOf(change("Ada", "ada")), { name: "Ada", login: "ada" });
  assert.deepEqual(personOf(change("Ada")), { name: "Ada" });
  assert.equal(profileUrl({ name: "Ada", login: "ada" }), "https://github.com/ada");
  assert.equal(profileUrl({ name: "Ada" }), undefined);
});

test("a date links to its commit, and an older history without one reads without a link", () => {
  assert.equal(commitUrl(change("Ada")), `https://github.com/flagon-io/harbinger/commit/${"a".repeat(40)}`);
  assert.equal(commitUrl({ date: "2026-12-08", author: "Ada" }), undefined);
  assert.equal(commitUrl({ sha: "../../evil" }), undefined);
});

test("the day is the commit's own, whatever its time zone", () => {
  assert.equal(commitDay("2026-12-08T23:30:00-07:00"), "Dec 8, 2026");
  assert.equal(commitDay("2026-12-09T00:30:00+09:00"), "Dec 9, 2026");
});
