import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Connector,
  CALLBACK_PATH,
  byCategory,
  bindingCookie,
  bindingValue,
  disconnectWords,
  healthLabel,
  noticeValue,
  providerRefusal,
  readBinding,
  readNotice,
  safeReturn,
  testSteps,
  unavailableWords,
  workspaceOfState,
} from "./connections.ts";

test("a connector that isn't set up says so, never naming the operator's settings", () => {
  const words = unavailableWords(
    {
      reason: "Not set up on this Harbinger yet",
      note: "The server's operator sets GOOGLE_OAUTH_CLIENT_ID and GOOGLE_OAUTH_CLIENT_SECRET.",
      settings: ["GOOGLE_OAUTH_CLIENT_ID", "GOOGLE_OAUTH_CLIENT_SECRET"],
    },
    false,
  );
  assert.equal(words, "Not set up on this Harbinger yet. Whoever runs this server can set it up.");
  assert.doesNotMatch(words, /GOOGLE_OAUTH/);
});

test("a planned connector says it's coming, as the API does", () => {
  assert.equal(
    unavailableWords(
      { reason: "Coming soon", note: "Harbinger doesn't connect to Acme yet: it's planned.", settings: [] },
      true,
    ),
    "Coming soon. Harbinger doesn't connect to Acme yet: it's planned.",
  );
});

test("the state names its workspace by its TypeID, and nothing else passes for one", () => {
  assert.equal(workspaceOfState("workspace_01kc54x3swfmn9p7jcbnq7z2mv.Zp1nQ"), "workspace_01kc54x3swfmn9p7jcbnq7z2mv");
  for (const s of [
    "",
    "abc",
    "user_01kc54x3swfmn9p7jcbnq7z2mv.x",
    "workspace_../x.y",
    "workspace_01KC54X3SWFMN9P7JCBNQ7Z2MV.x",
  ]) {
    assert.equal(workspaceOfState(s), null, s);
  }
});

test("coming back goes to a path in the app, never another site", () => {
  assert.equal(safeReturn("/settings/connected-accounts?x=1"), "/settings/connected-accounts?x=1");
  assert.equal(safeReturn("/acme/settings/integrations"), "/acme/settings/integrations");
  for (const bad of ["https://evil.example", "//evil.example", "/\\evil.example", "", null, undefined]) {
    assert.equal(safeReturn(bad), "/settings/connected-accounts", String(bad));
  }
});

test("the binding goes only to the callback, httpOnly, for ten minutes", () => {
  assert.deepEqual(bindingCookie(), {
    httpOnly: true,
    secure: true,
    sameSite: "lax",
    path: CALLBACK_PATH,
    maxAge: 600,
  });
  assert.equal(bindingCookie(0).maxAge, 0);
});

test("a binding reads back with its page, and never sends the browser elsewhere", () => {
  assert.deepEqual(readBinding(bindingValue({ binding: "b1", returnTo: "/acme/settings/integrations" })), {
    binding: "b1",
    returnTo: "/acme/settings/integrations",
  });
  assert.deepEqual(readBinding(JSON.stringify({ binding: "b1", returnTo: "https://evil.example" })), {
    binding: "b1",
    returnTo: "/settings/connected-accounts",
  });
  assert.equal(readBinding(JSON.stringify({ binding: "" })), null);
  assert.equal(readBinding("garbage"), null);
  assert.equal(readBinding(undefined), null);
});

test("a notice reads back as written, and anything else is none", () => {
  assert.deepEqual(readNotice(noticeValue({ ok: true, message: "Connected." })), { ok: true, message: "Connected." });
  assert.equal(readNotice("not json"), null);
  assert.equal(readNotice('{"ok":"yes"}'), null);
  assert.equal(readNotice(undefined), null);
});

test("a provider's refusal is said in our words", () => {
  assert.match(providerRefusal("access_denied"), /didn't allow/);
  assert.match(providerRefusal("server_error"), /Try connecting again/);
});

test("a test's steps are the settings pages' steps", () => {
  assert.deepEqual(
    testSteps({
      at: "2026-12-10T09:30:00Z",
      passed: false,
      summary: "x",
      steps: [{ step: "read", title: "Reads", status: "failed", message: "No.", fix: "Reconnect." }],
    }),
    [{ id: "read", title: "Reads", status: "failed", message: "No.", fix: "Reconnect." }],
  );
});

test("health and disconnecting are said plainly, Microsoft's lack of revocation included", () => {
  assert.equal(healthLabel("reconnect"), "Needs reconnecting");
  assert.match(disconnectWords({ provider: "microsoft", name: "x" }), /remove Harbinger/);
  assert.doesNotMatch(disconnectWords({ provider: "google", name: "x" }), /remove Harbinger/);
});

// What can be linked is grouped by category, in the categories' order and the registry's within each, with no empty
// group, and planned connectors in their category beside built ones.
test("connectors are grouped by category, in order", () => {
  const c = (slug: string, category: Connector["category"], planned = false) =>
    ({ slug, category, planned }) as Connector;
  const groups = byCategory([
    c("stripe", "payments", true),
    c("google-calendar", "calendar"),
    c("square", "payments", true),
  ]);
  assert.deepEqual(
    groups.map((g) => [g.heading, g.connectors.map((x) => x.slug)]),
    [
      ["Calendars", ["google-calendar"]],
      ["Payments", ["stripe", "square"]],
    ],
  );
});
