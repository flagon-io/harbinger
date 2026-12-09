"use client";

import { useActionState, useRef } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldDescription, FieldError, FieldGroup } from "@harbinger/ui/components/ui/field";
import { InputOTP, InputOTPGroup, InputOTPSeparator, InputOTPSlot } from "@harbinger/ui/components/input-otp";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { signInWithCode, type FormState } from "@/app/actions";
import { formMessage } from "@/lib/forms";

import { ReturnToField, tapHeight } from "./auth-frame";

// The code emailed to an address, traded for a session: signing in without a password, and the last step of signing
// up (signUp, which says so to the action, for analytics alone). It submits itself once all six digits are in, and goes
// back to returnTo, when there's one, once signed in.
export function CodeStep({
  email,
  submit,
  returnTo,
  signUp = false,
  onBack,
}: {
  email: string;
  submit: string;
  returnTo?: string;
  signUp?: boolean;
  onBack: () => void;
}) {
  const [state, verify, verifying] = useActionState<FormState, FormData>(signInWithCode, {});
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  return (
    <form ref={form} action={verify}>
      <input type="hidden" name="email" value={email} />
      <ReturnToField returnTo={returnTo} />
      {signUp && <input type="hidden" name="intent" value="signup" />}
      <FieldGroup>
        <FieldDescription>
          We sent a six-digit code to <span className="font-medium text-foreground">{email}</span>. It works for 10
          minutes.
        </FieldDescription>
        <FormField id="code" label="Code" error={state.errors?.code}>
          {(control) => (
            <InputOTP
              {...control}
              name="code"
              maxLength={6}
              inputMode="numeric"
              pattern="^[0-9]*$"
              autoComplete="one-time-code"
              // eslint-disable-next-line jsx-a11y/no-autofocus -- the code was just sent: focus goes to where it's typed
              autoFocus
              disabled={verifying}
              onComplete={() => form.current?.requestSubmit()}
            >
              {/* The slots only paint the code; the input behind them is what's marked invalid. */}
              <InputOTPGroup>
                {[0, 1, 2].map((i) => (
                  <InputOTPSlot key={i} index={i} className={tapHeight} aria-invalid={control["aria-invalid"]} />
                ))}
              </InputOTPGroup>
              <InputOTPSeparator />
              <InputOTPGroup>
                {[3, 4, 5].map((i) => (
                  <InputOTPSlot key={i} index={i} className={tapHeight} aria-invalid={control["aria-invalid"]} />
                ))}
              </InputOTPGroup>
            </InputOTP>
          )}
        </FormField>
        <FieldError>{formMessage(state, ["code"])}</FieldError>
        <Button type="submit" className={`w-full ${tapHeight}`} disabled={verifying}>
          {verifying ? (
            <>
              <Spinner data-icon="inline-start" aria-hidden="true" />
              Checking…
            </>
          ) : (
            submit
          )}
        </Button>
        <FieldDescription className="text-center">
          Wrong address?{" "}
          <button
            type="button"
            className="relative underline underline-offset-4 after:absolute after:-inset-x-2 after:-inset-y-3.5"
            onClick={onBack}
          >
            Go back
          </button>
        </FieldDescription>
      </FieldGroup>
    </form>
  );
}
