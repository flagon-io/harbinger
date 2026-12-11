"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";
import { type VisitEvent, type VisitEventBody, visitsPath } from "@/lib/visits";

// What a technician records on their day, sent exactly as the phone app's queue will replay it: each event with the
// ID the device made (a visitevent_ TypeID), its Idempotency-Key, and when and where the device says it was done, so
// sending it again records it once.

/** Records something at a visit (on the way, arrived, completed, not completed, a note), as the browser built it. */
export async function recordVisitEvent(
  workspaceId: string,
  visitId: string,
  body: VisitEventBody,
  key: string,
): Promise<ActionResult> {
  const header = idempotencyHeader(key);
  const res = await api<VisitEvent>("POST", visitsPath(workspaceId, visitId, "events"), body, {
    ...("Idempotency-Key" in header ? header : { "Idempotency-Key": crypto.randomUUID() }),
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
