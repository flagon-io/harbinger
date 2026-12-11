import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import type { Result } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";

// What a write to an invoice, a customer's billing or a payment answers the page, and the headers it sends: kept out
// of the actions' own files, since everything a "use server" file exports is an action the browser can call.

/**
 * A failed write as the page shows it: a 412 says what it changed had changed since the page showed it, so the page
 * is drawn again rather than the change made over it.
 */
export function writeFailure(res: Result<unknown> & { ok: false }): ActionResult & { ok: false } {
  const out = failure(res);
  return res.status === 412
    ? { ...out, message: "It changed since this page was drawn. Reload the page, and try again." }
    : out;
}

/**
 * The headers a write sends: the browser's Idempotency-Key, kept for its retries, or one made here; and If-Match with
 * the version the page showed, when there is one.
 */
export function writeHeaders(key?: string | null, version?: number): Record<string, string> {
  const header = idempotencyHeader(key ?? null);
  return {
    ...("Idempotency-Key" in header ? header : { "Idempotency-Key": crypto.randomUUID() }),
    ...(version !== undefined ? { "If-Match": `"${version}"` } : {}),
  };
}

/** The headers of a merge patch: its content type, and the write's own. */
export function patchHeaders(key: string | null | undefined, version: number): Record<string, string> {
  return { "Content-Type": "application/merge-patch+json", ...writeHeaders(key, version) };
}
