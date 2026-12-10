import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type ChatState,
  chatReducer,
  choiceLabel,
  emptyChat,
  linkHref,
  pageOf,
  type ModelInfo,
  type ModelPolicy,
  parseEvents,
  PENDING_REPLY,
  type Proposal,
  sameOrigin,
  type StreamEvent,
} from "./assistant.ts";

test("a stream's events are read whole, whatever pieces they arrive in", () => {
  const stream =
    'event: conversation\ndata: {"id":"conv_01kc5506hbfgyrwkttddy8v7gf"}\n\n' +
    'event: text\ndata: {"text":"Hello, "}\n\n' +
    'event: text\r\ndata: {"text":"there."}\r\n\r\n' +
    'event: done\ndata: {"message_id":"msg_01kc5506hbfgyrwkttddy8v7gf"}\n\n';
  // Fed a few characters at a time, as a network might.
  const events: StreamEvent[] = [];
  let rest = "";
  for (let i = 0; i < stream.length; i += 7) {
    const read = parseEvents(rest + stream.slice(i, i + 7));
    events.push(...read.events);
    rest = read.rest;
  }
  assert.equal(rest, "");
  assert.deepEqual(
    events.map((e) => e.event),
    ["conversation", "text", "text", "done"],
  );
  assert.deepEqual(events[2], { event: "text", data: { text: "there." } });
});

test("an event it doesn't know, or that isn't JSON, is skipped", () => {
  const { events, rest } = parseEvents(
    'event: ping\ndata: {}\n\nevent: text\ndata: not json\n\nevent: tool\ndata: {"name":"get_setup","title":"Reading"}\n\nevent: te',
  );
  assert.deepEqual(events, [{ event: "tool", data: { name: "get_setup", title: "Reading" } }]);
  assert.equal(rest, "event: te");
});

test("a reply is built as its stream comes, and finishes with its stored ID", () => {
  let s: ChatState = chatReducer(emptyChat, { type: "sent", text: "What next?", at: "2026-12-09T10:00:00Z" });
  assert.equal(s.pending, true);
  const events: StreamEvent[] = [
    { event: "conversation", data: { id: "conv_1" } },
    { event: "tool", data: { name: "get_setup", title: "Reading what's set up" } },
  ];
  for (const event of events) {
    s = chatReducer(s, { type: "event", event });
  }
  assert.equal(s.conversationId, "conv_1");
  assert.equal(s.status, "Reading what's set up");
  assert.equal(s.messages.length, 1, "no reply until it says something");
  s = chatReducer(s, { type: "event", event: { event: "text", data: { text: "Verify " } } });
  s = chatReducer(s, { type: "event", event: { event: "text", data: { text: "your domain." } } });
  s = chatReducer(s, {
    type: "event",
    event: { event: "link", data: { title: "Verified domains", scope: "workspace", path: "settings/domains" } },
  });
  assert.equal(s.status, null);
  assert.equal(s.messages[1]?.id, PENDING_REPLY);
  s = chatReducer(s, { type: "event", event: { event: "done", data: { message_id: "msg_1" } } });
  assert.equal(s.pending, false);
  assert.deepEqual(s.messages[1], {
    id: "msg_1",
    role: "assistant",
    text: "Verify your domain.",
    links: [{ title: "Verified domains", scope: "workspace", path: "settings/domains" }],
    proposals: [],
    created_at: "",
  });
});

test("a proposal is shown with the reply that made it, and its decision replaces it", () => {
  const proposal: Proposal = {
    id: "prop_1",
    kind: "setup_plan",
    summary: "Start with Field service.",
    plan: { start: "bundles", bundles: ["field-service"], apps: [] },
    action: null,
    status: "pending",
    outcome: null,
  };
  let s = chatReducer(emptyChat, { type: "sent", text: "Field service, please", at: "2026-12-10T10:00:00Z" });
  s = chatReducer(s, { type: "event", event: { event: "proposal", data: proposal } });
  s = chatReducer(s, { type: "event", event: { event: "done", data: { message_id: "msg_2" } } });
  assert.equal(s.messages.length, 2, "a reply that only proposed is kept");
  assert.deepEqual(s.messages[1]?.proposals, [proposal]);
  s = chatReducer(s, { type: "decided", proposal: { ...proposal, status: "confirmed" } });
  assert.equal(s.messages[1]?.proposals[0]?.status, "confirmed");
});

test("an error ends the reply, keeping the person's message, and drops a reply that said nothing", () => {
  let s = chatReducer(emptyChat, { type: "sent", text: "Hello?", at: "2026-12-09T10:00:00Z" });
  s = chatReducer(s, { type: "event", event: { event: "error", data: { message: "Try again in a moment." } } });
  assert.equal(s.pending, false);
  assert.equal(s.error, "Try again in a moment.");
  assert.deepEqual(
    s.messages.map((m) => m.role),
    ["user"],
  );
  s = chatReducer(s, { type: "sent", text: "Again", at: "2026-12-09T10:01:00Z" });
  assert.equal(s.error, null);
  s = chatReducer(s, { type: "failed", message: "You've sent a lot of messages." });
  assert.equal(s.error, "You've sent a lot of messages.");
});

test("a conversation loads as it was, and resets to none", () => {
  const loaded = chatReducer(emptyChat, {
    type: "loaded",
    conversation: {
      id: "conv_1",
      purpose: "assistant",
      title: "Hi",
      created_at: "",
      updated_at: "",
      messages: [{ id: "msg_1", role: "user", text: "Hi", links: [], proposals: [], created_at: "" }],
    },
  });
  assert.equal(loaded.conversationId, "conv_1");
  assert.equal(loaded.messages.length, 1);
  assert.deepEqual(chatReducer(loaded, { type: "reset" }), emptyChat);
});

test("a link goes to the workspace's page under its address, or the person's own from the root", () => {
  assert.equal(
    linkHref("acme", { title: "Domains", scope: "workspace", path: "settings/domains" }),
    "/acme/settings/domains",
  );
  assert.equal(
    linkHref("acme", { title: "Profile", scope: "account", path: "/settings/profile" }),
    "/settings/profile",
  );
});

test("the page the person is on is the path after the workspace's slug, or nothing", () => {
  assert.equal(
    pageOf("/acme/settings/webhooks/webhook_01kc54x3swfmn9p7jcbnq7z2mv", "acme"),
    "settings/webhooks/webhook_01kc54x3swfmn9p7jcbnq7z2mv",
  );
  assert.equal(pageOf("/acme/teams/", "acme"), "teams");
  assert.equal(pageOf("/acme", "acme"), "");
  assert.equal(pageOf("/settings/profile", "acme"), "");
  assert.equal(pageOf("/acmeco/teams", "acme"), "");
  assert.equal(pageOf("/acme/search?q=x", "acme"), "");
});

test("only the app's own pages may post to the assistant", () => {
  const h = (init: Record<string, string>) => new Headers(init);
  assert.equal(sameOrigin(h({ "Sec-Fetch-Site": "same-origin" })), true);
  assert.equal(
    sameOrigin(h({ "Sec-Fetch-Site": "cross-site", Origin: "https://app.example", Host: "app.example" })),
    false,
  );
  assert.equal(sameOrigin(h({ "Sec-Fetch-Site": "same-site" })), false);
  assert.equal(sameOrigin(h({ Origin: "https://app.example", Host: "app.example" })), true);
  assert.equal(sameOrigin(h({ Origin: "https://evil.example", Host: "app.example" })), false);
  assert.equal(sameOrigin(h({ Host: "app.example" })), false);
});

test("a model choice reads as the plan's default, a role with its model, or the model", () => {
  const model = (name: string): ModelInfo => ({
    id: `house:${name}`,
    name,
    status: "available",
    retires_on: null,
    priced: true,
  });
  const policy: ModelPolicy = {
    choice: "",
    default_role: "fast",
    effective: model("Small"),
    setup: model("Small"),
    options: [
      { value: "fast", kind: "role", name: "Fast", model: model("Small") },
      { value: "standard", kind: "role", name: "Standard", model: model("Medium") },
      { value: "house:Large", kind: "model", name: "Large", model: model("Large") },
    ],
  };
  assert.equal(choiceLabel(policy), "The plan's default: Fast, Small");
  assert.equal(choiceLabel({ ...policy, choice: "standard" }), "Standard, Medium");
  assert.equal(choiceLabel({ ...policy, choice: "house:Large" }), "Large");
});
