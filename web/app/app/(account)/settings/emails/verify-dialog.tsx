"use client";

import { type FormEvent, type RefObject, useRef, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from "@harbinger/ui/components/input-otp";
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
import { toast } from "@harbinger/ui/components/ui/toast";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { errorFor } from "@/lib/forms";

import type { ActionResult } from "../_settings/action-result";
import { FailedAlert } from "../_settings/failed-alert";
import { sendVerificationCode, verifyEmail } from "./actions";

// Verifying an address with the six digits emailed to it: submitted as soon as all six are in. "Send a new code"
// emails another (the one before stops working), at most one a minute: sooner, the API's answer says to wait.
// Verified, the dialog closes and a toast says so; the list shows it verified.
export function VerifyDialog({
  email,
  open,
  onOpenChange,
  finalFocus,
}: {
  email: { id: string; email: string };
  open: boolean;
  onOpenChange: (open: boolean) => void;
  // What opened it, for focus to go back to: its field's autoFocus takes focus before the dialog notes where it came from.
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [resending, setResending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const [resent, setResent] = useState(false);
  // Which went wrong, to say so: verifying, or sending a new code.
  const [sending, setSending] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await verifyEmail(email.id, code);
    setPending(false);
    setSending(false);
    setResult(res);
    if (res.ok) {
      onOpenChange(false);
      toast.add({ title: `${email.email} is verified`, type: "success" });
    } else {
      setCode("");
    }
  }

  async function resend() {
    setResending(true);
    const res = await sendVerificationCode(email.id, crypto.randomUUID());
    setResending(false);
    setSending(true);
    setResult(res.ok ? undefined : res);
    setResent(res.ok);
  }

  const codeError = errorFor(failed?.errors, "code");
  return (
    <Dialog open={open} onOpenChange={(next) => !pending && onOpenChange(next)}>
      <DialogContent finalFocus={finalFocus}>
        <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
          <DialogHeader>
            <DialogTitle>Verify your address</DialogTitle>
            <DialogDescription>
              Enter the six-digit code we emailed to{" "}
              <span className="font-medium break-all text-foreground">{email.email}</span>. It works for ten minutes.
            </DialogDescription>
          </DialogHeader>
          <FailedAlert
            title={sending ? "No new code was sent" : "It isn't verified yet"}
            message={failed && !codeError ? failed.message : undefined}
            requestId={failed?.requestId}
          />
          <FormField id={`code-${email.id}`} label="Code" error={codeError}>
            {(control) => (
              <InputOTP
                {...control}
                name="code"
                maxLength={6}
                inputMode="numeric"
                pattern="^[0-9]*$"
                autoComplete="one-time-code"
                // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                autoFocus
                disabled={pending}
                value={code}
                onChange={setCode}
                onComplete={() => form.current?.requestSubmit()}
              >
                <InputOTPGroup>
                  {[0, 1, 2].map((i) => (
                    <InputOTPSlot key={i} index={i} aria-invalid={control["aria-invalid"]} />
                  ))}
                </InputOTPGroup>
                <InputOTPSeparator />
                <InputOTPGroup>
                  {[3, 4, 5].map((i) => (
                    <InputOTPSlot key={i} index={i} aria-invalid={control["aria-invalid"]} />
                  ))}
                </InputOTPGroup>
              </InputOTP>
            )}
          </FormField>
          <div className="flex flex-wrap items-center text-sm text-muted-foreground">
            <p role="status">
              {resent ? "A new code is on its way. The one before no longer works." : "No email? Check your spam, or"}
            </p>
            {!resent && (
              <Button
                type="button"
                variant="link"
                className={tapHeight}
                disabled={resending || pending}
                onClick={resend}
              >
                send a new code
              </Button>
            )}
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)} disabled={pending}>
              Later
            </Button>
            <Button type="submit" disabled={pending || code.length < 6}>
              {pending && <Spinner aria-hidden />}
              Verify
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
