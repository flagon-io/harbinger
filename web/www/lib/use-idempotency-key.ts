import { useRef } from "react";

import { IDEMPOTENCY_FIELD, formBody, idempotencyKey } from "./forms";

/**
 * Returns [stamp, renew]. stamp stamps a form's submit with an Idempotency-Key before it goes to its action: one per operation, made in the browser
 * when it's first submitted and kept for every retry of the same thing, so a double click or a retry after a lost
 * answer can't make two accounts or two workspaces. Made on submit rather than as the form renders, so the server's
 * markup and the browser's agree. renew ends the operation, so the next submit is a new one with a new key, even
 * unchanged: going back from sign-up's code step to send a fresh code, rather than have the API replay the first answer.
 */
export function useIdempotencyKey(): [stamp: (form: FormData) => void, renew: () => void] {
  const last = useRef<{ body: string; key: string } | null>(null);
  const stamp = (form: FormData) => {
    last.current = idempotencyKey(last.current, formBody(form), () => crypto.randomUUID());
    form.set(IDEMPOTENCY_FIELD, last.current.key);
  };
  const renew = () => {
    last.current = null;
  };
  return [stamp, renew];
}
