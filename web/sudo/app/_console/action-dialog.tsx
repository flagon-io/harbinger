"use client";

import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { getPasskey, passkeyError, passkeysSupported } from "@harbinger/config/webauthn";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/lib/action-result";
import { actionWords, REASON_MAX_LENGTH, type ActionArgs, type ActionKind } from "@/lib/actions";
import { SESSION_REFUSED_PATH } from "@/lib/session";

import { performAction, startConfirmation } from "../actions";

/** How many times the console asks for the key over one action before it gives up: the API may want it again once. */
const ATTEMPTS = 2;

/**
 * Takes one action, confirmed with the operator's key: the API's challenge over the action, the key's answer from the
 * browser, then the action with it. A 401 asking for the key again asks again, once; a session the API refused goes
 * to sign in.
 */
async function confirmed(kind: ActionKind, args: ActionArgs): Promise<ActionResult> {
  if (!passkeysSupported()) {
    return { ok: false, message: "This browser can't use passkeys, and every action here needs yours." };
  }
  for (let attempt = 0; attempt < ATTEMPTS; attempt++) {
    const started = await startConfirmation(kind, args);
    if (!started.ok) {
      return started;
    }
    let credential: Record<string, unknown>;
    try {
      credential = await getPasskey(started.options);
    } catch (error) {
      return { ok: false, message: passkeyError(error) };
    }
    const res = await performAction(kind, args, started.id, credential);
    if (res.ok || !res.confirm) {
      return res;
    }
  }
  return { ok: false, message: "Your key's confirmation wasn't taken. Try again." };
}

/**
 * An action's button, and the dialog it opens: what it does, a reason (the operator log keeps it), then the browser's
 * own prompt for the key. The dialog stays open, its button busy, until it's done; what went wrong is shown in it.
 * labelledBy names the row a button is for, where every row's reads the same.
 */
export function ActionDialog({
  kind,
  args,
  description,
  destructive = true,
  id,
  labelledBy,
  variant = "outline",
}: {
  kind: ActionKind;
  args: Omit<ActionArgs, "reason">;
  description: string;
  destructive?: boolean;
  id?: string;
  labelledBy?: string;
  variant?: "outline" | "destructive" | "default";
}) {
  const router = useRouter();
  const words = actionWords[kind];
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const reason = String(new FormData(event.currentTarget).get("reason") ?? "");
    setPending(true);
    let res: ActionResult;
    try {
      res = await confirmed(kind, { ...args, reason });
    } finally {
      setPending(false);
    }
    if (!res.ok && res.signedOut) {
      router.push(SESSION_REFUSED_PATH);
      return;
    }
    setResult(res);
    if (res.ok) {
      setOpen(false);
      toast.add({ title: words.done, type: "success" });
    }
  }

  const fieldId = `${id ?? kind}-reason`;
  return (
    <>
      <Button
        ref={opener}
        id={id}
        size="sm"
        variant={variant}
        aria-labelledby={id && labelledBy ? `${id} ${labelledBy}` : undefined}
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        {words.label}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{words.title}</DialogTitle>
              <DialogDescription>{description}</DialogDescription>
            </DialogHeader>
            {failed && !failed.errors?.reason && (
              <Alert variant="destructive">
                <AlertTitle>It wasn&apos;t done</AlertTitle>
                <AlertDescription>
                  <p>{failed.message}</p>
                  {failed.requestId && (
                    <p className="text-xs">
                      Request ID: <code className="font-mono">{failed.requestId}</code>
                    </p>
                  )}
                </AlertDescription>
              </Alert>
            )}
            <FormField
              id={fieldId}
              label="Reason"
              description="Why, for the operator log: a case's reference, and what was asked. The person never sees it."
              error={failed?.errors?.reason}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="reason"
                  required
                  maxLength={REASON_MAX_LENGTH}
                  rows={3}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its one field
                  autoFocus
                />
              )}
            </FormField>
            <p className="text-sm text-muted-foreground">
              Your browser asks for your passkey next, for this action alone.
            </p>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" variant={destructive ? "destructive" : "default"} disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {words.confirm}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
