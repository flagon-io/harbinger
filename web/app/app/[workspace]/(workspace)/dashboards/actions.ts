"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { api } from "@/lib/api";
import { type Dashboard, type DashboardCard, dashboardsPath, type ReportDefinition, reportsPath } from "@/lib/reports";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";

import { type WriteResult, writeFailure, writeHeaders } from "./write-result";

// A workspace's dashboards' changes: making one's own, renaming it or changing its cards, and deleting it. Each write
// is made as an offline client makes it: a new dashboard with the ID the browser made, every write with an
// Idempotency-Key, and every change with If-Match, the version the page showed, so a change to what's changed since is
// refused (412), never made over it. The API decides who may change which: one's own, and the default its managers.

/** The reports a dashboard's cards can draw from, for the New dashboard form as it opens. */
export async function reportChoices(
  workspaceId: string,
): Promise<{ ok: true; reports: ReportDefinition[] } | (ActionResult & { ok: false })> {
  const res = await api<ReportDefinition[]>("GET", reportsPath(workspaceId));
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, reports: res.data.filter((r) => r.available) };
}

/** Makes a dashboard from the form's name and cards, with the browser's ID and key, then shows it. */
export async function createDashboard(
  slug: string,
  workspaceId: string,
  body: { id: string; name: string; cards: DashboardCard[] },
  key: string,
): Promise<WriteResult> {
  const res = await api<Dashboard>("POST", dashboardsPath(workspaceId), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/dashboards?dashboard=${res.data.id}`);
}

/** Renames a dashboard, against the version shown. */
export async function renameDashboard(
  workspaceId: string,
  dashboardId: string,
  version: number,
  name: string,
  key: string,
): Promise<WriteResult> {
  const res = await api<Dashboard>(
    "PATCH",
    dashboardsPath(workspaceId, dashboardId),
    { name },
    { ...writeHeaders(key, version), "Content-Type": "application/merge-patch+json" },
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes one's own dashboard, against the version shown; back to the default. */
export async function deleteDashboard(
  slug: string,
  workspaceId: string,
  dashboardId: string,
  version: number,
): Promise<WriteResult> {
  const res = await api(
    "DELETE",
    dashboardsPath(workspaceId, dashboardId),
    undefined,
    writeHeaders(undefined, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/dashboards`);
}
