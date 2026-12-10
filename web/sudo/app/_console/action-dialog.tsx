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
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/lib/action-result";
import {
  actionWords,
  grantFormArgs,
  grantKinds,
  REASON_MAX_LENGTH,
  type ActionArgs,
  type ActionKind,
} from "@/lib/actions";
import { grantKindLabel } from "@/lib/present";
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

/** The fields an action asks for besides its reason: a grant's kind and its end, or a grant's new end. */
const fieldsOf: Partial<Record<ActionKind, { kind?: true; end?: true }>> = {
  "grant-complimentary": { kind: true, end: true },
  "change-complimentary-end": { end: true },
};

/**
 * An action's button, and the dialog it opens: what it does, what it needs besides (a grant's kind and end), a
 * reason (the operator log keeps it), then the browser's own prompt for the key. The dialog stays open, its button
 * busy, until it's done; what went wrong is shown in it, beside the field it's about where there is one. labelledBy
 * names the row a button is for, where every row's reads the same. endsOn is the end a change starts from, a day.
 */
export function ActionDialog({
  kind,
  args,
  description,
  destructive = true,
  endsOn,
  id,
  labelledBy,
  variant = "outline",
}: {
  kind: ActionKind;
  args: Omit<ActionArgs, "reason" | "grantKind" | "endsAt">;
  description: string;
  destructive?: boolean;
  endsOn?: string;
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
    const data = new FormData(event.currentTarget);
    const reason = String(data.get("reason") ?? "");
    const given = grantFormArgs(kind, data, new Date());
    setPending(true);
    let res: ActionResult;
    try {
      res = await confirmed(kind, { ...args, ...given, reason });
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

  const prefix = id ?? kind;
  const fieldId = `${prefix}-reason`;
  const fields = fieldsOf[kind] ?? {};
  const shownError =
    failed?.errors?.reason || (fields.kind && failed?.errors?.kind) || (fields.end && failed?.errors?.ends_at);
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
            {failed && !shownError && (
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
            {fields.kind && (
              <FormField
                id={`${prefix}-kind`}
                label="What it gives"
                description="Pay as you go's capacity with nothing billed, or no limits at all. It ends any grant standing."
                error={failed?.errors?.kind}
              >
                {(control) => (
                  <NativeSelect
                    {...control}
                    name="kind"
                    required
                    defaultValue={grantKinds[0]}
                    className="w-full"
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus
                  >
                    {grantKinds.map((k) => (
                      <NativeSelectOption key={k} value={k}>
                        {grantKindLabel(k)}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                )}
              </FormField>
            )}
            {fields.end && (
              <FormField
                id={`${prefix}-ends-on`}
                label="Ends on (UTC)"
                description="It lapses as that day starts, in UTC. Leave it empty for no end."
                error={failed?.errors?.ends_at}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="ends_on"
                    type="date"
                    defaultValue={endsOn}
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                    autoFocus={!fields.kind}
                  />
                )}
              </FormField>
            )}
            <FormField
              id={fieldId}
              label="Reason"
              description={`Why, for the operator log: a case's reference, and what was asked. ${
                kind.endsWith("complimentary") ? "The workspace's owners never see it." : "The person never sees it."
              }`}
              error={failed?.errors?.reason}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="reason"
                  required
                  maxLength={REASON_MAX_LENGTH}
                  rows={3}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus={!fields.kind && !fields.end}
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
