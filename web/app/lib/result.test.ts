import assert from "node:assert/strict";
import { test } from "node:test";

import {
  ApiUnavailableError,
  UNREACHABLE,
  knownSignedIn,
  nextPage,
  only,
  settle,
  signedInUser,
  signedOut as isSignedOut,
  stepUpChallenge,
} from "./result.ts";

const json = (body: unknown, status: number, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } });

test("an answer comes back as the API gave it", async () => {
  assert.deepEqual(await settle(async () => json({ id: "u1" }, 200)), { ok: true, status: 200, data: { id: "u1" } });
});

test("a list's next page and its count come back beside it", async () => {
  const res = await settle(async () =>
    json([], 200, { Link: '</workspaces/w/notes?query_id=q&cursor=c>; rel="next"', "Total-Count": "10000+" }),
  );
  assert.deepEqual(res, {
    ok: true,
    status: 200,
    data: [],
    next: "/workspaces/w/notes?query_id=q&cursor=c",
    total: "10000+",
  });
});

test("an error keeps the API's message and fields, and its request ID", async () => {
  const body = { message: "The given data was invalid.", errors: { email: ["is required"] } };
  const res = await settle(async () => json(body, 422, { "Request-Id": "req-1" }));
  assert.deepEqual(res, { ok: false, status: 422, error: body, requestId: "req-1" });
});

test("an error that isn't the API's shape (a proxy's 502 page) still reads as a failure", async () => {
  const res = await settle(async () => new Response("<html>Bad gateway</html>", { status: 502 }));
  assert.equal(res.ok, false);
  assert.equal(res.status, 502);
  assert.ok(!res.ok && res.error.message.length > 0);
  assert.ok(!res.ok && res.requestId === undefined);
});

test("an API that can't be reached is a result, not a throw", async () => {
  const res = await settle(async () => {
    throw new TypeError("fetch failed");
  });
  assert.equal(res.ok, false);
  assert.equal(res.status, UNREACHABLE);
});

test("an API that doesn't answer in time is a result, not a throw", async () => {
  const res = await settle(async () => {
    throw new DOMException("The operation timed out.", "TimeoutError"); // what AbortSignal.timeout rejects with
  });
  assert.equal(res.ok, false);
  assert.equal(res.status, UNREACHABLE);
});

test("only a 401 means no one's signed in", () => {
  assert.deepEqual(signedInUser({ ok: true, status: 200, data: { id: "u1" } }), { id: "u1" });
  assert.equal(signedInUser({ ok: false, status: 401, error: { message: "Sign in to continue." } }), null);
});

test("any other failure is the API's, never a sign-out", () => {
  for (const status of [UNREACHABLE, 500, 502, 503, 429]) {
    assert.throws(
      () => signedInUser({ ok: false, status, error: { message: "m" }, requestId: "req-2" }),
      (err: unknown) => err instanceof ApiUnavailableError && err.status === status && err.requestId === "req-2",
    );
  }
});

test("a sign-in page sends home only someone the API says is signed in", async () => {
  assert.equal(await knownSignedIn(async () => ({ id: "u1" })), true);
  assert.equal(await knownSignedIn(async () => null), false);
});

test("with the API down, a sign-in page shows its form rather than an error", async () => {
  const down = async () => {
    throw new ApiUnavailableError("/users/me", UNREACHABLE);
  };
  assert.equal(await knownSignedIn(down), false);
});

test("a sign-in page passes on any other throw", async () => {
  await assert.rejects(
    knownSignedIn(async () => {
      throw new Error("a bug");
    }),
    /a bug/,
  );
});

test("only: the list's one match, as an answer of its own", () => {
  const list = { ok: true as const, status: 200, data: [{ slug: "acme" }, { slug: "globex" }] };
  assert.deepEqual(
    only(list, (w) => w.slug === "globex"),
    { ok: true, status: 200, data: { slug: "globex" } },
  );
});

test("only: no match is 404, as a missing item fetched by itself would be", () => {
  const none = only({ ok: true, status: 200, data: [{ slug: "acme" }] }, (w) => w.slug === "acme,globex");
  assert.equal(none.ok, false);
  assert.equal(none.status, 404);
  assert.equal(only({ ok: true, status: 200, data: [] as { slug: string }[] }, () => true).status, 404);
});

test("only: a list that failed fails as it did, never as a 404", () => {
  const down = { ok: false as const, status: UNREACHABLE, error: { message: "down" } };
  assert.deepEqual(
    only(down, () => true),
    down,
  );
  const signedOut = { ok: false as const, status: 401, error: { message: "Sign in to continue." }, requestId: "r" };
  assert.deepEqual(
    only(signedOut, () => true),
    signedOut,
  );
});

test("a list's next page is read from its Link header, and the last page has none", async () => {
  const url = "http://api.internal/workspaces?cursor=eyJrIjoxfQ&limit=100";
  assert.equal(nextPage(`<${url}>; rel="next"`), url);
  assert.equal(nextPage(`<http://a/1>; rel="prev", <${url}>; rel=next`), url);
  assert.equal(nextPage(`<http://a/1>; rel="prev"`), undefined);
  assert.equal(nextPage(`<http://a/1>; rel="nextish"`), undefined);
  assert.equal(nextPage(""), undefined);
  assert.equal(nextPage(null), undefined);

  const page = await settle(async () => json([{ id: "w1" }], 200, { Link: `<${url}>; rel="next"` }));
  assert.deepEqual(page, { ok: true, status: 200, data: [{ id: "w1" }], next: url });
  const last = await settle(async () => json([{ id: "w1" }], 200));
  assert.equal("next" in last, false);
});

const stepUp =
  'Bearer realm="harbinger", error="insufficient_user_authentication", error_description="Sign in again to continue.", max_age=600';

test("a 401 asking for a recent sign-in is told apart from being signed out", async () => {
  const body = { message: "Confirm it's you to continue." };
  const res = await settle(async () => json(body, 401, { "WWW-Authenticate": stepUp, "Request-Id": "req-3" }));
  assert.deepEqual(res, { ok: false, status: 401, error: body, requestId: "req-3", stepUp: true });
  assert.equal(isSignedOut(res), false);
});

test("any other 401 is being signed out", async () => {
  const res = await settle(async () =>
    json({ message: "Sign in to continue." }, 401, { "WWW-Authenticate": 'Bearer realm="harbinger"' }),
  );
  assert.ok(!res.ok && res.stepUp === undefined);
  assert.equal(isSignedOut(res), true);
  assert.equal(isSignedOut({ ok: true, status: 200, data: {} }), false);
  assert.equal(isSignedOut({ ok: false, status: 403, error: { message: "m" } }), false);
});

test("the step-up challenge is read from WWW-Authenticate, and nothing else passes for it", () => {
  assert.equal(stepUpChallenge(stepUp), true);
  assert.equal(stepUpChallenge("Bearer error=insufficient_user_authentication, max_age=600"), true);
  assert.equal(stepUpChallenge('Bearer realm="harbinger"'), false);
  assert.equal(stepUpChallenge('Bearer error="insufficient_scope", scope="user:read"'), false);
  assert.equal(stepUpChallenge('Bearer error="insufficient_user_authentication_x"'), false);
  assert.equal(stepUpChallenge(null), false);
});

test("someone asked to confirm it's them is still signed in, never sent to sign in", () => {
  assert.throws(
    () => signedInUser({ ok: false, status: 401, error: { message: "m" }, stepUp: true }),
    ApiUnavailableError,
  );
});
