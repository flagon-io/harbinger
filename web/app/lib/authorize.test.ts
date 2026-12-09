import assert from "node:assert/strict";
import { test } from "node:test";

import { authorizeParams, authorizePath, navigable } from "./authorize.ts";
import { safeReturnTo } from "./return-to.ts";

const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";

test("an authorization request's parameters are read as the client sent them", () => {
  assert.deepEqual(
    authorizeParams({
      response_type: "code",
      client_id: "harbinger-local",
      redirect_uri: "http://127.0.0.1:53682/callback",
      scope: "user:read workspaces:read",
      state: "af0ifjsldkj",
      code_challenge: challenge,
      code_challenge_method: "S256",
      resource: "http://localhost:8080/mcp",
      unknown: "ignored",
    }),
    {
      ok: true,
      params: {
        response_type: "code",
        client_id: "harbinger-local",
        redirect_uri: "http://127.0.0.1:53682/callback",
        scope: "user:read workspaces:read",
        state: "af0ifjsldkj",
        code_challenge: challenge,
        code_challenge_method: "S256",
        resource: ["http://localhost:8080/mcp"],
      },
    },
  );
  // What's left out stays out, for the API to judge: it tells the client, by redirect.
  assert.deepEqual(authorizeParams({ client_id: "c", redirect_uri: "http://127.0.0.1/callback" }), {
    ok: true,
    params: { client_id: "c", redirect_uri: "http://127.0.0.1/callback" },
  });
  // An empty state is the client's, and goes back to it as it is.
  const empty = authorizeParams({ client_id: "c", redirect_uri: "r", state: "" });
  assert.ok(empty.ok && empty.params.state === "");
  // Several resources go to the API, which refuses them to the client.
  const two = authorizeParams({ client_id: "c", redirect_uri: "r", resource: ["a", "b"] });
  assert.ok(two.ok && two.params.resource?.length === 2);
});

test("a request that can't be read is a problem to show, never anything sent", () => {
  const problem = (search: Record<string, string | string[] | undefined>) => {
    const res = authorizeParams(search);
    assert.equal(res.ok, false, JSON.stringify(search));
    return res.ok ? "" : res.problem;
  };
  assert.match(problem({ redirect_uri: "http://127.0.0.1/callback" }), /client_id/);
  assert.match(problem({ client_id: "", redirect_uri: "http://127.0.0.1/callback" }), /client_id/);
  assert.match(problem({ client_id: "c" }), /redirect_uri/);
  assert.match(problem({ client_id: ["a", "b"], redirect_uri: "r" }), /client_id more than once/);
  assert.match(problem({ client_id: "c", redirect_uri: ["r", "s"] }), /redirect_uri more than once/);
  assert.match(problem({ client_id: "c", redirect_uri: "r", state: ["1", "2"] }), /state more than once/);
  assert.match(problem({ client_id: "c".repeat(2049), redirect_uri: "r" }), /client_id is longer/);
  assert.match(problem({ client_id: "c", redirect_uri: "r", code_challenge: "x".repeat(129) }), /code_challenge/);
  assert.match(problem({ client_id: "c", redirect_uri: "r", resource: ["a", "b", "c", "d", "e"] }), /resources/);
});

test("the page's own address keeps every parameter, and is a path sign-in will come back to", () => {
  const path = authorizePath({
    response_type: "code",
    client_id: "https://agent.example.com/oauth/client.json",
    redirect_uri: "http://127.0.0.1:53682/callback",
    state: "a b&c",
    resource: ["x", "y"],
  });
  assert.equal(
    path,
    "/oauth/authorize?response_type=code&client_id=https%3A%2F%2Fagent.example.com%2Foauth%2Fclient.json" +
      "&redirect_uri=http%3A%2F%2F127.0.0.1%3A53682%2Fcallback&state=a+b%26c&resource=x&resource=y",
  );
  assert.equal(safeReturnTo(path), path);
  assert.equal(authorizePath({}), "/oauth/authorize");
});

test("only an http or https answer is navigated to", () => {
  assert.ok(navigable("http://127.0.0.1:53682/callback?code=hbc_x&state=s"));
  assert.ok(navigable("https://agent.example.com/cb"));
  assert.ok(!navigable("javascript:alert(1)"));
  assert.ok(!navigable("data:text/html,hi"));
  assert.ok(!navigable("/relative"));
});
