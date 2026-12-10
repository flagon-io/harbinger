import assert from "node:assert/strict";
import { test } from "node:test";

import { addressChoices, channelState, type NotificationCategory, routedWorkspaces } from "./notifications.ts";

const at = "2026-12-08T09:30:00Z";

test("notifications go only to verified addresses, the primary first", () => {
  const choices = addressChoices([
    { id: "work", email: "ada@acme.example.com", is_primary: false, verified_at: at },
    { id: "waiting", email: "ada@new.example.com", is_primary: false, verified_at: null },
    { id: "home", email: "ada@example.com", is_primary: true, verified_at: at },
  ]);
  assert.deepEqual(
    choices.map((c) => c.id),
    ["home", "work"],
  );
});

test("each workspace carries its route, when it has one", () => {
  const routed = routedWorkspaces(
    [
      { id: "acme", name: "Acme" },
      { id: "umbrella", name: "Umbrella" },
    ],
    [{ workspace_id: "acme", email_id: "work", email: "ada@acme.example.com" }],
  );
  assert.equal(routed[0].route?.email_id, "work");
  assert.equal(routed[1].route, undefined);
  assert.equal(routed[1].name, "Umbrella");
});

test("a required category is always on, whatever it says", () => {
  const category: NotificationCategory = {
    id: "security",
    name: "Security",
    description: "",
    required: true,
    required_reason: "Always sent.",
    channels: { email: true },
  };
  assert.equal(channelState(category), "always");
  assert.equal(channelState({ ...category, required: false }), "on");
  assert.equal(channelState({ ...category, required: false, channels: { email: false } }), "off");
});
