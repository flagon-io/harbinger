import assert from "node:assert/strict";
import { test } from "node:test";

import type { Group, Operation } from "./operations.ts";
import { searchReference } from "./search.ts";

const op = (id: string, method: Operation["method"], path: string, summary: string, description = ""): Operation => ({
  id,
  method,
  path,
  summary,
  description,
  signedIn: false,
  parameters: [],
  body: [],
  errors: [],
  pathExamples: {},
});

const groups: Group[] = [
  {
    slug: "workspaces",
    name: "Workspaces",
    description: "Where a business's data lives.",
    operations: [
      op("list-workspaces", "get", "/workspaces", "List your workspaces"),
      op("create-workspace", "post", "/workspaces", "Create a workspace", "Its slug is its address."),
      op("get-workspace", "get", "/workspaces/{workspaceId}", "Get a workspace"),
      op("delete-workspace", "delete", "/workspaces/{workspaceId}", "Delete a workspace", "Its posts go with it."),
    ],
  },
  {
    slug: "sign-in",
    name: "Sign-in",
    operations: [op("create-session", "post", "/sessions", "Sign in", "By password or by a code.")],
  },
];

test("every word of the query must match, names first", () => {
  assert.deepEqual(
    searchReference(groups, "create workspace").map((r) => r.url),
    ["/api/reference/workspaces#create-workspace"],
  );
  assert.deepEqual(
    searchReference(groups, "workspaces").map((r) => r.url),
    [
      "/api/reference/workspaces#list-workspaces",
      "/api/reference/workspaces",
      "/api/reference/workspaces#create-workspace",
      "/api/reference/workspaces#get-workspace",
      "/api/reference/workspaces#delete-workspace",
    ],
  );
});

test("a method and path find an operation, and what it does finds it too", () => {
  assert.deepEqual(searchReference(groups, "POST /sessions")[0]?.url, "/api/reference/sign-in#create-session");
  assert.deepEqual(searchReference(groups, "password")[0]?.content, "Sign in · POST /sessions");
  assert.deepEqual(searchReference(groups, "   "), []);
});

test("a method and path match the operation's own, the whole path, never words elsewhere", () => {
  const urls = (query: string) => searchReference(groups, query).map((r) => r.url);
  assert.deepEqual(urls("post /workspaces"), ["/api/reference/workspaces#create-workspace"]);
  assert.deepEqual(urls("/workspaces"), [
    "/api/reference/workspaces#list-workspaces",
    "/api/reference/workspaces#create-workspace",
  ]);
  assert.deepEqual(urls("DELETE /workspaces/{workspaceId}"), ["/api/reference/workspaces#delete-workspace"]);
  assert.deepEqual(urls("get /workspaces/ws_01kc54x3swfmn9p7jcbnq7z2mv/"), ["/api/reference/workspaces#get-workspace"]);
  assert.deepEqual(urls("delete"), ["/api/reference/workspaces#delete-workspace"]);
  assert.deepEqual(urls("post /workspace"), []);
  assert.deepEqual(urls("put /workspaces"), []);
});

test("an operation carries its method, path and what it does; a group, its description", () => {
  const [operation] = searchReference(groups, "create workspace");
  assert.equal(operation?.method, "post");
  assert.equal(operation?.path, "/workspaces");
  assert.equal(operation?.description, "Its slug is its address.");
  const group = searchReference(groups, "workspaces").find((r) => r.type === "page");
  assert.equal(group?.description, "Where a business's data lives.");
  assert.equal(group?.method, undefined);
});
