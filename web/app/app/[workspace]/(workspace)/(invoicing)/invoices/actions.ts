"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { Batch, Invoice, LineBody, PaymentMethodKind } from "@/lib/invoicing";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { writeFailure, writeHeaders } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/write";

// A workspace's invoices' changes: making a draft, issuing, voiding and writing one off, recording a payment on one,
// charging the customer's method on file, crediting it, deleting a draft, and billing a span of done work. Every
// member may; the page is drawn again from the API once something changes. Each write carries the browser's
// Idempotency-Key, kept for its retries, so a double click or a retry after a lost answer is one write; a change of
// status, and a delete, carry If-Match, the version the page showed, so one made over a change since is refused.

/** Makes a draft invoice from the body the form built, with the browser's key, then goes to its page. */
export async function createInvoice(
  slug: string,
  workspaceId: string,
  body: { customer_id: string; currency?: string; memo?: string; due_on?: string; lines: LineBody[] },
  key: string,
): Promise<ActionResult> {
  const res = await api<Invoice>("POST", apiPath(workspaceId, "invoices"), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/invoices/${res.data.id}`);
}

/** Issues a draft (open), voids an open invoice, or writes one off (uncollectible), against the version shown. */
export async function changeInvoiceStatus(
  workspaceId: string,
  invoiceId: string,
  version: number,
  status: "open" | "void" | "uncollectible",
  key: string,
): Promise<ActionResult> {
  const res = await api<Invoice>(
    "POST",
    apiPath(workspaceId, "invoices", invoiceId, "status-changes"),
    { status },
    writeHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Records a payment received another way (cash, a check, a transfer) on an open invoice. */
export async function recordPayment(
  workspaceId: string,
  invoiceId: string,
  body: { amount: number; method: PaymentMethodKind; reference?: string; received_on?: string },
  key: string,
): Promise<ActionResult> {
  const res = await api<Invoice>(
    "POST",
    apiPath(workspaceId, "invoices", invoiceId, "payments"),
    body,
    writeHeaders(key),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Charges an open invoice's balance to the customer's method on file: the one named, or their default. The key is
 * the press's own, so the same press never charges twice.
 */
export async function chargeInvoice(
  workspaceId: string,
  invoiceId: string,
  paymentMethodId: string | undefined,
  key: string,
): Promise<ActionResult> {
  const res = await api<Invoice>(
    "POST",
    apiPath(workspaceId, "invoices", invoiceId, "charges"),
    { ...(paymentMethodId ? { payment_method_id: paymentMethodId } : {}), key },
    writeHeaders(key),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Credits an issued invoice: each line chosen, all of it or part, with why. */
export async function creditInvoice(
  workspaceId: string,
  invoiceId: string,
  body: { reason?: string; lines: { invoice_line_id: string; amount?: number }[] },
  key: string,
): Promise<ActionResult> {
  const res = await api<Invoice>(
    "POST",
    apiPath(workspaceId, "invoices", invoiceId, "credit-notes"),
    body,
    writeHeaders(key),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes a draft, against the version shown; back to the list. */
export async function deleteInvoice(
  slug: string,
  workspaceId: string,
  invoiceId: string,
  version: number,
): Promise<ActionResult> {
  const res = await api("DELETE", apiPath(workspaceId, "invoices", invoiceId), undefined, writeHeaders(null, version));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/invoices`);
}

/** Bills the done work of a span: an invoice for each job not yet invoiced, issued as it's made when asked. */
export async function billWork(
  workspaceId: string,
  body: { source: "jobs"; from: string; until: string; issue: boolean },
  key: string,
): Promise<(ActionResult & { ok: false }) | { ok: true; batch: Batch }> {
  const res = await api<Batch>("POST", apiPath(workspaceId, "invoice-batches"), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true, batch: res.data };
}
