// A workspace's payments, as the app shows them and builds what it sends (services/payments): its payment provider's
// account and that account's Test, its customers' payment methods on file and how one is added, and the payments
// taken. A card's or a bank account's details never pass through here: they're typed into the provider's own fields,
// and only a label and the last four digits come back. Kept free of Next.js and React so node --test runs it as it is.

import type { ConnectionStep } from "./connection-checks.ts";
import type { Amount } from "./money.ts";

export type Provider = "stripe" | "test";

/** One step of a payment account's Test. */
export type AccountTestStep = { name: string; status: "passed" | "failed" | "skipped"; detail: string };

/** A payment account's Test, step by step. */
export type AccountTest = { passed: boolean; summary: string; steps: AccountTestStep[]; at: string };

/** The workspace's account at its payment provider: its keys sealed, the secret's last four alone shown. */
export type PaymentAccount = {
  id: string;
  provider: Provider;
  mode: "test";
  publishable_key: string;
  secret_key_hint: string;
  webhook_url: string;
  webhook_secret_set: boolean;
  last_test: AccountTest | null;
  tested_at: string | null;
  version: number;
  created_at: string;
};

/** A test method the built-in test provider offers in place of hosted fields: each says how a payment from it ends. */
export type TestMethod = {
  name: string;
  label: string;
  kind: "card" | "bank";
  brand: string;
  last4: string;
  bank_name: string;
};

/** A payment method being added: what the provider's hosted fields load with, or the test methods to choose from. */
export type PaymentSetup = {
  id: string;
  customer_id: string;
  provider: Provider;
  publishable_key: string;
  client_secret: string;
  status: "open" | "completed";
  make_default: boolean;
  test_methods: TestMethod[];
  created_at: string;
};

/** A customer's card or bank account on file: never its number. */
export type CustomerPaymentMethod = {
  id: string;
  customer_id: string;
  kind: "card" | "bank";
  label: string;
  brand: string;
  last4: string;
  exp_month: number | null;
  exp_year: number | null;
  bank_name: string;
  is_default: boolean;
  version: number;
  created_at: string;
};

export type Refund = { id: string; amount: Amount; status: string; reason: string; created_at: string };

/** A payment taken from a customer's method on file. */
export type Payment = {
  id: string;
  customer_id: string;
  payment_method_id: string;
  method_kind: "card" | "bank";
  method_label: string;
  amount: Amount;
  amount_refunded: Amount;
  status: string;
  failure_code: string;
  decline: string;
  description: string;
  reference: string;
  refunds: Refund[];
  version: number;
  created_at: string;
  settled_at: string | null;
};

/** The provider's events its webhook endpoint subscribes to, as the provider names them. */
export const STRIPE_WEBHOOK_EVENTS = [
  "payment_intent.succeeded",
  "payment_intent.payment_failed",
  "setup_intent.succeeded",
  "payment_method.detached",
] as const;

const PROVIDER_LABEL: Record<string, string> = { stripe: "Stripe", test: "Test provider" };

/** A provider's name. */
export function providerLabel(provider: string): string {
  return Object.hasOwn(PROVIDER_LABEL, provider) ? PROVIDER_LABEL[provider] : provider;
}

/** A payment account's Test as the steps every connection's Test shows. */
export function accountSteps(test: AccountTest): ConnectionStep[] {
  return test.steps.map((s, i) => ({
    id: `step-${i}`,
    title: s.name,
    status: s.status,
    message: s.detail || (s.status === "passed" ? "Passed." : ""),
  }));
}

/** The keys the Stripe form sent, as typed. */
export type StripeKeys = { secret_key: string; publishable_key: string; webhook_secret: string };

/**
 * What's wrong with the Stripe keys typed, by field, before the API is asked: test keys only for now (sk_test_ or
 * rk_test_, and pk_test_), and the webhook's signing secret, which may come later, a whsec_ one.
 */
export function stripeKeyErrors(keys: StripeKeys, { secretRequired = true } = {}): Record<string, string> {
  const errors: Record<string, string> = {};
  const secret = keys.secret_key.trim();
  if (secret === "") {
    if (secretRequired) errors.secret_key = "Enter the secret key, from the Developers › API keys page.";
  } else if (/^(sk|rk)_live_/.test(secret)) {
    errors.secret_key = "That's a live key. Only test keys connect for now: sk_test_ or rk_test_.";
  } else if (!/^(sk|rk)_test_\S+$/.test(secret)) {
    errors.secret_key = "A test secret key starts sk_test_, or a restricted one rk_test_.";
  }
  const publishable = keys.publishable_key.trim();
  if (publishable === "") {
    if (secretRequired) errors.publishable_key = "Enter the publishable key, which starts pk_test_.";
  } else if (/^pk_live_/.test(publishable)) {
    errors.publishable_key = "That's a live key. Only test keys connect for now: pk_test_.";
  } else if (!/^pk_test_\S+$/.test(publishable)) {
    errors.publishable_key = "A test publishable key starts pk_test_.";
  }
  const webhook = keys.webhook_secret.trim();
  if (webhook !== "" && !/^whsec_\S+$/.test(webhook)) {
    errors.webhook_secret = "A webhook's signing secret starts whsec_.";
  }
  return errors;
}

/** A card's expiry, "Expires 12/2030", or nothing for a bank account. */
export function methodExpiry(m: Pick<CustomerPaymentMethod, "exp_month" | "exp_year">): string {
  if (!m.exp_month || !m.exp_year) return "";
  return `Expires ${String(m.exp_month).padStart(2, "0")}/${m.exp_year}`;
}

/** Whether a card has expired by the month given ("2026-12"). */
export function methodExpired(m: Pick<CustomerPaymentMethod, "exp_month" | "exp_year">, month: string): boolean {
  if (!m.exp_month || !m.exp_year) return false;
  return `${m.exp_year}-${String(m.exp_month).padStart(2, "0")}` < month;
}

/** A method on file in a line: its label, and a card's expiry. */
export function methodDescription(m: CustomerPaymentMethod): string {
  const kind = m.kind === "bank" ? (m.bank_name ? `Bank account at ${m.bank_name}` : "Bank account") : "Card";
  return [kind, methodExpiry(m)].filter(Boolean).join(" · ");
}
