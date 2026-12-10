import assert from "node:assert/strict";
import { test } from "node:test";

import {
  actionBody,
  actionRequest,
  actionRoles,
  can,
  confirmationHeader,
  confirmationRequest,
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
  const want: Record<ActionKind, { method: string; path: string }> = {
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
