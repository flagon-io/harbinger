import assert from "node:assert/strict";
import { test } from "node:test";

import { changelog, formatChangelogDate } from "./changelog.ts";

test("every entry has a real date, a title, a summary and something in it", () => {
  assert.ok(changelog.length > 0);
  for (const entry of changelog) {
    assert.match(entry.date, /^\d{4}-\d{2}-\d{2}$/, entry.date);
    assert.equal(new Date(`${entry.date}T00:00:00Z`).toISOString().slice(0, 10), entry.date, `${entry.date} is a day`);
    assert.ok(entry.title.trim(), `${entry.date} has a title`);
    assert.ok(entry.summary.trim(), `${entry.date} has a summary`);
    assert.ok(entry.items.length > 0, `${entry.date} lists what arrived`);
  }
});

test("entries are newest first, one a day, so each date is a unique anchor", () => {
  const dates = changelog.map((entry) => entry.date);
  assert.deepEqual(dates, [...dates].sort().reverse());
  assert.equal(new Set(dates).size, dates.length);
});

test("a date reads the same wherever it's rendered", () => {
  assert.equal(formatChangelogDate("2026-12-08"), "December 8, 2026");
  assert.equal(formatChangelogDate("2027-01-01"), "January 1, 2027");
});
