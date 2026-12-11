"use server";

import { refresh } from "next/cache";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { attachmentsPath, filePath, type RecordFile } from "@/lib/files";
import { idempotencyHeader } from "@/lib/forms";

// A record's files, from its page: starting an upload (the browser puts the bytes straight to storage), completing
// it, a link to open one, and detaching one. The API decides who may; another workspace's file is its 404.

const FILES_OFF = "Files aren't available right now. Try again later.";

/** A failed call, with the words for an install that keeps no files (503). */
function refused(res: Parameters<typeof failure>[0]): ActionResult & { ok: false } {
  return res.status === 503 ? { ok: false, message: FILES_OFF, requestId: res.requestId } : failure(res);
}

/** Where to put a new file's bytes, once: its URL and the headers to send with it. */
export type FileUpload = { fileId: string; versionId: string; url: string; headers: Record<string, string> };

/**
 * Starts uploading a file to a record (POST .../attachments), under the ID the browser made for it and its
 * Idempotency-Key, so a retry is the same file. A replay is answered without the URL, which is shown once.
 */
export async function startFileUpload(
  workspaceId: string,
  object: string,
  recordId: string,
  file: { id: string; name: string; contentType: string; size: number; capturedAt?: string },
  key: string,
): Promise<{ ok: true; upload: FileUpload } | (ActionResult & { ok: false })> {
  if (!isTypeId(idPrefixes.file, file.id)) {
    return { ok: false, message: "That file can't be uploaded." };
  }
  const res = await api<{ file: RecordFile; upload?: { url: string; headers?: Record<string, string> } }>(
    "POST",
    attachmentsPath(workspaceId, object, recordId),
    {
      id: file.id,
      name: file.name,
      content_type: file.contentType,
      size: file.size,
      ...(file.capturedAt ? { captured_at: file.capturedAt } : {}),
    },
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return refused(res);
  }
  const versionId = res.data.file.pending_version?.id;
  if (!res.data.upload || !versionId) {
    return { ok: false, message: "That upload was started already. Choose the file again." };
  }
  return {
    ok: true,
    upload: { fileId: res.data.file.id, versionId, url: res.data.upload.url, headers: res.data.upload.headers ?? {} },
  };
}

/** Says a file's bytes are up (POST .../completions): the API checks them, and the record's files are drawn again. */
export async function completeFileUpload(
  workspaceId: string,
  fileId: string,
  versionId: string,
): Promise<{ ok: true; file: RecordFile } | (ActionResult & { ok: false })> {
  if (!isTypeId(idPrefixes.file, fileId) || !/^filever_[0-9a-z]{26}$/.test(versionId)) {
    return { ok: false, message: "That file can't be completed." };
  }
  const res = await api<RecordFile>("POST", filePath(workspaceId, fileId, `versions/${versionId}/completions`));
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true, file: res.data };
}

/** A link to open a file, good for 5 minutes: asked for as it's opened, never kept. */
export async function fileLink(
  workspaceId: string,
  fileId: string,
): Promise<{ ok: true; url: string } | (ActionResult & { ok: false })> {
  if (!isTypeId(idPrefixes.file, fileId)) {
    return { ok: false, message: "That file can't be opened." };
  }
  const res = await api<{ url: string }>("GET", filePath(workspaceId, fileId, "link"));
  if (!res.ok) {
    return res.status === 409
      ? { ok: false, message: "That file isn't ready yet. Try again in a moment.", requestId: res.requestId }
      : refused(res);
  }
  return { ok: true, url: res.data.url };
}

/** Takes a file off a record; off its last record, it goes to the trash. */
export async function detachFile(
  workspaceId: string,
  object: string,
  recordId: string,
  fileId: string,
): Promise<{ message: string; requestId?: string } | undefined> {
  if (!isTypeId(idPrefixes.file, fileId)) {
    return { message: "That file can't be removed." };
  }
  const res = await api("DELETE", attachmentsPath(workspaceId, object, recordId, fileId));
  if (!res.ok) {
    const r = refused(res);
    return { message: r.message, requestId: r.requestId };
  }
  refresh();
  return undefined;
}
