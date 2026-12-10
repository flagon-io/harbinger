"use client";

import { ShieldAlertIcon } from "lucide-react";
import { useRef, useState, useTransition } from "react";

import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldDescription, FieldError, FieldLegend, FieldSeparator, FieldSet } from "@harbinger/ui/components/ui/field";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { signOut } from "@/app/actions";
import { forgetRecentsHere } from "@/lib/recents";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import {
  type AuthorizationRequest,
  type Consent as ConsentShown,
  type ConsentClient,
  approval,
  sentenceOf,
} from "@/lib/consent";

import { AuthFrame, tapHeight } from "../../_auth/auth-frame";
import { type DecideResult, decide } from "./actions";
import { ClientIdentity, ClientWarning, ScopeList, type Workspace, WorkspacePicker } from "./consent-parts";

// Consent (docs/engineering/apps.md#consent): who's asking, said honestly; what it may do, from the catalog; which
// workspaces it may reach, none ticked until the person ticks them; then Approve or Deny. Asking for more lists only
// what's new, and a grant that covers the request still asks to continue. Approving something powerful from a session
// that isn't recent asks them to confirm it's them (useStepUp), then decides again. The answer is the client's
// redirect URI, which the page navigates to itself: a form's redirect there would be blocked by form-action 'self'.
export function Consent({
  request,
  consent,
  offered,
  reached,
  email,
  returnTo,
}: {
  request: { id: string; client: ConsentClient; grant: AuthorizationRequest["grant"] };
  consent: ConsentShown;
  /** the person's workspaces it doesn't reach yet, to tick */
  offered: readonly Workspace[];
  /** the person's workspaces it reaches already */
  reached: readonly Workspace[];
  email: string;
  /** this page's address, to come back to after signing in again */
  returnTo: string;
}) {
  const { client, grant } = request;
  const { step } = consent;
  const [all, setAll] = useState(false);
  const [picked, setPicked] = useState<string[]>([]);
  // A grant that reaches some workspaces already offers more only when asked: going on needs none.
  const [adding, setAdding] = useState(step === "new");
  const [pending, setPending] = useState<"approve" | "deny" | null>(null);
  const [failed, setFailed] = useState<(DecideResult & { ok: false }) | null>(null);
  const [workspaceError, setWorkspaceError] = useState<string>();
  const [switching, startSwitch] = useTransition();
  const workspaces = useRef<HTMLFieldSetElement>(null);
  const stepUp = useStepUp();

  async function answer(decision: "approve" | "deny") {
    setFailed(null);
    setWorkspaceError(undefined);
    const chosen = decision === "deny" ? null : approval({ all, picked }, grant);
    if (chosen && !chosen.ok) {
      setWorkspaceError(chosen.problem);
      workspaces.current?.querySelector<HTMLElement>("[role=checkbox]")?.focus();
      return;
    }
    setPending(decision);
    const res = await stepUp(() => decide(request.id, chosen ? chosen.body : { decision: "deny" }, returnTo));
    if (res.ok) {
      // Stays pending while the browser leaves: nothing more to press.
      window.location.assign(res.redirectTo);
      return;
    }
    setPending(null);
    setFailed(res);
  }

  const title =
    step === "new"
      ? `Allow ${client.name} to use your account?`
      : step === "more"
        ? `${client.name} is asking for more`
        : `Continue to ${client.name}?`;
  const subtitle =
    step === "new"
      ? "It will act as you in Harbinger, within what you allow here."
      : step === "more"
        ? "You've allowed it before. Here's only what's new."
        : "You've already allowed it everything it's asking for.";
  const busy = pending !== null || switching;

  return (
    <AuthFrame width="wide" title={title} subtitle={subtitle}>
      <div className="flex flex-col gap-6">
        <ClientIdentity client={client} />
        <ClientWarning client={client} />

        {consent.scopes.length > 0 && (
          <ScopeList title={step === "more" ? "It's now asking to" : "It will be able to"} scopes={consent.scopes} />
        )}
        {step !== "new" && consent.held.length > 0 && (
          <ScopeList title={step === "more" ? "It can already" : "It can"} scopes={consent.held} quiet />
        )}

        <FieldSet ref={workspaces} className="gap-3" data-invalid={workspaceError ? true : undefined}>
          <FieldLegend variant="label">Workspaces</FieldLegend>
          {grant?.workspace_mode === "all" ? (
            <FieldDescription>It reaches all your workspaces, including ones you join later.</FieldDescription>
          ) : (
            <>
              <FieldDescription>
                {!grant
                  ? "Choose where it may work. It reaches only these, and only while you're a member."
                  : reached.length > 0
                    ? `It reaches ${sentenceOf(reached.map((w) => w.name))}.`
                    : "It reaches none of the workspaces you're in now."}
              </FieldDescription>
              {adding ? (
                <WorkspacePicker
                  offered={offered}
                  fresh={!grant}
                  all={all}
                  picked={picked}
                  invalid={Boolean(workspaceError)}
                  disabled={busy}
                  onAll={(on) => {
                    setAll(on);
                    setWorkspaceError(undefined);
                  }}
                  onPick={(id, on) => {
                    setPicked((p) => (on ? [...p, id] : p.filter((w) => w !== id)));
                    setWorkspaceError(undefined);
                  }}
                />
              ) : (
                <button
                  type="button"
                  className="relative w-fit text-sm font-medium text-primary underline-offset-4 after:absolute after:-inset-x-2 after:-inset-y-3 hover:underline"
                  onClick={() => setAdding(true)}
                >
                  Let it reach more workspaces
                </button>
              )}
            </>
          )}
          <FieldError>{workspaceError}</FieldError>
        </FieldSet>

        {failed && (
          <Alert variant="destructive">
            <ShieldAlertIcon aria-hidden />
            <AlertTitle>{failed.stepUp ? "Not approved yet" : "That didn't work"}</AlertTitle>
            <AlertDescription>
              {Object.values(failed.errors ?? {})[0] ?? failed.message}
              {failed.requestId && (
                <span className="block text-xs">
                  Request ID: <code className="font-mono">{failed.requestId}</code>
                </span>
              )}
            </AlertDescription>
          </Alert>
        )}

        <div className="flex flex-col gap-3 sm:flex-row-reverse">
          <Button className={`sm:flex-1 ${tapHeight}`} disabled={busy} onClick={() => void answer("approve")}>
            {pending === "approve" && <Spinner data-icon="inline-start" aria-hidden />}
            {step === "continue" ? "Continue" : "Approve"}
          </Button>
          <Button
            variant="outline"
            className={`sm:flex-1 ${tapHeight}`}
            disabled={busy}
            onClick={() => void answer("deny")}
          >
            {pending === "deny" && <Spinner data-icon="inline-start" aria-hidden />}
            Deny
          </Button>
        </div>

        <FieldSeparator />
        <div className="flex flex-col gap-2 text-sm text-muted-foreground">
          <p>
            Signed in as <span className="font-medium text-foreground">{email}</span>.{" "}
            <button
              type="button"
              className="relative font-medium text-primary underline-offset-4 after:absolute after:-inset-x-2 after:-inset-y-3 hover:underline disabled:opacity-50"
              disabled={busy}
              onClick={() => {
                forgetRecentsHere();
                startSwitch(() => signOut(returnTo));
              }}
            >
              Not you?
            </button>
          </p>
          <p>
            Either way, you&apos;ll go back to{" "}
            <span className="font-medium text-foreground">{client.redirect_host}</span>. You can take its access away at
            any time in your settings.
          </p>
        </div>
      </div>
    </AuthFrame>
  );
}
