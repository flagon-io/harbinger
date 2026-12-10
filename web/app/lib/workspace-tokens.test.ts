import assert from "node:assert/strict";
import { test } from "node:test";

import { EXPIRATIONS, expiresAt, type Scope } from "./tokens.ts";
import {
  accessTokenHref,
  accessTokensHref,
  accessTokensPath,
  DEFAULT_WORKSPACE_TOKEN_EXPIRATION,
  madeBy,
  workspaceTokenScopes,
} from "./workspace-tokens.ts";

const now = Date.parse("2026-12-08T12:00:00Z");

const catalog: Scope[] = [
  { name: "user:read", description: "Read your account.", credentials: ["session", "personal_access_token"] },
  {
    name: "members:read",
    description: "List members.",
    credentials: ["session", "personal_access_token", "workspace_access_token"],
    level: "workspace",
  },
  { name: "invitations:write", description: "Invite.", credentials: ["session", "personal_access_token"] },
  {
    name: "invitations:read",
    description: "List invitations.",
    credentials: ["session", "workspace_access_token"],
    level: "workspace",
  },
];

test("a workspace token is offered only the scopes a workspace token may hold, in the catalog's order", () => {
  assert.deepEqual(
    workspaceTokenScopes(catalog).map((s) => s.name),
    ["members:read", "invitations:read"],
  );
});

test("a workspace token starts at 90 days, of a personal token's choices, none last and sent as null", () => {
  assert.equal(DEFAULT_WORKSPACE_TOKEN_EXPIRATION, "90");
  assert.ok(EXPIRATIONS.some((e) => e.value === DEFAULT_WORKSPACE_TOKEN_EXPIRATION));
  assert.equal(EXPIRATIONS.at(-1)?.value, "never");
  assert.equal(expiresAt("never", now), null);
  assert.ok(EXPIRATIONS.every((e) => e.days === null || e.days <= 366));
});

test("a workspace's token pages are under its settings, and the API's under its ID", () => {
  assert.equal(accessTokensHref("acme"), "/acme/settings/access-tokens");
  assert.equal(accessTokenHref("acme", "019b"), "/acme/settings/access-tokens/019b");
  assert.equal(accessTokensPath("w1"), "/workspaces/w1/access-tokens");
  assert.equal(accessTokensPath("w1", "a/b"), "/workspaces/w1/access-tokens/a%2Fb");
});

test("who made a token is named, or someone", () => {
  assert.equal(madeBy({ created_by_name: "Ada Lovelace" }), "Ada Lovelace");
  assert.equal(madeBy({ created_by_name: null }), "someone");
});
