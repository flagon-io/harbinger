"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";
import {
  exportsPath,
  type ImportResult,
  type ImportUpload,
  importsPath,
  type NewImport,
  RESULTS_PAGE_SIZE,
  type WorkspaceExport,
  type WorkspaceImport,
} from "@/lib/workspace-exports";
import { cursorOf } from "@/lib/when";

// A workspace's exports and imports, for its owners alone, which the API decides: starting an export, and taking an
// archive through its import (started, uploaded from the browser, checked, applied, undone or discarded). Each answers
// what happened for the page to say; once something has changed the page is drawn again from the API.

/** Where the install keeps no files, there's nothing to export to or import from: the API answers 503. */
const NO_FILES = "This installation keeps no files, so workspaces can't be exported or imported here.";

function failed(res: Parameters<typeof failure>[0]): ActionResult & { ok: false } {
  return res.status === 503 ? { ok: false, message: NO_FILES, requestId: res.requestId } : failure(res);
}

/**
 * Starts an export of everything the workspace holds, with the browser's Idempotency-Key, so a double click is one
 * export. Refused (409) while another is queued or being built, with a message naming it.
 */
export async function requestExport(workspaceId: string, key: string): Promise<ActionResult> {
  const res = await api<WorkspaceExport>("POST", exportsPath(workspaceId), undefined, idempotencyHeader(key));
  if (!res.ok) {
    return failed(res);
  }
  refresh();
  return { ok: true };
}

/** An import started, and where its archive goes; or what went wrong. */
export type StartImportResult = { ok: true; importId: string; upload: ImportUpload } | (ActionResult & { ok: false });

/**
 * Starts an import of an archive of this size (POST /imports), with the browser's Idempotency-Key, so a retry is the
 * same import. The answer says where to upload it, once: a replay comes without it, and is then a new import, under a
 * new key. Refused (409) while another import is under way.
 */
export async function startImport(workspaceId: string, size: number, key: string): Promise<StartImportResult> {
  const res = await api<NewImport>("POST", importsPath(workspaceId), { size_bytes: size }, idempotencyHeader(key));
  if (!res.ok) {
    return failed(res);
  }
  const { id, upload } = res.data;
  if (!id || !upload?.url) {
    return { ok: false, message: "That import was started already. Choose the archive again." };
  }
  return { ok: true, importId: id, upload: { ...upload, headers: upload.headers ?? {} } };
}

/** Checks an uploaded archive: the dry run, which reads it and works out what it would change, writing nothing. */
export async function checkImport(workspaceId: string, importId: string): Promise<ActionResult> {
  return step(workspaceId, importId, "checks");
}

/** Applies a checked import: what its dry run showed is created and updated in the workspace. */
export async function applyImport(workspaceId: string, importId: string): Promise<ActionResult> {
  return step(workspaceId, importId, "applications");
}

/** Undoes an applied import, or one that failed while it was applied: what it wrote is put back as it was. */
export async function undoImport(workspaceId: string, importId: string): Promise<ActionResult> {
  return step(workspaceId, importId, "undos");
}

/** Discards an import that wasn't applied: its archive is deleted, and nothing is written. */
export async function discardImport(workspaceId: string, importId: string): Promise<ActionResult> {
  const res = await api("DELETE", importsPath(workspaceId, importId));
  if (!res.ok) {
    return failed(res);
  }
  refresh();
  return { ok: true };
}

async function step(workspaceId: string, importId: string, what: string): Promise<ActionResult> {
  const res = await api<WorkspaceImport>("POST", `${importsPath(workspaceId, importId)}/${what}`);
  if (!res.ok) {
    return failed(res);
  }
  refresh();
  return { ok: true };
}

/** A page of an import's results, and the cursor of the next, if there's one; or what went wrong. */
export type ResultsPage = { ok: true; results: ImportResult[]; next?: string } | (ActionResult & { ok: false });

/** The next page of an import's results (its dry run's diff), from where the page has got to. */
export async function moreResults(workspaceId: string, importId: string, cursor: string): Promise<ResultsPage> {
  const res = await api<ImportResult[]>("GET", resultsPath(workspaceId, importId, cursor));
  if (!res.ok) {
    return failed(res);
  }
  return { ok: true, results: res.data, next: cursorOf(res.next) };
}

/** The API's path for a page of an import's results. */
function resultsPath(workspaceId: string, importId: string, cursor: string): string {
  return `${importsPath(workspaceId, importId)}/results?limit=${RESULTS_PAGE_SIZE}&cursor=${encodeURIComponent(cursor)}`;
}
