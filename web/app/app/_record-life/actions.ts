"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { type Comment, MAX_COMMENT, commentPath } from "@/lib/comments";
import { IDEMPOTENCY_FIELD } from "@/lib/forms";
import { type RecordRef, recordLifePath, workspacePath } from "@/lib/record-life";
import { type Tag, colorFor, tagKey, tagsPath } from "@/lib/tags";
import { MAX_BATCH, type Task, type TaskBatchResult, type TaskStatus, newTaskBody, tasksPath } from "@/lib/tasks";

import { writeKey } from "@/app/[workspace]/(workspace)/_crm/data";

// A record's life's changes: its tags, its tasks, and its comments. Each write sends an Idempotency-Key (the browser's,
// from a form, kept for its retries; or one made here for a one-step action), and the page is drawn again from the API
// once something changes.

const ref = (object: string, id: string): RecordRef => ({ object, id });

/** Puts a tag on a record (PUT …/records/{recordId}/tags/{tagId}): doing it twice is the same as once. */
export async function applyTag(workspaceId: string, object: string, id: string, tagId: string): Promise<ActionResult> {
  const res = await api("PUT", recordLifePath(workspaceId, ref(object, id), "tags", tagId), undefined, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Takes a tag off a record (DELETE …/records/{recordId}/tags/{tagId}). */
export async function removeTag(workspaceId: string, object: string, id: string, tagId: string): Promise<ActionResult> {
  const res = await api("DELETE", recordLifePath(workspaceId, ref(object, id), "tags", tagId), undefined, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Makes a tag in the workspace's set (POST /tags), in a color picked from its name, and puts it on the record. The
 * browser's key makes a retry the same tag. A name someone has just taken (409) is that tag, put on the record.
 */
export async function createTag(
  workspaceId: string,
  object: string,
  id: string,
  name: string,
  key: string,
): Promise<ActionResult & { tag?: Tag }> {
  const made = await api<Tag>("POST", tagsPath(workspaceId), { name, color: colorFor(name) }, writeKey(key));
  let tag: Tag | undefined = made.ok ? made.data : undefined;
  if (!made.ok && made.status === 409) {
    const found = await api<Tag[]>("GET", `${tagsPath(workspaceId)}?${new URLSearchParams({ q: name, limit: "25" })}`);
    tag = found.ok ? found.data.find((t) => tagKey(t.name) === tagKey(name)) : undefined;
  }
  if (!tag) {
    return made.ok ? { ok: false, message: "The tag wasn't made." } : failure(made);
  }
  const applied = await applyTag(workspaceId, object, id, tag.id);
  return applied.ok ? { ok: true, tag } : applied;
}

/** Adds a task to a record (POST …/records/{recordId}/tasks), from its inline form, with the browser's key. */
export async function createTask(
  workspaceId: string,
  object: string,
  id: string,
  form: FormData,
): Promise<ActionResult> {
  const made = newTaskBody(form);
  if ("errors" in made) {
    return { ok: false, message: "The task wasn't added.", errors: made.errors };
  }
  const res = await api<Task>(
    "POST",
    recordLifePath(workspaceId, ref(object, id), "tasks"),
    made.body,
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Moves a task to a status (done, or back to do), against the version the page showed (If-Match): a merge patch. */
export async function setTaskStatus(
  workspaceId: string,
  taskId: string,
  version: number,
  status: TaskStatus,
): Promise<ActionResult> {
  const res = await api<Task>(
    "PATCH",
    tasksPath(workspaceId, taskId),
    { status },
    {
      ...writeKey(),
      "Content-Type": "application/merge-patch+json",
      "If-Match": `"${version}"`,
    },
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Completes several tasks at once (POST /task-batches), up to a batch's worth: how many were done, and the first
 * problem with the rest, if any.
 */
export async function completeTasks(
  workspaceId: string,
  taskIds: string[],
): Promise<ActionResult & { done?: number; failed?: number }> {
  const ids = [...new Set(taskIds)].slice(0, MAX_BATCH);
  if (ids.length === 0) {
    return { ok: true, done: 0, failed: 0 };
  }
  const res = await api<{ results: TaskBatchResult[] }>(
    "POST",
    `${workspacePath(workspaceId)}/task-batches`,
    { task_ids: ids, status: "done" },
    writeKey(),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  const results = res.data.results ?? [];
  const done = results.filter((r) => r.status >= 200 && r.status < 300).length;
  const failed = results.length - done;
  if (failed > 0) {
    const first = results.find((r) => r.error)?.error?.message;
    return { ok: false, message: first ?? "Some tasks weren't completed.", done, failed };
  }
  return { ok: true, done, failed: 0 };
}

function bodyOf(form: FormData): string | ActionResult {
  const body = String(form.get("body") ?? "").trim();
  if (body === "") {
    return { ok: false, message: "The comment wasn't sent.", errors: { body: "Write something first." } };
  }
  if (body.length > MAX_COMMENT) {
    return {
      ok: false,
      message: "The comment wasn't sent.",
      errors: { body: `Keep it to ${MAX_COMMENT.toLocaleString("en-US")} characters.` },
    };
  }
  return body;
}

/** Comments on a record (POST …/records/{recordId}/comments), with the browser's key. */
export async function addComment(
  workspaceId: string,
  object: string,
  id: string,
  form: FormData,
): Promise<ActionResult> {
  const body = bodyOf(form);
  if (typeof body !== "string") {
    return body;
  }
  const res = await api<Comment>(
    "POST",
    recordLifePath(workspaceId, ref(object, id), "comments"),
    { body },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Answers a comment, in its thread (POST /comments/{commentId}/replies), with the browser's key. */
export async function replyTo(workspaceId: string, commentId: string, form: FormData): Promise<ActionResult> {
  const body = bodyOf(form);
  if (typeof body !== "string") {
    return body;
  }
  const res = await api<Comment>(
    "POST",
    commentPath(workspaceId, commentId, "replies"),
    { body },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Edits a comment, as a new revision of it (POST /comments/{commentId}/revisions), against the version the page
 * showed: only its author may.
 */
export async function reviseComment(
  workspaceId: string,
  commentId: string,
  version: number,
  form: FormData,
): Promise<ActionResult> {
  const body = bodyOf(form);
  if (typeof body !== "string") {
    return body;
  }
  const res = await api<Comment>(
    "POST",
    commentPath(workspaceId, commentId, "revisions"),
    { body },
    { ...writeKey(form.get(IDEMPOTENCY_FIELD)), "If-Match": `"${version}"` },
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes a comment (DELETE /comments/{commentId}): it stays in its thread as deleted. Only its author may. */
export async function deleteComment(workspaceId: string, commentId: string): Promise<ActionResult> {
  const res = await api("DELETE", commentPath(workspaceId, commentId), undefined, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
