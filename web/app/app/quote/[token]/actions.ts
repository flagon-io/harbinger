"use server";

import { refresh } from "next/cache";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { apiAs, type Result } from "@/lib/api";
import { idempotencyHeader } from "@/lib/forms";
import { acceptanceBody, isQuoteToken, quoteLinkPath } from "@/lib/quotes";
import { fieldErrors } from "@/lib/session";

// What the customer who opened a quote's link can do with it, with no session: the link's token is what lets them.
// Accepting takes their name typed, their signature drawn and the terms agreed to, by their version; declining, an
// optional reason. Each with the browser's Idempotency-Key, so a double click is one answer. The API keeps the
// evidence (their address, their browser) from the request, which the app forwards as it does for every call.

/** A failed answer as the page shows it: the API's message and its fields', and the request ID for support. */
function refused(res: Result<unknown> & { ok: false }): ActionResult & { ok: false } {
  const message =
    res.status === 409
      ? "This quote can't be answered any more: it was answered already, withdrawn or expired. Reload to see where it stands."
      : res.error.message;
  return { ok: false, message, requestId: res.requestId, errors: fieldErrors(res.error) };
}

const gone: ActionResult & { ok: false } = { ok: false, message: "This link isn't a quote's." };

/** Accepts the quote, signed: then the page is drawn again, accepted. */
export async function acceptQuote(
  token: string,
  fields: { signed_name: string; signature: string | null; agreed: boolean; consent_version: string },
  key: string,
): Promise<ActionResult> {
  if (!isQuoteToken(token)) {
    return gone;
  }
  const made = acceptanceBody(fields);
  if (!made.ok) {
    return { ok: false, message: "Check the fields marked.", errors: made.errors };
  }
  const res = await apiAs(undefined, "POST", quoteLinkPath(token, "acceptances"), made.body, idempotencyHeader(key));
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true };
}

/** Declines the quote, saying why if they choose to: then the page is drawn again, declined. */
export async function declineQuote(token: string, reason: string, key: string): Promise<ActionResult> {
  if (!isQuoteToken(token)) {
    return gone;
  }
  const why = reason.trim().slice(0, 2000);
  const res = await apiAs(
    undefined,
    "POST",
    quoteLinkPath(token, "declines"),
    why === "" ? {} : { reason: why },
    idempotencyHeader(key),
  );
  if (!res.ok) {
    return refused(res);
  }
  refresh();
  return { ok: true };
}
