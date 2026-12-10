"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { api } from "@/lib/api";
import type { Agreement, AgreementBody, Visit } from "@/lib/agreements";

import { agreementsPath, visitsPath } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import {
  type WriteResult,
  writeFailure,
  writeHeaders,
} from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";

// A workspace's agreements' changes: making one, changing it, pausing, resuming and cancelling it, deleting it, and
// giving its visits to members. Every member may; the page is drawn again from the API once something changes. Each
// write is made as an offline client makes it: a new agreement with the ID the browser made, every write with an
// Idempotency-Key, and every change with If-Match, the version the page showed, so a change to what's changed since
// is refused (412), never made over it.

/** Makes an agreement from the body the form built, with the browser's ID and key, then goes to its page. */
export async function createAgreement(
  slug: string,
  workspaceId: string,
  body: AgreementBody,
  key: string,
): Promise<WriteResult> {
  const res = await api<Agreement>("POST", agreementsPath(workspaceId), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/agreements/${res.data.id}`);
}

/** Changes what's different of an agreement (a merge patch), against the version shown, then goes back to its page. */
export async function updateAgreement(
  slug: string,
  workspaceId: string,
  agreementId: string,
  version: number,
  patch: Record<string, unknown>,
  key: string,
): Promise<WriteResult> {
  const res = await api<Agreement>(
    "PATCH",
    agreementsPath(workspaceId, agreementId),
    patch,
    writeHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/agreements/${agreementId}`);
}

/** Pauses (with why, and until when if it says), resumes or cancels (with why) an agreement. */
export async function changeAgreementStatus(
  workspaceId: string,
  agreementId: string,
  version: number,
  change: { status: "paused" | "active" | "cancelled"; reason?: string; until?: string },
  key: string,
): Promise<WriteResult> {
  const res = await api<Agreement>(
    "POST",
    agreementsPath(workspaceId, agreementId, "status-changes"),
    change,
    writeHeaders(key, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Deletes an agreement made in error, and its visits not yet done; back to the list. */
export async function deleteAgreement(
  slug: string,
  workspaceId: string,
  agreementId: string,
  version: number,
): Promise<WriteResult> {
  const res = await api(
    "DELETE",
    agreementsPath(workspaceId, agreementId),
    undefined,
    writeHeaders(undefined, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  redirect(`/${slug}/agreements`);
}

/** Gives a visit to a member, or to nobody (null), against the version shown. */
export async function assignVisit(
  workspaceId: string,
  visitId: string,
  version: number,
  technicianId: string | null,
): Promise<WriteResult> {
  const res = await api<Visit>(
    "PATCH",
    visitsPath(workspaceId, visitId),
    { technician_id: technicianId },
    writeHeaders(undefined, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}
