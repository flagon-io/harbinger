import assert from "node:assert/strict";
import { test } from "node:test";

import { apiCallFields, logsApiCalls, routeTemplate } from "./api-log.ts";

test("a path is logged as its route: no query string, each ID as {id}", () => {
  assert.equal(routeTemplate("/users/me"), "/users/me");
  assert.equal(routeTemplate("/workspaces?slug=acme&limit=100"), "/workspaces");
  assert.equal(
    routeTemplate("/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv/members?limit=10#top"),
    "/workspaces/{id}/members",
  );
  assert.equal(
    routeTemplate("/workspaces/workspace_01kc54x3swfmn9p7jcbnq7z2mv/webhooks/webhook_01kc54x3swfmn9p7jcbnq7z2mv"),
    "/workspaces/{id}/webhooks/{id}",
  );
  // A slug isn't an ID: only IDs are replaced, and the API never puts a slug in a path.
  assert.equal(routeTemplate("/sessions/current"), "/sessions/current");
});

test("calls are logged locally and on staging alone, never by default", () => {
  assert.equal(logsApiCalls({ APP_ENV: "local" }), true);
  assert.equal(logsApiCalls({ APP_ENV: "staging" }), true);
  assert.equal(logsApiCalls({ APP_ENV: "production" }), false);
  assert.equal(logsApiCalls({ APP_ENV: "test" }), false);
  assert.equal(logsApiCalls({}), false);
});

test("a call's fields: its route, status, duration and both request IDs, and nothing from the request itself", () => {
  const fields = apiCallFields({
    method: "GET",
    path: "/workspaces?slug=acme",
    status: 200,
    startedAt: 1000.04,
    endedAt: 1012.38,
    requestId: "www-1",
    apiRequestId: "api-1",
  });
  assert.deepEqual(fields, {
    request_id: "www-1",
    method: "GET",
    route: "/workspaces",
    status: 200,
    duration_ms: 12.3,
    api_request_id: "api-1",
  });
  assert.equal(JSON.stringify(fields).includes("acme"), false);
});

test("a call that got no answer is logged with status 0 and no API request ID", () => {
  const fields = apiCallFields({ method: "GET", path: "/users/me", status: 0, startedAt: 0, endedAt: 10_000 });
  assert.equal(fields.status, 0);
  assert.equal(fields.duration_ms, 10_000);
  assert.equal(fields.api_request_id, undefined);
});
