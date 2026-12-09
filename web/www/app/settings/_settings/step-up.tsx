"use client";

import dynamic from "next/dynamic";
import { createContext, type ReactNode, type RefObject, Suspense, use, useCallback, useRef, useState } from "react";

import type { Account } from "@/app/_shell/account-menu";

import type { ActionResult } from "./action-result";

// The dialog is its own chunk, fetched the first time it's needed: most visits never confirm anything.
const StepUpDialog = dynamic(() => import("./step-up-dialog").then((m) => m.StepUpDialog));

const StepUp = createContext<(() => Promise<boolean>) | null>(null);

/**
 * Confirming it's you, for every settings page: mounted once, in the settings layout, with who's signed in still on
 * its way (a promise, or the account where a page already has it), so no page waits on it: it's read only once the dialog is wanted. A page asks (useStepUp) when
 * a server action answers stepUp; the dialog opens, and the promise says whether they confirmed (a new session, in
 * place of the old) or cancelled.
 */
export function StepUpProvider({
  account,
  children,
}: {
  account: Account | Promise<Account | null>;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  // How many times it's been asked for: none yet, and the dialog isn't loaded; each asking a fresh dialog.
  const [asked, setAsked] = useState(0);
  const resolve = useRef<((confirmed: boolean) => void) | null>(null);
  // What had focus when it was asked (the button that submitted what needs it), for focus to go back to: the dialog's
  // field takes focus, by autoFocus, before the dialog notes where it came from.
  const opener = useRef<HTMLElement | null>(null);
  const ask = useCallback(
    () =>
      new Promise<boolean>((done) => {
        resolve.current?.(false);
        resolve.current = done;
        const el = document.activeElement;
        opener.current = el instanceof HTMLElement && el !== document.body ? el : null;
        setAsked((n) => n + 1);
        setOpen(true);
      }),
    [],
  );
  const finish = (confirmed: boolean) => {
    setOpen(false);
    resolve.current?.(confirmed);
    resolve.current = null;
  };
  return (
    <StepUp value={ask}>
      {children}
      {asked > 0 && (
        <Suspense fallback={null}>
          <SignedInDialog key={asked} account={account} open={open} onDone={finish} finalFocus={opener} />
        </Suspense>
      )}
    </StepUp>
  );
}

// The dialog, once who's signed in has arrived; signed out, none (the page is on its way to sign in).
function SignedInDialog({
  account,
  ...props
}: {
  account: Account | Promise<Account | null>;
  open: boolean;
  onDone: (confirmed: boolean) => void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const signedIn = account instanceof Promise ? use(account) : account;
  return signedIn ? <StepUpDialog account={signedIn} {...props} /> : null;
}

/**
 * Runs a server action that may need a recent sign-in: when it answers stepUp, has them confirm it's them, then runs
 * it once more. `attempt` is 0, then 1 for the retry, which should be a new operation (a fresh Idempotency-Key).
 * Cancelled, the first answer stands, its message saying why nothing happened.
 */
export function useStepUp() {
  const ask = use(StepUp);
  return useCallback(
    async <R extends ActionResult>(run: (attempt: number) => Promise<R>): Promise<R> => {
      const first = await run(0);
      if (first.ok || !first.stepUp || !ask || !(await ask())) {
        return first;
      }
      return run(1);
    },
    [ask],
  );
}
