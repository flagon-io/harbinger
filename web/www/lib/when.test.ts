import assert from "node:assert/strict";
import { test } from "node:test";

import { DAY, cursorOf, listPath, sentence, within } from "./when.ts";

const now = Date.parse("2026-12-08T12:00:00Z");
const ago = (ms: number) => new Date(now - ms).toISOString();

test("how long ago is said in coarse steps", () => {
  assert.equal(within(ago(0), now), "within the last hour");
  assert.equal(within(ago(59 * 60_000), now), "within the last hour");
  assert.equal(within(ago(2 * 3_600_000), now), "within the last day");
  assert.equal(within(ago(3 * DAY), now), "within the last week");
  assert.equal(within(ago(7 * DAY), now), "within the last month");
  assert.equal(within(ago(45 * DAY), now), "within the last 3 months");
  assert.equal(within(ago(100 * DAY), now), "within the last 6 months");
  assert.equal(within(ago(200 * DAY), now), "within the last year");
  assert.equal(within(ago(400 * DAY), now), "more than a year ago");
});

test("words on a line of their own begin as a sentence", () => {
  assert.equal(sentence("within the last week"), "Within the last week");
  assert.equal(sentence(""), "");
});

test("a moment a little ahead (clocks differ) is within the last hour", () => {
  assert.equal(within(new Date(now + 30_000).toISOString(), now), "within the last hour");
});

test("a next page's cursor is read from its URL, wherever the API is", () => {
  assert.equal(cursorOf("https://api.useharbinger.dev/sessions?cursor=eyJrIjoxfQ&limit=25"), "eyJrIjoxfQ");
  assert.equal(cursorOf("/personal-access-tokens?cursor=abc"), "abc");
  assert.equal(cursorOf("https://api.useharbinger.dev/sessions?limit=25"), undefined);
  assert.equal(cursorOf(undefined), undefined);
  assert.equal(cursorOf(""), undefined);
});

test("a list's path carries a cursor only when there is one, escaped", () => {
  assert.equal(listPath("/sessions", undefined), "/sessions");
  assert.equal(listPath("/sessions", ""), "/sessions");
  assert.equal(listPath("/sessions", ["a", "b"]), "/sessions");
  assert.equal(listPath("/sessions", "a+b/c="), "/sessions?cursor=a%2Bb%2Fc%3D");
});
