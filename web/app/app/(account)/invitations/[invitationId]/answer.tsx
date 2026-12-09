"use client";

import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";

import { tapHeight } from "@/app/(auth)/_auth/auth-frame";
import { accept, decline, signInFor } from "./actions";

// Accepting or declining, for the person the invitation is for. Accepting goes into the workspace; declining, home.
// A retried accept is the same request to the API (one Idempotency-Key for the page).
export function Answer({ invitationId }: { invitationId: string }) {
  const [key] = useState(() => crypto.randomUUID());
  const [pending, setPending] = useState<"accept" | "decline">();
  const [result, setResult] = useState<ActionResult>();
  const failed = result && !result.ok ? result : undefined;

  async function run(which: "accept" | "decline") {
    setPending(which);
    const res = which === "accept" ? await accept(invitationId, key) : await decline(invitationId);
    setPending(undefined);
    setResult(res);
  }

  return (
    <div className="flex flex-col gap-4">
      <FailedAlert title="That didn't work" message={failed?.message} requestId={failed?.requestId} />
      <div className="flex flex-col gap-2">
        <Button className={tapHeight} disabled={pending !== undefined} onClick={() => run("accept")}>
          {pending === "accept" && <Spinner aria-hidden />}
          Accept invitation
        </Button>
        <Button variant="ghost" className={tapHeight} disabled={pending !== undefined} onClick={() => run("decline")}>
          {pending === "decline" && <Spinner aria-hidden />}
          Decline
        </Button>
      </div>
    </div>
  );
}

// Signing in (or up) to see the invitation, coming back to it after; switching, the session you're in ends first.
export function SignInAs({ invitationId, switching = false }: { invitationId: string; switching?: boolean }) {
  return (
    <div className="flex flex-col gap-2">
      <Button className={tapHeight} onClick={() => signInFor(invitationId, "login")}>
        {switching ? "Sign in as someone else" : "Sign in"}
      </Button>
      <Button variant="outline" className={tapHeight} onClick={() => signInFor(invitationId, "signup")}>
        Sign up
      </Button>
    </div>
  );
}
