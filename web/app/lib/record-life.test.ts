import assert from "node:assert/strict";
import { test } from "node:test";

import { RECORD_OBJECTS, personName, recordHref, recordLifePath, recordName, recordNoun } from "./record-life.ts";

const customer = { object: RECORD_OBJECTS.customer, id: "customer_01kc54x3swfmn9p7jcbnq7z2mv" };

test("a record's address in the API is its object's and its ID's, and what's under it", () => {
  assert.equal(
    recordLifePath("workspace_1", customer),
    "/workspaces/workspace_1/objects/customers.customer/records/customer_01kc54x3swfmn9p7jcbnq7z2mv",
  );
  assert.equal(
    recordLifePath("workspace_1", customer, "tags", "tag_1"),
    "/workspaces/workspace_1/objects/customers.customer/records/customer_01kc54x3swfmn9p7jcbnq7z2mv/tags/tag_1",
  );
  assert.equal(recordLifePath("w", { object: "a/b", id: "x y" }), "/workspaces/w/objects/a%2Fb/records/x%20y");
});

test("each object the app knows has its page; one it doesn't has none", () => {
  assert.equal(recordHref("acme", customer), `/acme/customers/${customer.id}`);
  assert.equal(recordHref("acme", { object: RECORD_OBJECTS.contact, id: "contact_1" }), "/acme/contacts/contact_1");
  assert.equal(recordHref("acme", { object: RECORD_OBJECTS.job, id: "job_1" }), "/acme/jobs/job_1");
  assert.equal(recordHref("acme", { object: RECORD_OBJECTS.deal, id: "deal_1" }), "/acme/sales/deals/deal_1");
  assert.equal(recordHref("acme", { object: "custom.thing", id: "x" }), undefined);
  assert.equal(recordHref("acme", { object: "constructor", id: "x" }), undefined);
});

test("a record reads as its name, or as what it is", () => {
  assert.equal(recordName({ ...customer, name: " Avery Home " }), "Avery Home");
  assert.equal(recordName({ ...customer, name: "" }), "A customer");
  assert.equal(recordName({ object: "custom.thing", id: "x" }), "A record");
  assert.equal(recordNoun(RECORD_OBJECTS.job), "job");
});

test("a person reads as their name, someone gone as no longer here", () => {
  const people = new Map([["user_1", { id: "user_1", name: "Avery Stone" }]]);
  assert.equal(personName(people, "user_1"), "Avery Stone");
  assert.equal(personName(people, "user_2"), "Someone no longer here");
  assert.equal(personName(people, null), "Someone");
});
