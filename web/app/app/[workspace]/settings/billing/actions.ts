"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, paymentMethodSetup } from "@/lib/api";

// A workspace's billing, from its Billing page, for its owners: the API refuses anyone else, and decides what may
// change (removing the card that keeps it on Pay as you go, while an owner already has a Free workspace, is refused,
// and says why).

/**
 * Goes to the payment provider's hosted page to add a card, or replace the one on file, coming back to the Billing
 * page, which waits for the provider's word.
 */
export async function addPaymentMethod(workspaceId: string, slug: string): Promise<ActionResult> {
  const res = await paymentMethodSetup(workspaceId, `/${encodeURIComponent(slug)}/settings/billing?billing=returned`);
  if (!res.ok) {
    return failure(res);
  }
  redirect(res.data.url);
}

/** Removes the card on file: the workspace moves to Free, where that's open to its owners. */
export async function removePaymentMethod(workspaceId: string, paymentMethodId: string): Promise<ActionResult> {
  const res = await api(
    "DELETE",
    `/workspaces/${encodeURIComponent(workspaceId)}/payment-methods/${encodeURIComponent(paymentMethodId)}`,
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
