"use server";

import { refresh } from "next/cache";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { CustomerBalance } from "@/lib/invoicing";
import type { CustomerPaymentMethod, PaymentSetup } from "@/lib/payments";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { patchHeaders, writeFailure, writeHeaders } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/write";

// A customer's billing changes: adding a payment method on file (a setup the provider's hosted fields complete, then
// the method put on file from it), making one the default, taking one off file, and turning autopay on or off. Every
// member may; the page is drawn again from the API once something changes. A card's or a bank account's details
// never pass through here: the provider's fields send them to the provider, and only the setup's ID comes back.

/**
 * Starts adding a payment method for a customer: what the provider's hosted fields load with (its publishable key and
 * the setup's client secret), or, with the test provider, the test methods to choose from.
 */
export async function startSetup(
  workspaceId: string,
  customerId: string,
  makeDefault: boolean,
  key: string,
): Promise<(ActionResult & { ok: false }) | { ok: true; setup: PaymentSetup }> {
  const res = await api<PaymentSetup>(
    "POST",
    apiPath(workspaceId, "customer-payment-setups"),
    { customer_id: customerId, make_default: makeDefault },
    writeHeaders(key),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  return { ok: true, setup: res.data };
}

/** Puts the method a setup completed on file: with the test provider, the test method chosen. */
export async function completeSetup(
  workspaceId: string,
  setupId: string,
  testMethod: string | undefined,
  key: string,
): Promise<ActionResult> {
  const res = await api<CustomerPaymentMethod>(
    "POST",
    apiPath(workspaceId, "customer-payment-methods"),
    { payment_setup_id: setupId, ...(testMethod ? { test_method: testMethod } : {}) },
    writeHeaders(key),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Makes a method on file the customer's default, against the version shown. */
export async function makeDefault(workspaceId: string, methodId: string, version: number): Promise<ActionResult> {
  const res = await api<CustomerPaymentMethod>(
    "PATCH",
    apiPath(workspaceId, "customer-payment-methods", methodId),
    { is_default: true },
    patchHeaders(null, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Takes a method off file. */
export async function removeMethod(workspaceId: string, methodId: string, version: number): Promise<ActionResult> {
  const res = await api(
    "DELETE",
    apiPath(workspaceId, "customer-payment-methods", methodId),
    undefined,
    writeHeaders(null, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Turns autopay on or off for a customer, against the version of their billing choices shown. */
export async function setAutopay(
  workspaceId: string,
  customerId: string,
  version: number,
  on: boolean,
): Promise<ActionResult> {
  const res = await api<CustomerBalance>(
    "PATCH",
    apiPath(workspaceId, "customer-balances", customerId),
    { autopay: on },
    patchHeaders(null, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}
