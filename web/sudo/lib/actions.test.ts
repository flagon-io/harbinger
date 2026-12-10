import assert from "node:assert/strict";
import { test } from "node:test";

import {
  access,
  actionBody,
  actionHeaders,
  actionRequest,
  actionRoles,
  can,
  confirmationHeader,
  confirmationRequest,
  endsAtValue,
  grantFormArgs,
  REASON_MAX_LENGTH,
  type ActionKind,
} from "./actions.ts";

const user = "user_01kc54x3swfmn9p7jcbnq7z2mv";
const session = "session_01kc54x3swfmn9p7jcbnq7z2mv";

test("an admin may do everything; anyone else what their roles name", () => {
  assert.equal(can(["admin"], []), true);
  assert.equal(can(["admin"], ["support"]), true);
  assert.equal(can(["support"], ["support"]), true);
  assert.equal(can(["billing"], ["support"]), false);
  assert.equal(can(["support"], actionRoles.unlock), false, "unlocking is an admin's alone");
  assert.equal(can(["support"], actionRoles.lock), true);
});

test("each action is the request the API takes, its path built here from IDs of the right type", () => {
  const reason = "  Ticket 4512: account taken over  ";
  const want: Partial<Record<ActionKind, { method: string; path: string }>> = {
    "revoke-sessions": { method: "DELETE", path: `/operator/people/${user}/sessions` },
    "revoke-session": { method: "DELETE", path: `/operator/people/${user}/sessions/${session}` },
    lock: { method: "POST", path: `/operator/people/${user}/locks` },
    unlock: { method: "DELETE", path: `/operator/people/${user}/locks/current` },
  };
  for (const [kind, { method, path }] of Object.entries(want) as [ActionKind, { method: string; path: string }][]) {
    assert.deepEqual(actionRequest(kind, { userId: user, sessionId: session, reason }), {
      method,
      path,
      body: { reason: "Ticket 4512: account taken over" },
    });
  }
});

test("an ID of another type, a path in an ID, or no reason is never sent", () => {
  assert.ok("error" in actionRequest("lock", { userId: "workspace_01kc54x3swfmn9p7jcbnq7z2mv", reason: "x" }));
  assert.ok("error" in actionRequest("lock", { userId: `${user}/../../workspaces`, reason: "x" }));
  assert.ok("error" in actionRequest("revoke-session", { userId: user, sessionId: user, reason: "x" }));
  assert.ok("error" in actionRequest("revoke-session", { userId: user, reason: "x" }));
  assert.ok("error" in actionRequest("lock", { userId: user, reason: "   " }));
  assert.ok("error" in actionRequest("lock", { userId: user, reason: "x".repeat(REASON_MAX_LENGTH + 1) }));
});

test("the confirmation names the action's body byte for byte as the action sends it", () => {
  const request = actionRequest("lock", { userId: user, reason: 'Für "Ticket" 4512 ✓' });
  assert.ok(!("error" in request));
  const confirmation = confirmationRequest(request);
  assert.equal(confirmation.method, "POST");
  assert.equal(confirmation.path, `/operator/people/${user}/locks`);
  assert.equal(JSON.stringify(confirmation.body), actionBody(request));
  assert.equal(actionBody(request), '{"reason":"Für \\"Ticket\\" 4512 ✓"}');
});

const workspace = "workspace_01kc54x3swfmn9p7jcbnq7z2mv";
const grant = "compgrant_01kc54x3swfmn9p7jcbnq7z2mv";
const grants = `/operator/workspaces/${workspace}/complimentary-grants`;

test("billing grants, changes and ends complimentary capacity, and reads workspaces; support can't grant", () => {
  for (const kind of ["grant-complimentary", "change-complimentary-end", "end-complimentary"] as const) {
    assert.equal(can(["billing"], actionRoles[kind]), true, kind);
    assert.equal(can(["support"], actionRoles[kind]), false, kind);
    assert.equal(can(["admin"], actionRoles[kind]), true, kind);
  }
  assert.equal(can(["billing"], access.workspace), true);
  assert.equal(can(["support"], access.complimentary), false);
});

test("granting is a POST of its kind, reason and end, a day as its start in UTC; no end, none sent", () => {
  assert.deepEqual(
    actionRequest("grant-complimentary", {
      workspaceId: workspace,
      grantKind: "unlimited",
      endsAt: "2027-06-30",
      reason: " Partner, through June ",
    }),
    {
      method: "POST",
      path: grants,
      body: { kind: "unlimited", reason: "Partner, through June", ends_at: "2027-06-30T00:00:00Z" },
    },
  );
  assert.deepEqual(
    actionRequest("grant-complimentary", { workspaceId: workspace, grantKind: "pay_as_you_go", reason: "Ours" }),
    { method: "POST", path: grants, body: { kind: "pay_as_you_go", reason: "Ours" } },
  );
});

test("changing a grant's end is a merge patch of its end, or null for none, and the reason", () => {
  const args = { workspaceId: workspace, grantId: grant, reason: "Extended" };
  assert.deepEqual(actionRequest("change-complimentary-end", { ...args, endsAt: "2027-12-31" }), {
    method: "PATCH",
    path: `${grants}/${grant}`,
    body: { ends_at: "2027-12-31T00:00:00Z", reason: "Extended" },
    contentType: "application/merge-patch+json",
  });
  const none = actionRequest("change-complimentary-end", { ...args, endsAt: "" });
  assert.ok(!("error" in none));
  assert.equal(actionBody(none), '{"ends_at":null,"reason":"Extended"}');
});

test("ending a grant now is its end set to the moment asked, the same in its confirmation and its action", () => {
  const now = new Date("2026-12-10T15:04:05.678Z");
  const given = grantFormArgs("end-complimentary", new Map(), now);
  assert.deepEqual(given, { endsAt: "2026-12-10T15:04:05Z" });
  const request = actionRequest("end-complimentary", { workspaceId: workspace, grantId: grant, ...given, reason: "x" });
  assert.ok(!("error" in request));
  assert.equal(request.method, "PATCH");
  const confirmation = confirmationRequest(request);
  assert.equal(confirmation.method, "PATCH");
  assert.equal(JSON.stringify(confirmation.body), actionBody(request));
  assert.equal(actionBody(request), '{"ends_at":"2026-12-10T15:04:05Z","reason":"x"}');
  assert.ok("error" in actionRequest("end-complimentary", { workspaceId: workspace, grantId: grant, reason: "x" }));
});

test("a grant's form gives its kind and end, a day or none", () => {
  const now = new Date();
  const form = new Map([
    ["kind", "unlimited"],
    ["ends_on", "2027-06-30"],
  ]);
  assert.deepEqual(grantFormArgs("grant-complimentary", form, now), { grantKind: "unlimited", endsAt: "2027-06-30" });
  assert.deepEqual(grantFormArgs("change-complimentary-end", new Map([["ends_on", ""]]), now), { endsAt: null });
  assert.deepEqual(grantFormArgs("lock", form, now), {});
});

test("a grant's IDs are checked by type, its kind and end too, each error naming its field", () => {
  const ok = { workspaceId: workspace, grantId: grant, grantKind: "unlimited", reason: "x" };
  const field = (r: ReturnType<typeof actionRequest>) => ("error" in r ? r.field : "none");
  assert.equal(field(actionRequest("grant-complimentary", { ...ok, workspaceId: user })), "reason");
  assert.equal(field(actionRequest("grant-complimentary", { ...ok, workspaceId: `${workspace}/../x` })), "reason");
  assert.equal(field(actionRequest("change-complimentary-end", { ...ok, grantId: session })), "reason");
  assert.equal(
    field(actionRequest("end-complimentary", { ...ok, grantId: undefined, endsAt: "2027-01-01" })),
    "reason",
  );
  assert.equal(field(actionRequest("grant-complimentary", { ...ok, grantKind: "free" })), "kind");
  assert.equal(field(actionRequest("grant-complimentary", { ...ok, endsAt: "2027-02-30" })), "ends_at");
  assert.equal(field(actionRequest("grant-complimentary", { ...ok, endsAt: "next june" })), "ends_at");
  assert.equal(field(actionRequest("grant-complimentary", { ...ok, reason: " " })), "reason");
});

test("an end is a day at its start in UTC, a time in UTC to the second, or none", () => {
  assert.equal(endsAtValue("2027-06-30"), "2027-06-30T00:00:00Z");
  assert.equal(endsAtValue("2027-06-30T12:00:00+02:00"), "2027-06-30T10:00:00Z");
  assert.equal(endsAtValue("2027-06-30T12:00:00.123Z"), "2027-06-30T12:00:00Z");
  assert.equal(endsAtValue(""), null);
  assert.equal(endsAtValue(null), null);
  assert.equal(endsAtValue(undefined), null);
  assert.equal(endsAtValue("2027-13-01"), undefined);
  assert.equal(endsAtValue("2027-06-30T25:00:00Z"), undefined);
  assert.equal(endsAtValue("tomorrow"), undefined);
});

test("an action's headers carry its confirmation, and a merge patch's media type where it's one", () => {
  const patch = actionRequest("change-complimentary-end", { workspaceId: workspace, grantId: grant, reason: "x" });
  const post = actionRequest("lock", { userId: user, reason: "x" });
  assert.ok(!("error" in patch) && !("error" in post));
  const headers = actionHeaders(patch, "confirm_01kc54x3swfmn9p7jcbnq7z2mv", {});
  assert.equal(headers["Content-Type"], "application/merge-patch+json");
  assert.ok(headers["Harbinger-Confirmation"]);
  assert.equal(actionHeaders(post, "confirm_01kc54x3swfmn9p7jcbnq7z2mv", {})["Content-Type"], undefined);
});

test("Harbinger-Confirmation is unpadded base64url of {id, credential}, in UTF-8", () => {
  const credential = {
    id: "AQIDBA",
    rawId: "AQIDBA",
    type: "public-key",
    response: {
      clientDataJSON: "eyJ0eXBlIjoid2ViYXV0aG4uZ2V0In0",
      signature: "MEUCIQ",
      userHandle: "AZsTxS6Jf0Wbqaz8LWZdmw",
    },
    clientExtensionResults: { note: "ü?>" },
  };
  const header = confirmationHeader("confirm_01kc54x3swfmn9p7jcbnq7z2mv", credential);
  assert.match(header, /^[A-Za-z0-9_-]+$/, "base64url, without padding");
  const decoded = JSON.parse(Buffer.from(header, "base64url").toString("utf8"));
  assert.deepEqual(decoded, { id: "confirm_01kc54x3swfmn9p7jcbnq7z2mv", credential });
  assert.equal(header, Buffer.from(JSON.stringify(decoded), "utf8").toString("base64url"));
});
