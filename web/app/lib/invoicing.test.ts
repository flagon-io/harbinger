import assert from "node:assert/strict";
import { test } from "node:test";

import {
  AGING_BUCKETS,
  agingAmounts,
  batchBody,
  batchSentence,
  chargeFailure,
  creditBody,
  currentView,
  formatPercent,
  invoiceActions,
  invoicesFilter,
  invoicesQuery,
  invoiceStatusLabel,
  invoiceStatusVariant,
  isOverdue,
  lateFeeSentence,
  linesBody,
  minorInput,
  parseMinor,
  parseRetryDays,
  settingsPatch,
  taxRateBody,
  taxReasonLabel,
} from "./invoicing.ts";
import { formatAmount } from "./money.ts";

const usd = (amount: number) => ({ amount, currency: "USD" });

test("an invoice's status reads in words, and as a badge that says what's owed, settled or late", () => {
  assert.equal(invoiceStatusLabel("uncollectible"), "Written off");
  assert.equal(invoiceStatusLabel("draft"), "Draft");
  assert.equal(invoiceStatusLabel("someday"), "someday");
  assert.equal(invoiceStatusVariant("open"), "default");
  assert.equal(invoiceStatusVariant("paid"), "secondary");
  assert.equal(invoiceStatusVariant("draft"), "outline");
  assert.equal(invoiceStatusVariant("void"), "ghost");
  assert.equal(invoiceStatusVariant("uncollectible"), "destructive");
  assert.equal(invoiceStatusVariant("open", true), "destructive");
  assert.equal(isOverdue({ status: "open", due_on: "2026-12-09" }, "2026-12-10"), true);
  assert.equal(isOverdue({ status: "open", due_on: "2026-12-10" }, "2026-12-10"), false);
  assert.equal(isOverdue({ status: "paid", due_on: "2026-11-01" }, "2026-12-10"), false);
  assert.equal(isOverdue({ status: "open", due_on: null }, "2026-12-10"), false);
});

test("what an invoice's page offers follows where it stands", () => {
  const draft = invoiceActions({ status: "draft", balance: usd(1000), amount_paid: usd(0) });
  assert.deepEqual(draft, {
    issue: true,
    remove: true,
    recordPayment: false,
    charge: false,
    credit: false,
    void: false,
    writeOff: false,
  });
  const owed = invoiceActions({ status: "open", balance: usd(1000), amount_paid: usd(0) });
  assert.equal(owed.recordPayment && owed.charge && owed.credit && owed.void && owed.writeOff, true);
  assert.equal(owed.issue || owed.remove, false);
  // Part paid: it can't be voided, only written off.
  const part = invoiceActions({ status: "open", balance: usd(500), amount_paid: usd(500) });
  assert.equal(part.void, false);
  assert.equal(part.writeOff, true);
  const paid = invoiceActions({ status: "paid", balance: usd(0), amount_paid: usd(1000) });
  assert.deepEqual(Object.values(paid), [false, false, false, false, false, false, false]);
});

test("the aging buckets are labeled in order, each in its currency, then the total", () => {
  assert.deepEqual(
    AGING_BUCKETS.map((b) => b.label),
    ["Current", "1–30 days", "31–60 days", "61–90 days", "Over 90 days"],
  );
  const rows = agingAmounts({
    currency: "USD",
    current: 125000,
    days_1_30: 40000,
    days_31_60: 0,
    days_61_90: 12500,
    days_over_90: 0,
    total: 177500,
  });
  assert.deepEqual(
    rows.map((r) => [r.label, formatAmount(r.amount)]),
    [
      ["Current", "$1,250.00"],
      ["1–30 days", "$400.00"],
      ["31–60 days", "$0.00"],
      ["61–90 days", "$125.00"],
      ["Over 90 days", "$0.00"],
      ["Total", "$1,775.00"],
    ],
  );
});

test("the list's filters come from the page's address, and go back to the API as its query", () => {
  const f = invoicesFilter({ status: ["open", "nonsense", "open", "draft"], q: "  INV-00  ", overdue: "true" });
  assert.deepEqual(f, { status: ["open", "draft"], overdue: true, q: "INV-00" });
  assert.equal(invoicesQuery(f, "abc", 25), "?status=open&status=draft&overdue=true&q=INV-00&cursor=abc&limit=25");
  assert.equal(invoicesQuery(invoicesFilter({})), "");
  assert.equal(currentView(invoicesFilter({})), "all");
  assert.equal(currentView(invoicesFilter({ status: "paid" })), "paid");
  assert.equal(currentView(invoicesFilter({ overdue: "true" })), "overdue");
  assert.equal(currentView(invoicesFilter({ status: ["open", "paid"] })), undefined);
  assert.equal(invoicesFilter({ customer_id: "customer_x" }).customer, "customer_x");
});

test("money people type becomes whole minor units, exactly, and goes back the same way", () => {
  assert.deepEqual(parseMinor("45", "USD"), { ok: true, value: 4500 });
  assert.deepEqual(parseMinor("1,250.5", "USD"), { ok: true, value: 125050 });
  assert.deepEqual(parseMinor("1999", "JPY"), { ok: true, value: 1999 });
  assert.equal(parseMinor("4.505", "USD").ok, false);
  assert.equal(parseMinor("4.5", "JPY").ok, false);
  assert.equal(parseMinor("", "USD").ok, false);
  assert.equal(parseMinor("forty", "USD").ok, false);
  assert.equal(minorInput(4550, "USD"), "45.50");
  assert.equal(minorInput(5, "USD"), "0.05");
  assert.equal(minorInput(1999, "JPY"), "1999");
});

test("tax rates and reasons read in words", () => {
  assert.equal(formatPercent("8.2500"), "8.25%");
  assert.equal(formatPercent("0"), "0%");
  assert.equal(formatPercent("10"), "10%");
  assert.equal(formatPercent(null), "None");
  assert.equal(taxReasonLabel("not_registered"), "No rate on file");
  assert.equal(taxReasonLabel("zero_rated"), "Zero rated");
});

test("a failed charge says why, and whether trying again may work", () => {
  assert.equal(
    chargeFailure({ failure_code: "insufficient_funds", decline: "soft" }),
    "Insufficient funds: trying again later may work",
  );
  assert.equal(
    chargeFailure({ failure_code: "expired_card", decline: "hard" }),
    "Expired card: it needs another payment method",
  );
  assert.equal(chargeFailure({ failure_code: "", decline: "" }), "");
});

test("a new invoice's lines: an item takes its unit and price, a line written in needs both, empty ones are left out", () => {
  const items = [{ id: "item_a", unit_price: { amount: "12500", currency: "USD", per: "hour" } }];
  const ok = linesBody(
    [
      { key: 0, item_id: "item_a", description: "", quantity: "2.5", unit_price: "" },
      { key: 1, item_id: "", description: "Parts", quantity: "", unit_price: "19.99" },
      { key: 2, item_id: "", description: "", quantity: "", unit_price: "" },
    ],
    "USD",
    items,
  );
  assert.deepEqual(ok, {
    ok: true,
    lines: [
      { item_id: "item_a", quantity: { value: "2.5", unit: "hour" } },
      {
        description: "Parts",
        quantity: { value: "1", unit: "each" },
        unit_price: { amount: "1999", currency: "USD", per: "each" },
      },
    ],
  });
  const bad = linesBody([{ key: 0, item_id: "", description: "", quantity: "0", unit_price: "abc" }], "USD", items);
  assert.deepEqual(bad, {
    ok: false,
    errors: {
      "lines.0.quantity": "Enter how many, such as 1 or 2.5.",
      "lines.0.description": "Say what it's for.",
      "lines.0.unit_price": "Enter a price, such as 45.00.",
    },
  });
  assert.deepEqual(linesBody([], "USD", items), {
    ok: false,
    errors: { lines: "Add a line: an item from the catalog, or one written in." },
  });
});

test("a credit note credits a whole line without an amount, part of one with it, never more than the line", () => {
  const choices = [
    { invoice_line_id: "invline_a", chosen: true, amount: "100.00", max: 10000 },
    { invoice_line_id: "invline_b", chosen: true, amount: "25", max: 5000 },
    { invoice_line_id: "invline_c", chosen: false, amount: "", max: 5000 },
  ];
  assert.deepEqual(creditBody(choices, "USD"), {
    ok: true,
    lines: [{ invoice_line_id: "invline_a" }, { invoice_line_id: "invline_b", amount: 2500 }],
  });
  assert.deepEqual(creditBody([{ invoice_line_id: "invline_a", chosen: true, amount: "101", max: 10000 }], "USD"), {
    ok: false,
    errors: { invline_a: "At most 100.00." },
  });
  assert.deepEqual(creditBody([{ ...choices[2] }], "USD"), {
    ok: false,
    errors: { lines: "Choose a line to credit." },
  });
});

test("billing a span of work counts its last day, and the API's until is the day after", () => {
  assert.deepEqual(batchBody("2026-12-01", "2026-12-31", true), {
    ok: true,
    body: { source: "jobs", from: "2026-12-01", until: "2027-01-01", issue: true },
  });
  assert.deepEqual(batchBody("2026-12-10", "2026-12-01", false), {
    ok: false,
    errors: { until: "The last day can't be before the first." },
  });
  assert.equal(batchBody("", "2026-12-01", false).ok, false);
  assert.equal(
    batchSentence({ source: "jobs", created: ["invoice_a", "invoice_b"], skipped: 1, failures: ["x"] }),
    "2 invoices were made; 1 already invoiced or not billable; 1 couldn't be.",
  );
  assert.equal(batchSentence({ source: "jobs", created: [], skipped: 0, failures: [] }), "No invoices were made.");
});

test("invoicing settings: retry days, the late fee and its kind, as the API takes them", () => {
  assert.deepEqual(parseRetryDays("3, 7 14"), { ok: true, value: [3, 7, 14] });
  assert.deepEqual(parseRetryDays(""), { ok: true, value: [] });
  assert.equal(parseRetryDays("0").ok, false);
  assert.equal(parseRetryDays("1,2,3,4,5,6,7,8,9,10,11").ok, false);
  const fields = {
    number_prefix: "INV-",
    net_days: "30",
    autopay_retry_days: "3, 7, 14",
    late_fee_kind: "flat",
    late_fee_amount: "25",
    late_fee_percent: "",
    late_fee_after_days: "30",
    bill_agreements: true,
  };
  assert.deepEqual(settingsPatch(fields), {
    ok: true,
    patch: {
      number_prefix: "INV-",
      net_days: 30,
      autopay_retry_days: [3, 7, 14],
      late_fee: { kind: "flat", amount: 2500, percent: "0", after_days: 30 },
      bill_agreements: true,
    },
  });
  assert.deepEqual(settingsPatch({ ...fields, late_fee_kind: "percent", late_fee_percent: "abc", net_days: "400" }), {
    ok: false,
    errors: { net_days: "Whole days, 0 to 365.", "late_fee.percent": "A percent, such as 1.5." },
  });
  assert.equal(lateFeeSentence({ kind: "none", amount: 0, percent: "0", after_days: 30 }), "No late fee");
  assert.equal(
    lateFeeSentence({ kind: "percent", amount: 0, percent: "1.5", after_days: 1 }),
    "1.5% of the balance, 1 day past due",
  );
});

test("a tax rate: a country's code, its region's in capitals, and a percent", () => {
  assert.deepEqual(taxRateBody({ country: "us", region: "de", tax_code: "", percent: "0", label: " No sales tax " }), {
    ok: true,
    body: { country: "US", region: "DE", tax_code: "", percent: "0", label: "No sales tax" },
  });
  assert.deepEqual(taxRateBody({ country: "", region: "", tax_code: "", percent: "8.25%", label: "" }), {
    ok: false,
    errors: { country: "Choose a country.", percent: "A percent, such as 8.25, or 0 for none." },
  });
});
