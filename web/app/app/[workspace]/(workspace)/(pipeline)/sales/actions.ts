"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { optional } from "@/lib/customers";
import { IDEMPOTENCY_FIELD } from "@/lib/forms";
import { DEFAULT_STAGES, type Deal, type Pipeline, parseAmount } from "@/lib/sales";

import { recordPath, writeKey } from "@/app/[workspace]/(workspace)/_crm/data";

// A workspace's sales' changes: its first pipeline, and its deals made, changed, moved between stages and deleted.
// Every member may; the page is drawn again from the API once something changes.

/** Makes the workspace's first pipeline, Sales, with the stages most start from, then shows its board. */
export async function setUpPipeline(slug: string, workspaceId: string, key: string): Promise<ActionResult> {
  const res = await api<Pipeline>(
    "POST",
    recordPath(workspaceId, "pipelines"),
    { name: "Sales", stages: DEFAULT_STAGES },
    writeKey(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/sales?pipeline=${res.data.id}`);
}

/**
 * What a deal's form sends: its name, where it stands, its value in minor units of its currency, when it's expected to
 * close, its customer and contacts, its owner and notes. A change sends every field the form shows, a cleared one as
 * null. An amount that can't be read is an error on the field, before the API is asked.
 */
function dealBody(form: FormData): { ok: true; body: Record<string, unknown> } | { ok: false; error: ActionResult } {
  const amount = String(form.get("amount") ?? "").trim();
  const currency = String(form.get("currency") ?? "").trim();
  let value: { amount: number; currency: string } | null = null;
  if (amount !== "") {
    const parsed = parseAmount(amount, currency || "USD");
    if (!parsed.ok) {
      return { ok: false, error: { ok: false, message: parsed.message, errors: { "value.amount": parsed.message } } };
    }
    value = { amount: parsed.value, currency };
  }
  return {
    ok: true,
    body: {
      name: String(form.get("name") ?? "").trim(),
      pipeline_id: String(form.get("pipeline_id") ?? ""),
      stage: String(form.get("stage") ?? ""),
      value,
      expected_close_on: optional(form.get("expected_close_on")),
      customer_id: optional(form.get("customer_id")),
      contact_ids: form.getAll("contact_ids").map(String).filter(Boolean),
      owner_id: optional(form.get("owner_id")),
      description: optional(form.get("description")),
    },
  };
}

/** Makes a deal, with the browser's Idempotency-Key, so a retry is the same deal, then goes to its page. */
export async function createDeal(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const built = dealBody(form);
  if (!built.ok) {
    return built.error;
  }
  const res = await api<Deal>(
    "POST",
    recordPath(workspaceId, "deals"),
    built.body,
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/sales/deals/${res.data.id}`);
}

/** Changes a deal, then goes back to its page. */
export async function updateDeal(
  slug: string,
  workspaceId: string,
  dealId: string,
  form: FormData,
): Promise<ActionResult> {
  const built = dealBody(form);
  if (!built.ok) {
    return built.error;
  }
  const res = await api<Deal>(
    "PATCH",
    recordPath(workspaceId, "deals", dealId),
    built.body,
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/sales/deals/${dealId}`);
}

/** Moves a deal to another stage of its pipeline: what a board's move does. */
export async function moveDeal(workspaceId: string, dealId: string, stage: string): Promise<ActionResult> {
  const res = await api<Deal>("PATCH", recordPath(workspaceId, "deals", dealId), { stage }, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Saves a deal's notes, or clears them. */
export async function saveNotes(workspaceId: string, dealId: string, form: FormData): Promise<ActionResult> {
  const res = await api<Deal>(
    "PATCH",
    recordPath(workspaceId, "deals", dealId),
    { description: optional(form.get("description")) },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes a deal; back to the list. */
export async function deleteDeal(slug: string, workspaceId: string, dealId: string): Promise<ActionResult> {
  const res = await api("DELETE", recordPath(workspaceId, "deals", dealId), undefined, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/sales/deals`);
}
