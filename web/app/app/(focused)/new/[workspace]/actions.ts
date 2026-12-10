"use server";

import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api, workspaceBySlug } from "@/lib/api";
import { cleanAnswers, cleanPicks, type Recommendation, type SetupPlan } from "@/lib/setup-plan";

// The onboarding form's calls (docs/engineering/assistant.md#onboarding): the catalog's recommendation for its
// answers, and saving the plan the person picked. The workspace is found from its address, as the person sees it, and
// the API decides who may: any member asks for a recommendation; only owners and admins save a plan.

/** What the official catalog recommends for the answers: the same, with the assistant or without it. */
export async function recommendSetup(
  slug: string,
  answers: unknown,
): Promise<{ ok: true; recommendation: Recommendation } | (ActionResult & { ok: false })> {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return failure(workspace);
  }
  const res = await api<Recommendation>(
    "POST",
    `/workspaces/${workspace.data.id}/setup-recommendations`,
    cleanAnswers(answers),
  );
  return res.ok ? { ok: true, recommendation: res.data } : failure(res);
}

/**
 * Saves the workspace's setup plan from the form: the bundles and apps picked, or the core alone when none are, with
 * the answers it came from. Then the workspace, which shows it.
 */
export async function saveSetupPlan(
  slug: string,
  picks: { bundles: unknown; apps: unknown },
  answers: unknown,
): Promise<ActionResult> {
  const workspace = await workspaceBySlug(slug);
  if (!workspace.ok) {
    return failure(workspace);
  }
  const { bundles, apps } = cleanPicks(picks.bundles, picks.apps);
  const start = bundles.length + apps.length > 0 ? "bundles" : "core";
  const res = await api<SetupPlan>("PUT", `/workspaces/${workspace.data.id}/setup-plan`, {
    start,
    bundles,
    apps,
    answers: cleanAnswers(answers),
    source: "form",
  });
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${workspace.data.slug}`);
}
