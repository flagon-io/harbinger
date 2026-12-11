"use server";

import { redirect } from "next/navigation";

import { api } from "@/lib/api";
import { NEWER_PLAN, type PlanBody, type RoutePlan, routePlansPath } from "@/lib/routing";

import {
  type WriteResult,
  writeFailure,
  writeHeaders,
} from "@/app/[workspace]/(workspace)/(field-service)/_routes/write-result";

// A workspace's route plans' changes: planning a day, always as a preview (apply false), and applying a preview once
// it's been looked over (PUT .../application), which books each visit it placed with its technician, its place in
// their day and its start. Only the day's newest plan may be applied; an older one is refused (409), to plan again.
// Each is sent with the browser's Idempotency-Key, so a retry is the same plan, or the same application.

/** Plans a day from the body the form built, then shows the plan. */
export async function planDay(slug: string, workspaceId: string, body: PlanBody, key: string): Promise<WriteResult> {
  const res = await api<RoutePlan>("POST", routePlansPath(workspaceId), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/route-plans/${res.data.id}`);
}

/** Applies a preview, then shows it again, applied, with any visit it left as it was. */
export async function applyPlan(slug: string, workspaceId: string, planId: string, key: string): Promise<WriteResult> {
  const res = await api<RoutePlan>(
    "PUT",
    `${routePlansPath(workspaceId, planId)}/application`,
    undefined,
    writeHeaders(key),
  );
  if (!res.ok) {
    const out = writeFailure(res);
    return res.status === 409 && !out.ok ? { ...out, message: NEWER_PLAN } : out;
  }
  redirect(`/${slug}/route-plans/${planId}`);
}
