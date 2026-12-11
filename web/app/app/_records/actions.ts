"use server";

import { refresh } from "next/cache";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { type AppliedBody, type ApplicationRecord, recordsPath } from "@/lib/application-records";
import { idempotencyHeader } from "@/lib/forms";

/**
 * Records a product applied, or a correction of a record, exactly as the browser built it: the ID the device made (an
 * apprecord_ TypeID) and its Idempotency-Key, so sending it again records it once. Records are never changed; a
 * correction is a new record naming the one it corrects.
 */
export async function recordApplication(workspaceId: string, body: AppliedBody, key: string): Promise<ActionResult> {
  const header = idempotencyHeader(key);
  const res = await api<ApplicationRecord>("POST", recordsPath(workspaceId), body, {
    ...("Idempotency-Key" in header ? header : { "Idempotency-Key": crypto.randomUUID() }),
  });
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
