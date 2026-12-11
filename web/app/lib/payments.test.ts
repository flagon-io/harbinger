import assert from "node:assert/strict";
import { test } from "node:test";

import {
  accountSteps,
  methodDescription,
  methodExpired,
  methodExpiry,
  providerLabel,
  STRIPE_WEBHOOK_EVENTS,
  stripeKeyErrors,
} from "./payments.ts";

test("a payment account's Test becomes the steps every connection's Test shows", () => {
  const steps = accountSteps({
    passed: false,
    summary: "The payment provider's account doesn't work yet: see the step that failed.",
    at: "2026-12-10T15:04:05Z",
    steps: [
      { name: "The keys work", status: "passed", detail: "" },
      { name: "The webhook is set", status: "failed", detail: "Add the webhook's signing secret." },
      { name: "A test charge", status: "skipped", detail: "" },
    ],
  });
  assert.deepEqual(steps, [
    { id: "step-0", title: "The keys work", status: "passed", message: "Passed." },
    { id: "step-1", title: "The webhook is set", status: "failed", message: "Add the webhook's signing secret." },
    { id: "step-2", title: "A test charge", status: "skipped", message: "" },
  ]);
});

test("only Stripe's test keys connect, each of its own kind, the webhook's secret optional", () => {
  const good = { secret_key: "sk_test_51Example", publishable_key: "pk_test_51Example", webhook_secret: "" };
  assert.deepEqual(stripeKeyErrors(good), {});
  assert.deepEqual(stripeKeyErrors({ ...good, secret_key: "rk_test_51Example", webhook_secret: "whsec_x" }), {});
  assert.deepEqual(
    Object.keys(stripeKeyErrors({ secret_key: "sk_live_1", publishable_key: "pk_live_1", webhook_secret: "x" })),
    ["secret_key", "publishable_key", "webhook_secret"],
  );
  assert.match(stripeKeyErrors({ ...good, secret_key: "pk_test_1" }).secret_key, /sk_test_/);
  assert.deepEqual(Object.keys(stripeKeyErrors({ secret_key: "", publishable_key: "", webhook_secret: "" })), [
    "secret_key",
    "publishable_key",
  ]);
  // Changing only the webhook's secret: the keys may be left blank.
  assert.deepEqual(
    stripeKeyErrors({ secret_key: "", publishable_key: "", webhook_secret: "whsec_1" }, { secretRequired: false }),
    {},
  );
  assert.deepEqual(STRIPE_WEBHOOK_EVENTS, [
    "payment_intent.succeeded",
    "payment_intent.payment_failed",
    "setup_intent.succeeded",
    "payment_method.detached",
  ]);
});

test("a method on file reads as its kind and a card's expiry", () => {
  const card = {
    id: "paymethod_a",
    customer_id: "customer_a",
    kind: "card" as const,
    label: "Visa ending 4242",
    brand: "visa",
    last4: "4242",
    exp_month: 3,
    exp_year: 2030,
    bank_name: "",
    is_default: true,
    version: 1,
    created_at: "2026-12-10T15:04:05Z",
  };
  assert.equal(methodExpiry(card), "Expires 03/2030");
  assert.equal(methodDescription(card), "Card · Expires 03/2030");
  assert.equal(methodExpired(card, "2030-03"), false);
  assert.equal(methodExpired(card, "2030-04"), true);
  const bank = { ...card, kind: "bank" as const, exp_month: null, exp_year: null, bank_name: "Example Bank" };
  assert.equal(methodDescription(bank), "Bank account at Example Bank");
  assert.equal(methodExpired(bank, "2099-01"), false);
  assert.equal(providerLabel("stripe"), "Stripe");
  assert.equal(providerLabel("test"), "Test provider");
});
