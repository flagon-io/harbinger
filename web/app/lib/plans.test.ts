import assert from "node:assert/strict";
import { test } from "node:test";

import type { PlanChoice } from "./api.ts";
import { cardLabel, chosenPlan, complimentaryNote, planCard, planLabel, waitingForCard } from "./plans.ts";

const free: PlanChoice = { id: "free", available: true, needs_payment_method: false };
const payg: PlanChoice = { id: "pay_as_you_go", available: true, needs_payment_method: true };
const freeTaken: PlanChoice = { ...free, available: false, reason: "You own a Free workspace already: acme." };

test("each card says its price and key numbers, from the shared catalog", () => {
  const f = planCard("free");
  assert.equal(f.name, "Free");
  assert.equal(f.price, "$0");
  assert.deepEqual(f.facts, ["Up to 3 members", "10 API requests a second"]);
  const p = planCard("pay_as_you_go");
  assert.equal(p.name, "Pay as you go");
  assert.equal(p.price, "$25");
  assert.deepEqual(p.facts, ["Unlimited members", "100 API requests a second", "A $100 spend cap to start"]);
});

test("the address chooses a plan when it's open to you, else the first open one", () => {
  assert.equal(chosenPlan([free, payg], undefined), "free");
  assert.equal(chosenPlan([free, payg], "pay-as-you-go"), "pay_as_you_go");
  assert.equal(chosenPlan([free, payg], "free"), "free");
  // Only the address's own names: never the API's, never anything else.
  assert.equal(chosenPlan([free, payg], "pay_as_you_go"), "free");
  assert.equal(chosenPlan([free, payg], ["pay-as-you-go"]), "free");
  // Free taken: Pay as you go, whatever the address says.
  assert.equal(chosenPlan([freeTaken, payg], "free"), "pay_as_you_go");
  assert.equal(chosenPlan([freeTaken, payg], undefined), "pay_as_you_go");
  // No billing: no plan at all.
  assert.equal(chosenPlan([], "free"), null);
});

test("a plan is said in a few words, complimentary and waiting included", () => {
  assert.equal(planLabel({ id: "free", status: "active" }), "Free");
  assert.equal(planLabel({ id: "pay_as_you_go", status: "active" }), "Pay as you go");
  assert.equal(planLabel({ id: "pay_as_you_go", status: "pending" }), "Pay as you go: add a card to start");
  assert.equal(planLabel({ id: "free", status: "active", complimentary: "unlimited" }), "Unlimited, complimentary");
  assert.equal(
    planLabel({ id: "free", status: "active", complimentary: "pay_as_you_go" }),
    "Pay as you go, complimentary",
  );
});

test("owners are told what a grant gives and until when, in UTC, or that it has no end", () => {
  assert.equal(complimentaryNote({ id: "free", status: "active" }), null);
  assert.equal(
    complimentaryNote({
      id: "free",
      status: "active",
      complimentary: "unlimited",
      complimentary_ends_at: "2027-06-30T00:00:00Z",
    }),
    "Unlimited, complimentary from this install's operators, until 30 June 2027. Nothing is billed while it lasts.",
  );
  assert.equal(
    complimentaryNote({ id: "pay_as_you_go", status: "active", complimentary: "pay_as_you_go" }),
    "Pay as you go's capacity, complimentary from this install's operators, with no end date. Nothing is billed while it lasts.",
  );
  // The month's end stands in where the plan carries none.
  assert.match(
    complimentaryNote({ id: "free", status: "active", complimentary: "unlimited" }, "2027-01-12T23:30:00Z") ?? "",
    /until 12 January 2027\./,
  );
});

test("only a pending plan with nothing granted is waiting for a card", () => {
  assert.equal(waitingForCard(undefined), false);
  assert.equal(waitingForCard({ id: "free", status: "active" }), false);
  assert.equal(waitingForCard({ id: "pay_as_you_go", status: "pending" }), true);
  assert.equal(waitingForCard({ id: "pay_as_you_go", status: "pending", complimentary: "unlimited" }), false);
});

test("a card is its brand and last four", () => {
  assert.equal(cardLabel("visa", "4242"), "Visa ending in 4242");
  assert.equal(cardLabel("amex", "0005"), "American Express ending in 0005");
  assert.equal(cardLabel("link", ""), "Link");
  assert.equal(cardLabel("", ""), "Card");
});
