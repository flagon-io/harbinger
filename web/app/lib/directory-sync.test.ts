import assert from "node:assert/strict";
import { test } from "node:test";

import {
  isSCIMTokenId,
  lastRequest,
  MAX_SCIM_TOKENS,
  scimBaseUrl,
  scimRequestsPath,
  scimTestsPath,
  scimTokensPath,
} from "./directory-sync.ts";

const workspace = "workspace_01kc54x3swfmn9p7jcbnq7z2mw";

test("the tokens' path is the workspace's, and one token's under it", () => {
  assert.equal(scimTokensPath(workspace), `/workspaces/${workspace}/scim-tokens`);
  assert.equal(
    scimTokensPath(workspace, "scimtoken_01kc54x3swfmn9p7jcbnq7z2mv"),
    `/workspaces/${workspace}/scim-tokens/scimtoken_01kc54x3swfmn9p7jcbnq7z2mv`,
  );
  assert.equal(scimTokensPath(workspace, "a/../b"), `/workspaces/${workspace}/scim-tokens/a%2F..%2Fb`);
  assert.equal(MAX_SCIM_TOKENS, 5);
});

test("only a directory sync token's ID is one", () => {
  assert.equal(isSCIMTokenId("scimtoken_01kc54x3swfmn9p7jcbnq7z2mv"), true);
  for (const id of ["scimuser_01kc54x3swfmn9p7jcbnq7z2mv", "wat_01kc54x3swfmn9p7jcbnq7z2mv", "", "../x"]) {
    assert.equal(isSCIMTokenId(id), false, id);
  }
});

test("the SCIM endpoint is as the tokens say it, or the API's while there are none", () => {
  const base = `https://api.example.com/workspaces/${workspace}/scim/v2`;
  assert.equal(
    scimBaseUrl([{ base_url: "https://api.example.org/x" }], "https://api.example.com", workspace),
    "https://api.example.org/x",
  );
  assert.equal(scimBaseUrl([], "https://api.example.com", workspace), base);
  assert.equal(scimBaseUrl([], "https://api.example.com/", workspace), base);
});

test("its tests and its recent requests are the workspace's", () => {
  assert.equal(scimTestsPath(workspace), `/workspaces/${workspace}/scim-tests`);
  assert.equal(scimRequestsPath(workspace), `/workspaces/${workspace}/scim-requests`);
  assert.equal(scimTestsPath("a/b"), "/workspaces/a%2Fb/scim-tests");
});

test("a token says when it last brought a request", () => {
  const now = Date.parse("2026-12-08T10:00:00Z");
  assert.equal(lastRequest(null, now), "No request received yet");
  assert.match(lastRequest("2026-12-08T09:59:00Z", now), /^Last request received /);
});
