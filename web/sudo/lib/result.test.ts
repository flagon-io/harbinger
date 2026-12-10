import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";

import { failure } from "./action-result.ts";
import { nextCursor, settle, signedOut } from "./result.ts";

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } });

test("a 401 asking for the key again isn't being signed out: the action asks for it again", async () => {
  const again = await settle(async () =>
    json(
      401,
      { message: "Confirm it with your key." },
      { "WWW-Authenticate": 'Bearer error="insufficient_user_authentication"' },
    ),
  );
  assert.equal(again.ok, false);
  assert.equal(!again.ok && again.confirm, true);
  assert.equal(signedOut(again), false);
  assert.equal(failure(again as typeof again & { ok: false }).confirm, true);

  const out = await settle(async () => json(401, { message: "Sign in." }, { "WWW-Authenticate": "Bearer" }));
  assert.equal(signedOut(out), true);
  assert.equal(failure(out as typeof out & { ok: false }).signedOut, true);
});

test("a list's next page is its cursor, from the Link header, never the URL handed in", async () => {
  assert.equal(
    nextCursor('<https://api.example.com/operator/operator-events?cursor=eyJr&limit=50>; rel="next"'),
    "eyJr",
  );
  assert.equal(nextCursor(null), undefined);
  const res = await settle(async () => json(200, [], { Link: '</operator/people/x/sessions?cursor=abc>; rel="next"' }));
  assert.deepEqual(res, { ok: true, status: 200, data: [], next: "abc" });
});

test("no answer, or one that isn't the API's error shape, is still an answer", async () => {
  const down = await settle(async () => {
    throw new TypeError("fetch failed");
  });
  assert.deepEqual(down.ok ? null : down.status, 0);
  const odd = await settle(async () => new Response("<html>", { status: 502 }));
  assert.equal(odd.ok ? "" : odd.error.message, "Something went wrong on our side. Try again in a moment.");
  const none = await settle(async () => new Response(null, { status: 204 }));
  assert.equal(none.ok, true);
});

test("a field's errors are shown by its name in the form, as the API names it in the body", async () => {
  const res = await settle(async () =>
    json(422, { message: "The given data was invalid.", errors: { "body.reason": ["is required"] } }),
  );
  assert.deepEqual(failure(res as typeof res & { ok: false }).errors, { reason: "is required" });
});

test("every call to the API carries the gate's assertion and the operator's address, and waits for the request", () => {
  const source = readFileSync(new URL("./api.ts", import.meta.url), "utf8");
  const call = source.slice(source.indexOf("export async function apiAs<"));
  const waits = call.indexOf("await connection();");
  assert.ok(waits > 0 && waits < call.indexOf("fetch("), "it waits for the request before it calls");
  assert.match(call, /forwardedClient\(incoming, clientSource\(process\.env\), internalToken\(process\.env\)\)/);
  assert.match(call, /headers\[assertionHeader\] = assertion/);
});
