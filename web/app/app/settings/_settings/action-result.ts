import { redirect } from "next/navigation";

import type { Result } from "@/lib/api";
import { signedOut } from "@/lib/result";
import { SESSION_REFUSED_PATH, fieldErrors } from "@/lib/session";

// What settings' server actions answer the page: kept out of the actions' own files, since everything a "use server"
// file exports is an action the browser can call.

/** What a change came to: done, or what went wrong, with the API's request ID for support. */
export type ActionResult =
  { ok: true } | { ok: false; message: string; requestId?: string; errors?: Record<string, string>; stepUp?: true };

/**
 * A failed call as the page shows it: its message, its fields' errors and its request ID, and stepUp when it needs a
 * recent sign-in. A session the API refused goes to sign in instead.
 */
export function failure(res: Result<unknown> & { ok: false }): ActionResult & { ok: false } {
  if (signedOut(res)) {
    redirect(SESSION_REFUSED_PATH);
  }
  return {
    ok: false,
    message: res.error.message,
    requestId: res.requestId,
    errors: fieldErrors(res.error),
    ...(res.stepUp ? { stepUp: true as const } : {}),
  };
}
