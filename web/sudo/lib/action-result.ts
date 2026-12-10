// What the console's server actions answer the page: kept out of the actions' own file, since everything a "use
// server" file exports is an action the browser can call. Kept free of Next.js, so node --test runs it as it is.

import { fieldErrors, signedOut, type Result } from "./result.ts";

/**
 * What a step came to: done, or what went wrong, with the API's request ID to quote. signedOut: the API refused the
 * session, and the page goes to sign in. confirm: the API wants the key again for this action.
 */
export type ActionResult =
  | { ok: true }
  | {
      ok: false;
      message: string;
      requestId?: string;
      errors?: Record<string, string>;
      signedOut?: true;
      confirm?: true;
    };

/** A failed answer from the API, as a step's result. */
export function failure(res: Result<unknown> & { ok: false }): ActionResult & { ok: false } {
  const out: ActionResult & { ok: false } = {
    ok: false,
    message: res.error.message,
    requestId: res.requestId,
  };
  const errors = fieldErrors(res.error);
  if (Object.keys(errors).length > 0) out.errors = errors;
  if (signedOut(res)) out.signedOut = true;
  if (res.confirm) out.confirm = true;
  return out;
}
