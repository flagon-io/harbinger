"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import type { Workflow } from "@/lib/workflows";

// A workspace's workflows' changes, for its owners and admins: making one, pausing or resuming it, deleting it, and
// retrying a failed run. Each calls the API as whoever's signed in; once something changes, the page is drawn again.

const workflows = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/workflows`;
const workflow = (workspaceId: string, id: string) => `${workflows(workspaceId)}/${encodeURIComponent(id)}`;

export type CreateWorkflowResult = { ok: true; workflow: Workflow } | (ActionResult & { ok: false });

/** Makes a workflow from the form's definition (its body field, JSON), with the browser's Idempotency-Key. */
export async function createWorkflow(workspaceId: string, form: FormData): Promise<CreateWorkflowResult> {
  let body: unknown;
  try {
    body = JSON.parse(String(form.get("body") ?? ""));
  } catch {
    return { ok: false, message: "The workflow couldn't be read. Try again." };
  }
  const res = await api<Workflow>("POST", workflows(workspaceId), body, idempotencyHeader(form.get(IDEMPOTENCY_FIELD)));
  if (!res.ok) {
    return failure(res);
  }
  return { ok: true, workflow: res.data };
}

/** Pauses a workflow, or sets it going again. */
export async function setWorkflowStatus(
  workspaceId: string,
  id: string,
  status: "active" | "paused",
): Promise<ActionResult> {
  const res = await api<Workflow>("PATCH", workflow(workspaceId, id), { status });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes a workflow: it starts nothing more, and its runs stay listed until they expire. */
export async function deleteWorkflow(workspaceId: string, id: string): Promise<ActionResult> {
  const res = await api("DELETE", workflow(workspaceId, id));
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Runs a failed run again, from the step that failed. */
export async function retryRun(workspaceId: string, runId: string, key: string): Promise<ActionResult> {
  const res = await api(
    "POST",
    `/workspaces/${encodeURIComponent(workspaceId)}/workflow-runs/${encodeURIComponent(runId)}/retries`,
    undefined,
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
