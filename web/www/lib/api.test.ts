import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

// api.ts needs Next.js to run, so it's read rather than imported: what's checked is the order of its statements.
// With Cache Components, a page is prerendered until something waits for the request; a call to the API that reads
// the clock (its log line's time) or makes a fetch before then stops the build, and next dev, with a blocking route.
const source = readFileSync(new URL("./api.ts", import.meta.url), "utf8");

// The body of the function declared by the line matching head, up to the first line that closes it.
function body(head: RegExp): string {
  const start = source.search(head);
  assert.notEqual(start, -1, `${head} is in api.ts`);
  const end = source.indexOf("\n}", start);
  return source.slice(start, end);
}

// The statements of a body that run before the first await connection(), with the declaration's own line dropped.
function before(text: string): string {
  const at = text.indexOf("await connection();");
  assert.notEqual(at, -1, "it waits for the request (await connection())");
  return text.slice(text.indexOf("{\n") + 2, at);
}

test("every call to the API waits for the request before it reads headers, the clock or the network", () => {
  const first = before(body(/export async function apiAs</));
  assert.doesNotMatch(first, /await|fetch\(|Date|performance|log\(/);
});

test("the request's time is read only once the request has come", () => {
  const first = before(body(/export const requestTime = /));
  assert.doesNotMatch(first, /Date/);
});

test("api() goes through apiAs, so it waits too", () => {
  assert.match(body(/export async function api</), /return apiAs</);
});
