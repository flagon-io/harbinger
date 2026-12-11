"use server";

import { refresh } from "next/cache";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import type { InvoicingSettings, TaxRate } from "@/lib/invoicing";

import { apiPath } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/data";
import { patchHeaders, writeFailure, writeHeaders } from "@/app/[workspace]/(workspace)/(invoicing)/_invoicing/write";

// The workspace's invoicing settings' changes, for its owners and admins, as the API allows them: its terms, saved
// whole against the version shown, and its tax rates, added and removed.

/** Saves the terms, against the version shown. */
export async function saveSettings(
  workspaceId: string,
  version: number,
  patch: Omit<InvoicingSettings, "version">,
  key: string,
): Promise<ActionResult> {
  const res = await api<InvoicingSettings>(
    "PATCH",
    apiPath(workspaceId, "invoicing-settings"),
    patch,
    patchHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Adds a tax rate. */
export async function addTaxRate(
  workspaceId: string,
  body: Omit<TaxRate, "id" | "created_at">,
  key: string,
): Promise<ActionResult> {
  const res = await api<TaxRate>("POST", apiPath(workspaceId, "tax-rates"), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Removes a tax rate: issued invoices keep the rates they were issued with. */
export async function removeTaxRate(workspaceId: string, rateId: string): Promise<ActionResult> {
  const res = await api("DELETE", apiPath(workspaceId, "tax-rates", rateId), undefined, writeHeaders());
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}
