import assert from "node:assert/strict";
import { test } from "node:test";

import {
  acceptanceBody,
  acceptedFrom,
  canRevise,
  canSendAgain,
  emptyLine,
  everyOf,
  everyRule,
  filtered,
  formatRecurring,
  isDraft,
  isQuoteId,
  isQuoteToken,
  lineDraftOf,
  MAX_QUOTE_SIGNATURE,
  publicStatusLabel,
  type Quote,
  quoteBody,
  type QuoteDraft,
  quoteDraftOf,
  type QuoteLine,
  quoteLinkPath,
  quoteNumber,
  quotePatch,
  quotePath,
  quotesFilter,
  quotesPath,
  quotesQuery,
  recurrenceSummary,
  statusLabel,
  statusTone,
  totalsLine,
} from "./quotes.ts";

const workspace = "workspace_01kc54x3swfmn9p7jcbnq7z2mv";
const quoteId = "quote_01kc54x3swfmn9p7jcbnq7z2mv";
const item = "item_01kc54x3swfmn9p7jcbnq7z2mv";
const other = "item_01kc54x3swfmn9p7jcbnq7z2mw";
const customer = "customer_01kc54x3swfmn9p7jcbnq7z2mv";
const place = "place_01kc54x3swfmn9p7jcbnq7z2mv";
const contact = "contact_01kc54x3swfmn9p7jcbnq7z2mv";
const items = new Map([
  [item, { currency: "USD", per: "each" }],
  [other, { currency: "USD", per: "hour" }],
]);

const line: QuoteLine = {
  id: "quoteline_01kc54x3swfmn9p7jcbnq7z2mv",
  item_id: item,
  name: "Lawn care",
  description: "",
  kind: "service",
  billing: "recurring",
  quantity: { value: "1", unit: "each" },
  unit_price: { amount: "4500", currency: "USD", per: "each" },
  amount: { amount: 4500, currency: "USD" },
  tax_behavior: "exclusive",
  tax_code: "",
  duration: 2700,
  recurrence: {
    rule: "FREQ=WEEKLY;INTERVAL=2",
    starts: "2027-01-05T09:00:00",
    zone: "America/New_York",
    exclusions: [],
    additions: [],
  },
  per: "visit",
  initial: { at: { local: "2027-01-02T10:00:00", zone: "America/New_York" }, price: { amount: 9500, currency: "USD" } },
  agreement_id: null,
};

const quote: Quote = {
  id: quoteId,
  number: null,
  revision: 1,
  supersedes_id: null,
  title: "Lawn care for spring",
  status: "draft",
  customer: { id: customer, name: "Example Co" },
  contact_id: null,
  place: { id: place, label: "Main office", address: { country: "US", lines: ["1 Example Way"] } },
  zone: "America/New_York",
  currency: "USD",
  expires_on: "2027-02-01",
  message: "",
  lines: [line],
  totals: { one_time: { amount: 0, currency: "USD" }, recurring: [{ amount: 4500, currency: "USD", per: "visit" }] },
  sent_at: null,
  sent_to: null,
  decided_at: null,
  decline_reason: null,
  void_reason: null,
  acceptance: null,
  job_id: null,
  fulfilment: null,
  fulfilment_error: null,
  version: 3,
  created_at: "2027-01-01T00:00:00Z",
  updated_at: "2027-01-01T00:00:00Z",
};

const draft = (more: Partial<QuoteDraft> = {}): QuoteDraft => ({
  title: "Spring cleanup",
  for: "customer",
  customer_id: customer,
  place_id: place,
  contact_id: "",
  expires_on: "",
  message: "",
  zone: "America/New_York",
  lines: [{ ...emptyLine(), item_id: item }],
  ...more,
});

test("every status has its words and its badge", () => {
  assert.equal(statusLabel("draft"), "Draft");
  assert.equal(statusLabel("superseded"), "Revised");
  assert.equal(statusLabel("someday"), "someday");
  assert.equal(statusTone("accepted"), "live");
  assert.equal(statusTone("sent"), "pending");
  assert.equal(statusTone("declined"), "failed");
  assert.equal(statusTone("void"), "settled");
  assert.equal(publicStatusLabel("open"), "Waiting for your answer");
  assert.equal(publicStatusLabel("withdrawn"), "Withdrawn");
});

test("a quote's number says its revision past the first, and a draft has none", () => {
  assert.equal(quoteNumber({ number: null, revision: 1 }), "Draft");
  assert.equal(quoteNumber({ number: null, revision: 2 }), "Draft, revision 2");
  assert.equal(quoteNumber({ number: 1042, revision: 1 }), "Quote 1042");
  assert.equal(quoteNumber({ number: "1042", revision: 3 }), "Quote 1042, revision 3");
});

test("an acceptance says where it came from: the address, and its place when the server placed it", () => {
  assert.equal(acceptedFrom({ ip_address: null, ip_location: null }), "Unknown");
  assert.equal(acceptedFrom({ ip_address: "203.0.113.7", ip_location: null }), "203.0.113.7");
  assert.equal(
    acceptedFrom({
      ip_address: "203.0.113.7",
      ip_location: { country: "US", region: "California", city: "San Francisco" },
    }),
    "203.0.113.7, near San Francisco, California, US",
  );
  assert.equal(
    acceptedFrom({ ip_address: "2001:db8::1", ip_location: { country: "NZ", region: null, city: null } }),
    "2001:db8::1, near NZ",
  );
});

test("what can be done follows the status", () => {
  assert.ok(isDraft("draft"));
  assert.ok(!isDraft("sent"));
  assert.ok(canSendAgain("sent"));
  assert.ok(!canSendAgain("accepted"));
  for (const s of ["sent", "declined", "expired"]) assert.ok(canRevise(s), s);
  for (const s of ["draft", "accepted", "void", "superseded"]) assert.ok(!canRevise(s), s);
});

test("the list's filters take a status it knows and q, and make the query", () => {
  assert.deepEqual(quotesFilter({}), {});
  assert.deepEqual(quotesFilter({ status: "sent", q: "  lawn " }), { status: "sent", q: "lawn" });
  assert.deepEqual(quotesFilter({ status: "nope", q: ["a", "b"] }), {});
  assert.equal(quotesFilter({ q: "x".repeat(300) }).q?.length, 200);
  assert.ok(filtered({ status: "draft" }));
  assert.ok(!filtered({}));
  assert.equal(quotesQuery({}), "");
  assert.equal(quotesQuery({ status: "sent", q: "a b" }, "c1"), "?status=sent&q=a+b&cursor=c1");
});

test("paths name the workspace, the quote and what's under it, escaped", () => {
  assert.equal(quotesPath(workspace), `/workspaces/${workspace}/quotes`);
  assert.equal(quotesPath(workspace, quoteId), `/workspaces/${workspace}/quotes/${quoteId}`);
  assert.equal(quotePath(workspace, quoteId, "deliveries"), `/workspaces/${workspace}/quotes/${quoteId}/deliveries`);
  assert.equal(quoteLinkPath("abc_DEF-123", "acceptances"), "/quote-links/abc_DEF-123/acceptances");
  assert.equal(quoteLinkPath("a/b"), "/quote-links/a%2Fb");
});

test("a link's token and a quote's ID are checked before asking", () => {
  assert.ok(isQuoteToken("abcdefghijklmnopqrstuvwxyz_-0123"));
  assert.ok(!isQuoteToken("short"));
  assert.ok(!isQuoteToken("has a space in it, and more"));
  assert.ok(!isQuoteToken("../../../../etc/passwd/xxxx"));
  assert.ok(isQuoteId(quoteId));
  assert.ok(!isQuoteId("job_01kc54x3swfmn9p7jcbnq7z2mv"));
});

test("totals read as once, then what recurs", () => {
  assert.equal(totalsLine(quote.totals), "$45.00 a visit");
  assert.equal(
    totalsLine({
      one_time: { amount: 12500, currency: "USD" },
      recurring: [{ amount: 12000, currency: "USD", per: "P1M" }],
    }),
    "$125.00 now, then $120.00 a month",
  );
  assert.equal(totalsLine({ one_time: { amount: 12500, currency: "USD" }, recurring: [] }), "$125.00");
  assert.equal(totalsLine({ one_time: { amount: 0, currency: "USD" }, recurring: [] }), "Nothing yet");
  assert.equal(formatRecurring({ amount: 4500, currency: "USD", per: "visit" }), "$45.00 a visit");
});

test("a schedule reads in words, from its first visit, in its zone", () => {
  assert.equal(recurrenceSummary(line.recurrence!), "Every 2 weeks, from Jan 5, 2027, 9:00 AM (America/New York)");
});

test("every so many weeks or months is a rule, and back", () => {
  assert.equal(everyRule({ every: 1, unit: "week" }), "FREQ=WEEKLY");
  assert.equal(everyRule({ every: 3, unit: "month" }), "FREQ=MONTHLY;INTERVAL=3");
  assert.deepEqual(everyOf("FREQ=WEEKLY;INTERVAL=2"), { every: 2, unit: "week" });
  assert.deepEqual(everyOf("FREQ=MONTHLY"), { every: 1, unit: "month" });
  assert.equal(everyOf("FREQ=WEEKLY;BYDAY=MO"), null);
});

test("a quote's body: a customer and place, one-time lines with a quantity and a price typed", () => {
  const res = quoteBody(
    draft({
      expires_on: "2027-02-01",
      message: " Thanks ",
      lines: [{ ...emptyLine(), item_id: other, quantity: "2.5", price: "95.50" }],
    }),
    items,
  );
  assert.deepEqual(res, {
    ok: true,
    body: {
      title: "Spring cleanup",
      customer_id: customer,
      place_id: place,
      expires_on: "2027-02-01",
      message: "Thanks",
      lines: [
        {
          item_id: other,
          billing: "one_time",
          quantity: "2.5",
          unit_price: { amount: "9550", currency: "USD", per: "hour" },
        },
      ],
    },
  });
});

test("a quote's body for a contact names only the contact", () => {
  const res = quoteBody(
    draft({ for: "contact", customer_id: "", place_id: "", contact_id: contact, lines: [] }),
    items,
  );
  assert.ok(res.ok);
  assert.deepEqual(res.body, { title: "Spring cleanup", contact_id: contact, lines: [] });
});

test("a recurring line has its schedule in the quote's zone, what it's per, and a first visit apart", () => {
  const res = quoteBody(
    draft({
      lines: [
        {
          ...emptyLine(),
          item_id: item,
          billing: "recurring",
          every: "2",
          unit: "week",
          first_day: "2027-01-05",
          first_time: "09:00",
          per: "visit",
          initial: true,
          initial_day: "2027-01-02",
          initial_time: "10:00",
          initial_price: "95",
        },
      ],
    }),
    items,
  );
  assert.ok(res.ok);
  assert.equal(res.body.zone, "America/New_York");
  assert.deepEqual(res.body.lines[0], {
    item_id: item,
    billing: "recurring",
    quantity: "1",
    recurrence: {
      rule: "FREQ=WEEKLY;INTERVAL=2",
      starts: "2027-01-05T09:00:00",
      zone: "America/New_York",
      exclusions: [],
      additions: [],
    },
    per: "visit",
    initial: {
      at: { local: "2027-01-02T10:00:00", zone: "America/New_York" },
      price: { amount: 9500, currency: "USD" },
    },
  });
});

test("what's wrong with the form is said on its field, by the API's name", () => {
  const res = quoteBody(
    draft({
      title: " ",
      customer_id: "",
      expires_on: "2027-02-30",
      zone: "",
      lines: [
        { ...emptyLine() },
        { ...emptyLine(), item_id: item, quantity: "0", price: "abc" },
        { ...emptyLine(), item_id: item, billing: "recurring", every: "0", initial: true },
      ],
    }),
    items,
  );
  assert.deepEqual(res, {
    ok: false,
    errors: {
      title: "Say what the quote is for.",
      customer_id: "Choose who it's for.",
      expires_on: "Choose a day.",
      zone: "Choose a time zone, such as America/New_York.",
      "lines.0.item_id": "Choose an item.",
      "lines.1.quantity": "Enter how many, more than zero, such as 1 or 2.5.",
      "lines.1.unit_price": "Enter a price in numbers, such as 45 or 1250.00.",
      "lines.2.recurrence": "Repeat every 1 to 52 weeks or months.",
      "lines.2.recurrence.starts": "Choose the first regular visit's day.",
      "lines.2.initial.at": "Choose the first visit's day and time.",
    },
  });
});

test("a draft is shown again as it was, and sent back unchanged is no change", () => {
  const d = quoteDraftOf(quote);
  assert.equal(d.for, "customer");
  assert.deepEqual(lineDraftOf(line), {
    item_id: item,
    quantity: "1",
    price: "45.00",
    description: "",
    billing: "recurring",
    every: "2",
    unit: "week",
    first_day: "2027-01-05",
    first_time: "09:00",
    per: "visit",
    initial: true,
    initial_day: "2027-01-02",
    initial_time: "10:00",
    initial_price: "95.00",
  });
  const res = quoteBody(d, items);
  assert.ok(res.ok);
  assert.deepEqual(quotePatch(quote, res.body), {});
});

test("a change sends only what differs, a cleared field null, and every line when one changed", () => {
  const d = quoteDraftOf(quote);
  d.title = "Lawn care, all year";
  d.expires_on = "";
  d.message = "See you soon";
  d.lines = [
    { ...d.lines[0], quantity: "2" },
    { ...emptyLine(), item_id: other },
  ];
  const res = quoteBody(d, items);
  assert.ok(res.ok);
  const patch = quotePatch(quote, res.body);
  assert.equal(patch.title, "Lawn care, all year");
  assert.equal(patch.expires_on, null);
  assert.equal(patch.message, "See you soon");
  assert.ok(!("customer_id" in patch));
  const lines = patch.lines as Record<string, unknown>[];
  assert.equal(lines.length, 2);
  assert.equal(lines[0].id, line.id);
  assert.equal(lines[0].quantity, "2");
  assert.ok(!("id" in lines[1]));
});

test("a change from a customer to a contact clears the customer and its place", () => {
  const d = { ...quoteDraftOf(quote), for: "contact" as const, contact_id: contact };
  const res = quoteBody(d, items);
  assert.ok(res.ok);
  const patch = quotePatch(quote, res.body);
  assert.equal(patch.customer_id, null);
  assert.equal(patch.place_id, null);
  assert.equal(patch.contact_id, contact);
});

test("accepting takes a name, a drawn signature and the consent ticked", () => {
  const signature = "data:image/png;base64,iVBORw0KGgo=";
  assert.deepEqual(acceptanceBody({ signed_name: " Sam Example ", signature, agreed: true, consent_version: "v1" }), {
    ok: true,
    body: { signed_name: "Sam Example", signature, consent_version: "v1" },
  });
  assert.deepEqual(acceptanceBody({ signed_name: "", signature: null, agreed: false, consent_version: "v1" }), {
    ok: false,
    errors: {
      signed_name: "Type your full name.",
      signature: "Sign in the box.",
      consent_version: "Tick the box to agree.",
    },
  });
  const big = `data:image/png;base64,${"A".repeat(MAX_QUOTE_SIGNATURE)}`;
  const res = acceptanceBody({ signed_name: "Sam", signature: big, agreed: true, consent_version: "v1" });
  assert.ok(!res.ok && res.errors.signature?.startsWith("That signature is too detailed"));
});
