import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type AuthorizationRequest,
  type CatalogScope,
  approval,
  clientHosts,
  clientInitials,
  consentFor,
  offeredWorkspaces,
  reachedWorkspaces,
  sentenceOf,
} from "./consent.ts";

const catalog: CatalogScope[] = [
  { name: "user:read", description: "Read your own account.", level: "user" },
  { name: "workspaces:read", description: "List your workspaces.", level: "user" },
  { name: "workspaces:write", description: "Create workspaces.", level: "user" },
];

function request(over: Partial<AuthorizationRequest> = {}): AuthorizationRequest {
  return {
    id: "019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9c",
    redirect_to: null,
    client: {
      name: "Harbinger local client",
      client_id: "harbinger-local",
      host: "",
      redirect_host: "127.0.0.1",
      verified: false,
      loopback_only: true,
      source: "first_party",
    },
    scopes: [
      { name: "user:read", granted: false },
      { name: "workspaces:read", granted: false },
    ],
    resource: "http://localhost:8080/mcp",
    grant: null,
    expires_at: "2026-12-08T09:40:00Z",
    ...over,
  };
}

test("with no grant, consent asks for everything, described from the catalog", () => {
  const c = consentFor(request(), catalog);
  assert.equal(c.step, "new");
  assert.equal(c.skip, false);
  assert.deepEqual(c.held, []);
  assert.deepEqual(c.scopes, [
    { name: "user:read", description: "Read your own account.", level: "user" },
    { name: "workspaces:read", description: "List your workspaces.", level: "user" },
  ]);
  // A scope the catalog doesn't know is taken to act in workspaces, the narrower claim, and says nothing it can't.
  const unknown = consentFor(request({ scopes: [{ name: "crm.deals:read", granted: false }] }), catalog);
  assert.deepEqual(unknown.scopes, [{ name: "crm.deals:read", description: "", level: "workspace" }]);
});

test("asking for more shows only what's new", () => {
  const c = consentFor(
    request({
      scopes: [
        { name: "user:read", granted: true },
        { name: "workspaces:write", granted: false },
      ],
      grant: { workspace_mode: "selected", workspaces: ["w1"] },
    }),
    catalog,
  );
  assert.equal(c.step, "more");
  assert.deepEqual(
    c.scopes.map((s) => s.name),
    ["workspaces:write"],
  );
  assert.deepEqual(
    c.held.map((s) => s.name),
    ["user:read"],
  );
  assert.equal(c.skip, false);
});

test("a covering grant still asks to continue, unless the client is verified and registered", () => {
  const covered = {
    scopes: [{ name: "user:read", granted: true }],
    grant: { workspace_mode: "selected" as const, workspaces: ["w1"] },
  };
  const unverified = consentFor(request(covered), catalog);
  assert.equal(unverified.step, "continue");
  assert.equal(unverified.skip, false);
  const client = request().client!;
  const metadata = consentFor(
    request({ ...covered, client: { ...client, verified: true, source: "metadata_document" } }),
    catalog,
  );
  assert.equal(metadata.skip, false);
  const trusted = consentFor(
    request({ ...covered, client: { ...client, verified: true, source: "registered" } }),
    catalog,
  );
  assert.equal(trusted.skip, true);
  // Something new is asked, whoever the client.
  const more = consentFor(
    request({
      scopes: [{ name: "user:write", granted: false }],
      grant: covered.grant,
      client: { ...client, verified: true, source: "registered" },
    }),
    catalog,
  );
  assert.equal(more.skip, false);
});

const mine = [
  { id: "w1", name: "Northwind Supply" },
  { id: "w2", name: "Bluebird Services" },
];

test("the workspaces offered are those a grant doesn't reach yet", () => {
  assert.deepEqual(offeredWorkspaces(mine, null), mine);
  assert.deepEqual(offeredWorkspaces(mine, { workspace_mode: "selected", workspaces: ["w1"] }), [mine[1]]);
  assert.deepEqual(offeredWorkspaces(mine, { workspace_mode: "all", workspaces: [] }), []);
  assert.deepEqual(reachedWorkspaces(mine, { workspace_mode: "selected", workspaces: ["w2", "gone"] }), [mine[1]]);
  assert.deepEqual(reachedWorkspaces(mine, { workspace_mode: "all", workspaces: [] }), []);
  assert.deepEqual(reachedWorkspaces(mine, null), []);
});

test("an approval names the workspaces chosen, and a new grant needs one", () => {
  assert.deepEqual(approval({ all: false, picked: ["w1", "w1"] }, null), {
    ok: true,
    body: { decision: "approve", workspace_mode: "selected", workspaces: ["w1"] },
  });
  assert.deepEqual(approval({ all: true, picked: ["w1"] }, null), {
    ok: true,
    body: { decision: "approve", workspace_mode: "all" },
  });
  const none = approval({ all: false, picked: [] }, null);
  assert.equal(none.ok, false);
  // A grant reaching some already may add none; one reaching all stays so.
  assert.deepEqual(approval({ all: false, picked: [] }, { workspace_mode: "selected", workspaces: ["w1"] }), {
    ok: true,
    body: { decision: "approve", workspace_mode: "selected", workspaces: [] },
  });
  assert.deepEqual(approval({ all: false, picked: [] }, { workspace_mode: "all", workspaces: [] }), {
    ok: true,
    body: { decision: "approve", workspace_mode: "all" },
  });
});

test("the client is named by its hosts, and the redirect URI's when it differs", () => {
  const client = request().client!;
  assert.deepEqual(clientHosts(client), { host: null, redirectHost: "127.0.0.1" });
  assert.deepEqual(clientHosts({ ...client, host: "agent.example.com", redirect_host: "agent.example.com" }), {
    host: "agent.example.com",
    redirectHost: null,
  });
  assert.deepEqual(clientHosts({ ...client, host: "agent.example.com", redirect_host: "127.0.0.1" }), {
    host: "agent.example.com",
    redirectHost: "127.0.0.1",
  });
  assert.equal(clientInitials("Harbinger local client"), "HL");
  assert.equal(clientInitials("  agent  "), "A");
  assert.equal(clientInitials(""), "?");
});

test("the workspaces a grant reaches read as a sentence", () => {
  assert.equal(sentenceOf([]), "");
  assert.equal(sentenceOf(["Northwind Supply"]), "Northwind Supply");
  assert.equal(sentenceOf(["A", "B"]), "A and B");
  assert.equal(sentenceOf(["A", "B", "C"]), "A, B and C");
});
