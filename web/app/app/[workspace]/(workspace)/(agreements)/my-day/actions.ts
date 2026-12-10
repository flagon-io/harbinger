"use server";

import { refresh } from "next/cache";

import { api } from "@/lib/api";
import type { Visit, VisitEvent, VisitEventBody } from "@/lib/agreements";

import { visitsPath } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/data";
import {
  type WriteResult,
  writeFailure,
  writeHeaders,
} from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";

// What a technician records on their day, sent exactly as the phone app's queue will replay it: each event with the
// ID the device made (a visitevent_ TypeID), its Idempotency-Key, and when and where the device says it was done, so
// sending it again records it once.

/** Records something at a visit (started, completed, skipped, a note), as the browser built it. */
export async function recordVisitEvent(
  workspaceId: string,
  visitId: string,
  body: VisitEventBody,
  key: string,
): Promise<WriteResult> {
  const res = await api<VisitEvent>("POST", visitsPath(workspaceId, visitId, "events"), body, writeHeaders(key));
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}

/** Takes a visit nobody has yet onto the signed-in member's day, last on their route, against the version shown. */
export async function takeVisit(
  workspaceId: string,
  visitId: string,
  version: number,
  userId: string,
  position: number,
): Promise<WriteResult> {
  const res = await api<Visit>(
    "PATCH",
    visitsPath(workspaceId, visitId),
    { technician_id: userId, route_position: position },
    writeHeaders(undefined, version),
  );
  if (!res.ok) {
    return writeFailure(res);
  }
  refresh();
  return { ok: true };
}
