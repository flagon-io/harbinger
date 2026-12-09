import assert from "node:assert/strict";
import { test } from "node:test";

import type { SearchHit } from "./search.ts";
import { addRecent, parseRecent, recentMax } from "./search-recent.ts";

const hit = (n: number, extra: Partial<SearchHit> = {}): SearchHit => ({
  id: `/page-${n}`,
  kind: "page",
  title: `Page ${n}`,
  url: `/page-${n}`,
  breadcrumbs: ["Engineering"],
  snippet: "not kept",
  ...extra,
});

test("the newest visit comes first, once, and the list keeps its length", () => {
  let list = addRecent([], hit(1));
  list = addRecent(list, hit(2));
  list = addRecent(list, hit(1));
  assert.deepEqual(
    list.map((r) => r.url),
    ["/page-1", "/page-2"],
  );
  assert.equal("snippet" in list[0], false);
  for (let n = 3; n < 10; n++) list = addRecent(list, hit(n));
  assert.equal(list.length, recentMax);
  assert.equal(addRecent([], hit(1, { kind: "operation", method: "get" }))[0].method, "get");
});

test("what's stored is read back only when it's well formed, and on this site", () => {
  const good = addRecent([], hit(1));
  assert.deepEqual(parseRecent(JSON.stringify(good)), good);
  assert.deepEqual(parseRecent(null), []);
  assert.deepEqual(parseRecent("not json"), []);
  assert.deepEqual(parseRecent('{"url":"/a"}'), []);
  const bad = [
    { ...good[0], url: "https://elsewhere.example/" },
    { ...good[0], url: "//elsewhere.example/" },
    { ...good[0], kind: "other" },
    { ...good[0], breadcrumbs: [1] },
    { ...good[0], title: undefined },
  ];
  assert.deepEqual(parseRecent(JSON.stringify([...bad, good[0]])), good);
});
