import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type ConsentState,
  type Message,
  byAddress,
  channelLabel,
  consentLabel,
  isMessageId,
  isSenderId,
  isTemplateId,
  messageStatus,
  messageTime,
  reasonLabel,
  registrationLabel,
  stateLabel,
  stateTone,
  suppressedLabel,
  templateChannels,
  variablesOf,
} from "./messaging.ts";

test("messaging's IDs are TypeIDs of their own prefixes", () => {
  assert.equal(isMessageId("outmsg_01kc54x3swfmn9p7jcbnq7z2mv"), true);
  assert.equal(isSenderId("sender_01kc54x3swfmn9p7jcbnq7z2mv"), true);
  assert.equal(isTemplateId("msgtemplate_01kc54x3swfmn9p7jcbnq7z2mv"), true);
  assert.equal(isSenderId("outmsg_01kc54x3swfmn9p7jcbnq7z2mv"), false);
  assert.equal(isTemplateId("../settings"), false);
  assert.equal(isMessageId("outmsg_81kc54x3swfmn9p7jcbnq7z2mv"), false);
});

test("a message's channel and state, as people read them", () => {
  assert.equal(channelLabel("sms"), "Text");
  assert.equal(channelLabel("email"), "Email");
  assert.equal(stateLabel("held"), "Waiting");
  assert.equal(stateLabel("blocked"), "Not sent");
  assert.equal(stateLabel("someday"), "someday");
  assert.equal(stateTone("delivered"), "done");
  assert.equal(stateTone("blocked"), "problem");
  assert.equal(stateTone("queued"), "pending");
});

test("why a message waits or wasn't sent, in a line", () => {
  assert.equal(messageStatus({ state: "delivered", reason: null }), "Delivered");
  assert.equal(messageStatus({ state: "blocked", reason: "consent_revoked" }), "Not sent: they opted out");
  assert.equal(messageStatus({ state: "held", reason: "outside_window" }), "Waiting: it's outside their sending hours");
  assert.equal(reasonLabel("something_new"), "something new");
});

test("a message's time in a timeline is when it last moved", () => {
  const m = {
    created_at: "2026-12-10T09:00:00Z",
    sent_at: "2026-12-10T09:00:02Z",
    delivered_at: null,
    failed_at: null,
  } as Message;
  assert.equal(messageTime(m), "2026-12-10T09:00:02Z");
  assert.equal(messageTime({ ...m, delivered_at: "2026-12-10T09:00:09Z" }), "2026-12-10T09:00:09Z");
  assert.equal(messageTime({ ...m, sent_at: null }), "2026-12-10T09:00:00Z");
});

test("a number's registration is shown; email's, which needs none, isn't", () => {
  assert.equal(registrationLabel("not_required"), undefined);
  assert.equal(registrationLabel("pending"), "Registration pending");
  assert.equal(registrationLabel("approved"), "Registered");
});

test("a template's channels are those it has words for", () => {
  assert.deepEqual(templateChannels({ email_body: "Hi", sms_body: "" }), ["email"]);
  assert.deepEqual(templateChannels({ email_body: "Hi", sms_body: "Hi" }), ["email", "sms"]);
  assert.deepEqual(templateChannels({ email_body: " ", sms_body: "" }), []);
});

test("a template's variables, each once, sorted", () => {
  assert.deepEqual(variablesOf("Hi {{ first_name }}", "{{date}} at {{ window }}, {{ first_name }}"), [
    "date",
    "first_name",
    "window",
  ]);
  assert.deepEqual(variablesOf("{{ visit.date }}"), ["visit.date"]);
  assert.deepEqual(variablesOf("{{ Not }} {{ 1x }}"), []);
});

const state = (s: Partial<ConsentState>): ConsentState => ({
  address: "+14155550123",
  channel: "sms",
  purpose: "informational",
  state: "none",
  level: null,
  method: null,
  occurred_at: null,
  suppressed: null,
  allowed: false,
  ...s,
});

test("a contact's consent, by address", () => {
  const grouped = byAddress([
    state({ state: "granted", level: "prior_express", allowed: true }),
    state({ purpose: "marketing", state: "revoked" }),
    state({ address: "ada@example.com", channel: "email", suppressed: "bounced" }),
    state({ address: "ada@example.com", channel: "email", purpose: "marketing", suppressed: "bounced" }),
  ]);
  assert.equal(grouped.length, 2);
  assert.equal(grouped[0].address, "+14155550123");
  assert.equal(consentLabel(grouped[0].informational), "Agreed");
  assert.equal(consentLabel(grouped[0].marketing), "Opted out");
  assert.equal(grouped[0].suppressed, null);
  assert.equal(grouped[1].suppressed, "bounced");
  assert.equal(consentLabel(grouped[1].informational), "Nothing on record");
  assert.equal(consentLabel(state({ state: "granted", level: "prior_express_written" })), "Agreed in writing");
  assert.equal(consentLabel(undefined), "Nothing on record");
  assert.equal(suppressedLabel("bounced"), "Bounced: nothing is sent to it");
});
