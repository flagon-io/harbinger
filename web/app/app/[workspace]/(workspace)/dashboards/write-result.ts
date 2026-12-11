import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import type { Result } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";

// What a write to a dashboard answers the page: kept out of the actions' own file, since everything a "use server"
// file exports is an action the browser can call.

/** A write's outcome: done, or what went wrong; stale when it was made against a version that's since changed (412). */
export type WriteResult = ActionResult | (ActionResult & { ok: false; stale: true });

/** A failed write as the page shows it, marked stale for a 412, so the page can say it changed and reload. */
export function writeFailure(res: Result<unknown> & { ok: false }): WriteResult {
  const out = failure(res);
  return res.status === 412 ? { ...out, stale: true } : out;
}

/** Whether a write failed because what it changed had changed since the page showed it. */
export function isStale(res: WriteResult | undefined): boolean {
  return Boolean(res && !res.ok && "stale" in res && res.stale);
}

/**
 * The headers a write sends: the browser's Idempotency-Key, kept for its retries, or one made here; and If-Match with
 * the version the page showed, when there is one.
 */
export function writeHeaders(key?: string, version?: number): Record<string, string> {
  const header = idempotencyHeader(key ?? null);
  return {
    ...("Idempotency-Key" in header ? header : { "Idempotency-Key": crypto.randomUUID() }),
    ...(version !== undefined ? { "If-Match": `"${version}"` } : {}),
  };
}

/** What the page says when a dashboard changed since it was shown. */
export const STALE = "This dashboard changed since the page showed it: it's been reloaded. Make the change again.";
