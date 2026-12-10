import assert from "node:assert/strict";
import { test } from "node:test";

import { isInvitationId } from "./invitations.ts";
import { safeReturnTo, withReturnTo } from "./return-to.ts";

const id = "invite_01kc54x3swfmn9p7jcbnq7z2mv";

test("an invitation's ID is an invite_ TypeID", () => {
  assert.equal(isInvitationId(id), true);
  assert.equal(isInvitationId("../settings"), false);
  assert.equal(isInvitationId("019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"), false);
  assert.equal(isInvitationId("team_01kc54x3swfmn9p7jcbnq7z2mv"), false);
  assert.equal(isInvitationId(`${id}/x`), false);
});

test("signing in from an invitation's page comes back to it", () => {
  const page = `/invitations/${id}`;
  assert.equal(safeReturnTo(page), page);
  for (const start of ["/login", "/signup"]) {
    assert.equal(withReturnTo(start, page), `${start}?return_to=${encodeURIComponent(page)}`);
  }
});
