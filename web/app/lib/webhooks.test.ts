import assert from "node:assert/strict";
import { test } from "node:test";

import {
  choosable,
  deliveryState,
  eventsSummary,
  headerLines,
  isWebhookId,
  readableBody,
  webhookName,
} from "./webhooks.ts";

test("a webhook's ID is a webhook_ TypeID", () => {
  const id = "webhook_01kc54x3swfmn9p7jcbnq7z2mv";
  assert.equal(isWebhookId(id), true);
  assert.equal(isWebhookId("../settings"), false);
  assert.equal(isWebhookId("019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"), false);
  assert.equal(isWebhookId("delivery_01kc54x3swfmn9p7jcbnq7z2mv"), false);
  assert.equal(isWebhookId(`${id}/deliveries`), false);
});

test("the ping, which every webhook gets, is never offered as a choice", () => {
  const ping = { name: "ping", description: "", scope: "", always: true };
  const added = { name: "workspace.member.added", description: "", scope: "members:read", always: false };
  assert.deepEqual(choosable([ping]), []);
  assert.deepEqual(choosable([ping, added]), [added]);
});

test("what a webhook is sent, in a few words", () => {
  assert.equal(eventsSummary([]), "Pings only");
  assert.equal(eventsSummary(["workspace.member.added"]), "Pings and workspace.member.added");
  assert.equal(eventsSummary(["a.b", "c.d"]), "Pings and 2 event types");
});

test("how a delivery stands", () => {
  assert.equal(deliveryState({ state: "succeeded", attempt_count: 1 }), "Delivered");
  assert.equal(deliveryState({ state: "failed", attempt_count: 8 }), "Failed");
  assert.equal(deliveryState({ state: "failed", attempt_count: 0 }), "Not sent");
  assert.equal(deliveryState({ state: "pending", attempt_count: 0 }), "Sending");
  assert.equal(deliveryState({ state: "pending", attempt_count: 1 }), "Retrying (1 try so far)");
  assert.equal(deliveryState({ state: "pending", attempt_count: 3 }), "Retrying (3 tries so far)");
});

test("headers read as a request's, by name", () => {
  assert.equal(
    headerLines({ "webhook-id": "1", "content-type": "application/json" }),
    "content-type: application/json\nwebhook-id: 1",
  );
  assert.equal(headerLines(null), "");
});

test("a JSON body is laid out; anything else is shown as it came", () => {
  assert.equal(readableBody('{"type":"ping"}'), '{\n  "type": "ping"\n}');
  assert.equal(readableBody("ok"), "ok");
  assert.equal(readableBody(null), "");
});

test("a webhook is named by what it's for, or else where it goes", () => {
  assert.equal(webhookName({ url: "https://hooks.example.com/in", description: "Order sync" }), "Order sync");
  assert.equal(webhookName({ url: "https://hooks.example.com/in", description: "" }), "hooks.example.com/in");
  assert.equal(webhookName({ url: "https://hooks.example.com/", description: "" }), "hooks.example.com");
});
