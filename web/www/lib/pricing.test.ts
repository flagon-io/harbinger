import assert from "node:assert/strict";
import { test } from "node:test";

import { catalogLimit } from "@harbinger/config/pricing";

import {
  compactCount,
  examples,
  exampleCost,
  freeAllowance,
  freeMemberCap,
  markupLabel,
  markups,
  meterCost,
  meters,
  monthlyCost,
  monthlyMinimumUsd,
  packages,
  planDifferences,
  plans,
  securityFeatures,
  usageCost,
  defaultSpendCapUsd,
  rateLabel,
  startOn,
} from "./pricing.ts";

const meter = (id: string) => {
  const m = meters.find((x) => x.id === id);
  assert.ok(m, id);
  return m;
};

test("every free allowance says how much, audit history and a taste of AI included", () => {
  for (const a of freeAllowance) {
    assert.ok(a.name.trim() && a.amount.trim(), a.name);
  }
});

test("the free allowance is the catalog's, as the page says it", () => {
  assert.deepEqual(freeAllowance, [
    { name: "Records", amount: "25k" },
    { name: "File storage", amount: "1 GB" },
    { name: "API and MCP requests", amount: "250k a month" },
    { name: "Automation runs", amount: "1k a month" },
    { name: "Notification email", amount: "1k a month" },
    { name: "Audit log history", amount: "90 days" },
    { name: "AI", amount: "$0.50 of model cost a month" },
    { name: "Envelopes for signature", amount: "25 a month" },
  ]);
  assert.equal(freeAllowance[0].amount, compactCount(meter("records").free));
  assert.equal(freeAllowance[2].amount, `${compactCount(meter("requests").free)} a month`);
  assert.equal(freeAllowance[5].amount, `${catalogLimit("audit_history_days", "free")} days`);
});

test("a count reads short: thousands as k, millions as M", () => {
  assert.equal(compactCount(500), "500");
  assert.equal(compactCount(1_000), "1k");
  assert.equal(compactCount(25_000), "25k");
  assert.equal(compactCount(2_500_000), "2.5M");
});

test("the minimum and markups are the ones we print", () => {
  assert.equal(monthlyMinimumUsd, 25);
  assert.equal(defaultSpendCapUsd, 100);
  assert.deepEqual(markups.platform, [2.5, 2, 1.6]);
  assert.equal(markups.passThrough, 0.4);
  assert.equal(markupLabel("platform"), "2.5× our cost, stepping down to 2× and 1.6× at volume");
  assert.equal(markupLabel("passThrough"), "Our cost plus 40%");
});

test("every meter's tiers end open-ended, get cheaper, and step at its volume", () => {
  for (const m of meters) {
    assert.ok(m.unit.trim(), `${m.id} has a unit`);
    m.tiers.forEach((tier, i) => {
      assert.equal(tier.upTo === null, i === m.tiers.length - 1, `${m.id}: only the last tier is open-ended`);
      assert.ok(tier.range.trim(), `${m.id}: every tier says its range`);
      if (i > 0) {
        assert.ok(tier.rate < m.tiers[i - 1].rate, `${m.id}: each tier is cheaper than the one before`);
        assert.ok(tier.upTo === null || tier.upTo > m.tiers[i - 1].upTo!, `${m.id}: tiers rise`);
      }
    });
  }
});

test("the rates are the published ones", () => {
  const rates = (id: string) => meter(id).tiers.map((t) => rateLabel(t.rate));
  assert.deepEqual(rates("requests"), ["$6.00", "$5.00", "$4.00"]);
  assert.deepEqual(rates("records"), ["$0.05", "$0.04", "$0.03"]);
  assert.deepEqual(rates("storage"), ["$0.05", "$0.04", "$0.03"]);
  assert.deepEqual(rates("runs"), ["$1.25", "$1.00", "$0.80"]);
  assert.deepEqual(rates("audit"), ["$1.00", "$0.80", "$0.60"]);
  assert.deepEqual(rates("email"), ["$1.00", "$0.80", "$0.65"]);
  assert.deepEqual(rates("ai"), ["$1.40"]);
  assert.deepEqual(rates("envelopes"), ["$0.50"]);
  assert.equal(meter("envelopes").markup, "platform");
  assert.equal(meter("email").markup, "passThrough");
  assert.equal(meter("ai").markup, "passThrough");
});

test("usage within the free allowance costs nothing", () => {
  for (const m of meters) {
    assert.equal(meterCost(m, m.free), 0, m.id);
  }
});

test("usage past the allowance is billed graduated, each tier at its own rate", () => {
  // 250k free, then 10M at $6 and 5M more at $5.
  assert.equal(meterCost(meter("requests"), 250_000 + 15_000_000), 10 * 6 + 5 * 5);
  // 1k free, then 100k at $1 and 50k at $0.80.
  assert.equal(meterCost(meter("email"), 1_000 + 150_000), 100 + 50 * 0.8);
  // $0.50 free, then cost plus 40%.
  assert.ok(Math.abs(meterCost(meter("ai"), 10.5) - 14) < 1e-9);
  assert.equal(usageCost({}), 0);
  assert.equal(monthlyCost({}), monthlyMinimumUsd);
});

test("a pay-as-you-go month is its usage or the minimum, whichever is more, never both", () => {
  // 1k emails free, then $1 a thousand: $10 of usage pays $25, $80 pays $80.
  assert.equal(monthlyCost({ email: 11_000 }), 25);
  assert.equal(monthlyCost({ email: 81_000 }), 80);
});

test("the worked examples come to $25 (inside the minimum), about $50 and about $375", () => {
  assert.deepEqual(examples.map(exampleCost), [25, 50, 375]);
  assert.ok(usageCost(examples[0].usage) < monthlyMinimumUsd, "the small team uses less than its credit");
});

test("there are two plans, Free and pay as you go, and only pay as you go bills or needs a card", () => {
  assert.deepEqual(
    plans.map((p) => [p.id, p.name, p.minimumUsd, p.needsCard, p.pastAllowance]),
    [
      ["free", "Free", 0, false, "pauses"],
      ["payg", "Pay as you go", monthlyMinimumUsd, true, "billed"],
    ],
  );
  for (const p of plans) {
    assert.ok(p.points.length > 0 && p.start.label.trim(), p.id);
  }
  assert.deepEqual(
    plans.map((p) => [p.price, p.priceNote, p.priceMeans]),
    [
      ["$0", "a month", "Nothing is ever billed"],
      ["$25", "a month", "All of it usage credit"],
    ],
  );
  assert.ok(plans[0].points.includes("No card"));
  assert.ok(plans[1].points.includes("$25 or your usage, whichever is more, never both"));
  assert.ok(plans[1].points.includes(`A $${defaultSpendCapUsd} spend cap from the start, yours to change`));
});

test("each plan starts at sign-up, then a new workspace with it chosen, as the app's address names it", () => {
  assert.equal(startOn("free"), "/signup?return_to=%2Fnew%3Fplan%3Dfree");
  assert.deepEqual(
    plans.map((p) => p.start.path),
    ["/signup?return_to=%2Fnew%3Fplan%3Dfree", "/signup?return_to=%2Fnew%3Fplan%3Dpay-as-you-go"],
  );
});

test("the plans differ in capacity and care, and each difference says what both plans get", () => {
  assert.deepEqual(
    planDifferences.map((d) => d.name),
    [
      "Members",
      "Past the allowance",
      "Audit log history",
      "API and MCP rate limit",
      "Automations running at once",
      "Backups",
      "Support",
    ],
  );
  for (const d of planDifferences) {
    assert.ok(d.free.trim() && d.payg.trim() && d.free !== d.payg, d.name);
  }
  const row = (name: string) => planDifferences.find((d) => d.name === name);
  assert.deepEqual(row("API and MCP rate limit"), {
    name: "API and MCP rate limit",
    free: `${catalogLimit("requests_per_second", "free")} requests a second`,
    payg: `${catalogLimit("requests_per_second", "pay_as_you_go")} a second, more on request`,
  });
  assert.deepEqual(row("Automations running at once"), { name: "Automations running at once", free: "2", payg: "20" });
  assert.equal(row("Backups")?.free, "Daily, restore from the last 7 days");
});

test("Free is capped at three members, and pay as you go has no cap and no seats", () => {
  assert.equal(freeMemberCap, 3);
  assert.deepEqual(
    plans.map((p) => [p.id, p.members]),
    [
      ["free", 3],
      ["payg", null],
    ],
  );
  assert.ok(plans[0].points.includes("Up to 3 members"));
  assert.ok(!plans[0].points.some((p) => /unlimited/i.test(p)), "Free never claims unlimited members");
  assert.ok(plans[1].points.includes("Unlimited members, never per seat"));
  assert.deepEqual(planDifferences[0], { name: "Members", free: "Up to 3", payg: "Unlimited, never per seat" });
});

test("every security feature is named, so the page can promise them all on every plan", () => {
  for (const f of [
    "single sign-on",
    "SAML",
    "two-factor authentication",
    "SCIM",
    "roles",
    "approvals",
    "the audit log",
  ]) {
    assert.ok(securityFeatures.includes(f), f);
  }
});

test("packages sell service and commitments, and print no price until one is set", () => {
  assert.deepEqual(
    packages.map((p) => p.id),
    ["support", "assurance", "retention"],
  );
  for (const p of packages) {
    assert.ok(p.summary.trim() && p.includes.length > 0, p.id);
    assert.ok(!/\$\d/.test([p.summary, ...p.includes, p.status].join(" ")), `${p.id} prints no price`);
  }
});
