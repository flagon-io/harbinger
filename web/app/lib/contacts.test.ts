import assert from "node:assert/strict";
import { test } from "node:test";

import {
  type Contact,
  byId,
  channelRows,
  contactFilter,
  contactLine,
  formatPhone,
  idsQuery,
  kindLabel,
  listQuery,
  normalizePhone,
  normalizeWebsite,
  siteName,
} from "./contacts.ts";

const person: Contact = {
  id: "contact_1",
  kind: "person",
  name: "Maya Okafor",
  title: "Operations lead",
  organization_id: "contact_2",
  website: null,
  emails: [{ address: "maya@example.com", label: "work" }],
  phones: [{ number: "+14155550123", label: null }],
  owner_id: null,
  version: 1,
  created_at: "2026-12-10T09:00:00Z",
  updated_at: "2026-12-10T09:00:00Z",
  deleted_at: null,
  created_by: null,
  updated_by: null,
};

test("a kind reads as a word, and one the app doesn't know as the API wrote it", () => {
  assert.equal(kindLabel("person"), "Person");
  assert.equal(kindLabel("organization"), "Organization");
  assert.equal(kindLabel("household"), "household");
  assert.equal(kindLabel("constructor"), "constructor");
});

test("a page's filters are its words, trimmed, and a kind it knows", () => {
  assert.deepEqual(contactFilter(undefined, undefined), {});
  assert.deepEqual(contactFilter("  maya ", "person"), { q: "maya", kind: "person" });
  assert.deepEqual(contactFilter(["a", "b"], "robot"), {});
  assert.equal(contactFilter("x".repeat(150), undefined).q?.length, 100);
});

test("a list's query carries each filter and the cursor only when it's there", () => {
  assert.equal(listQuery({}), "");
  assert.equal(listQuery({ q: "maya", kind: undefined }), "?q=maya");
  assert.equal(listQuery({ q: "a b&c" }, "x/y"), "?q=a+b%26c&cursor=x%2Fy");
});

test("records are fetched by ID once each, at most 100", () => {
  assert.equal(idsQuery([]), "");
  assert.equal(idsQuery([null, undefined]), "");
  assert.equal(idsQuery(["a", "b", "a", null]), "?id=a&id=b&limit=2");
  assert.equal(idsQuery(Array.from({ length: 150 }, (_, i) => `id${i}`)).match(/id=/g)?.length, 100);
  assert.equal(byId([{ id: "a", n: 1 }]).get("a")?.n, 1);
});

test("a phone number becomes E.164, or says what's wrong in words", () => {
  assert.deepEqual(normalizePhone("+1 (415) 555-0123"), { ok: true, value: "+14155550123" });
  assert.deepEqual(normalizePhone("0044 20 7946 0958"), { ok: true, value: "+442079460958" });
  assert.equal(normalizePhone("415 555 0123").ok, false);
  assert.equal(normalizePhone("+1 415 CALL NOW").ok, false);
  assert.equal(normalizePhone("+0123456789").ok, false);
  assert.equal(normalizePhone("+12345").ok, false);
  assert.equal(normalizePhone("+1234567890123456").ok, false);
});

test("a North American number is grouped; any other is shown as kept", () => {
  assert.equal(formatPhone("+14155550123"), "+1 415 555 0123");
  assert.equal(formatPhone("+442079460958"), "+442079460958");
});

test("a form's rows are its values and labels, empty rows left out", () => {
  assert.deepEqual(channelRows(["a@x.test", " ", " b@x.test "], ["work", "home", ""]), [
    { value: "a@x.test", label: "work" },
    { value: "b@x.test", label: null },
  ]);
  assert.deepEqual(channelRows([], []), []);
});

test("a contact's line says who they are and how to reach them", () => {
  assert.equal(contactLine(person, { name: "Brightwater" }), "Operations lead, Brightwater · maya@example.com");
  assert.equal(contactLine({ ...person, title: null }), "maya@example.com");
  assert.equal(contactLine({ ...person, title: null, organization_id: null, emails: [] }), "+1 415 555 0123");
  assert.equal(contactLine({ ...person, title: null, emails: [], phones: [] }), "Person");
  assert.equal(
    contactLine({ ...person, kind: "organization", title: null, website: "https://www.brightwater.test/" }),
    "brightwater.test · maya@example.com",
  );
});

test("a website is shown by its host and typed without its scheme", () => {
  assert.equal(siteName("https://www.example.com/about"), "example.com");
  assert.equal(siteName("not a url"), "not a url");
  assert.equal(normalizeWebsite("example.com"), "https://example.com");
  assert.equal(normalizeWebsite("http://example.com"), "http://example.com");
  assert.equal(normalizeWebsite("  "), "");
});
