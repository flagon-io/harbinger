"use client";

import { CheckIcon, ChevronRightIcon, CircleIcon, EyeIcon, EyeOffIcon } from "lucide-react";
import { useActionState, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup, FieldSeparator } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
} from "@harbinger/ui/components/ui/input-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { signUp, type FormState } from "@/app/actions";
import { formMessage } from "@/lib/forms";
import {
  PASSWORD_MAX_LENGTH,
  PASSWORD_SHORT_MIN_LENGTH,
  type PasswordHint,
  passwordHint,
  passwordHintText,
} from "@/lib/password";
import { withReturnTo } from "@/lib/return-to";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { AuthFrame, AuthSwitch, tapHeight } from "./auth-frame";
import { CodeStep } from "./code-step";
import { SocialButtons } from "./social";

// Signing up: an address, a password and a name, then the code emailed to the address, which proves it and makes the
// account. Next is the first workspace: everything happens in one. Its card is the wide one, so the hints under the
// fields have room; the code step keeps it, so the two steps read as one page.
//
// Sent here by a page to come back to (returnTo, a path on the app already checked), it goes back there instead. The
// policies it names are www's (www, this environment's, once the request is read; until then, their names alone).
export function SignupForm({ returnTo, www }: { returnTo?: string; www?: string }) {
  const [state, submit, submitting] = useActionState<FormState, FormData>(signUp, {});
  const [changing, setChanging] = useState(false);
  const form = useRef<HTMLFormElement>(null);
  const [stamp, renew] = useIdempotencyKey();
  useFocusFirstInvalid(form, state);
  // The password is held here, so its hint follows each keystroke. Every settled submit clears it, as resetting the
  // form after its action always has: the server never hands a password back.
  const [password, setPassword] = useState("");
  const [shown, setShown] = useState(false);
  const [settled, setSettled] = useState(state);
  if (settled !== state) {
    setSettled(state);
    setPassword("");
    setShown(false);
  }
  const hint = passwordHint(password);
  const verifying = state.step === "code" && state.email && !changing;
  return (
    <AuthFrame
      home={www}
      width="wide"
      title={verifying ? "Check your email" : "Create your account"}
      subtitle={
        verifying
          ? "One last step: confirm it's your address."
          : returnTo
            ? "Your account first, then back to where you were."
            : "Your account first, then your first workspace."
      }
      footer={
        <AuthSwitch prompt="Already have an account?" href={withReturnTo("/login", returnTo)}>
          Sign in
        </AuthSwitch>
      }
    >
      {verifying ? (
        <CodeStep
          email={state.email!}
          submit="Create account"
          signUp
          returnTo={returnTo}
          onBack={() => {
            // Back to the form is a new sign-up: submitting again sends a fresh code.
            renew();
            setChanging(true);
          }}
        />
      ) : (
        <FieldGroup>
          <SocialButtons />
          <FieldSeparator>or</FieldSeparator>
          <form
            ref={form}
            action={(data) => {
              setChanging(false);
              stamp(data);
              submit(data);
            }}
          >
            <FieldGroup>
              <FormField
                id="email"
                label="Email"
                description="We'll send a code to it, to make sure it's yours."
                error={state.errors?.email}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="email"
                    type="email"
                    autoComplete="email"
                    required
                    // eslint-disable-next-line jsx-a11y/no-autofocus -- the page is this form: focus starts in its first field
                    autoFocus
                    className={tapHeight}
                    defaultValue={state.values?.email}
                  />
                )}
              </FormField>
              <FormField
                id="password"
                label="Password"
                description={<PasswordHintLine hint={hint} />}
                error={state.errors?.password}
              >
                {(control) => (
                  <InputGroup className={tapHeight}>
                    <InputGroupInput
                      {...control}
                      name="password"
                      type={shown ? "text" : "password"}
                      autoComplete="new-password"
                      autoCapitalize="none"
                      autoCorrect="off"
                      spellCheck={false}
                      required
                      minLength={PASSWORD_SHORT_MIN_LENGTH}
                      maxLength={PASSWORD_MAX_LENGTH}
                      className="h-full"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                    />
                    <InputGroupAddon align="inline-end">
                      {/* The hit area reaches past the icon, to a finger's 44 pixels. */}
                      <InputGroupButton
                        size="icon-sm"
                        aria-label="Show password"
                        aria-pressed={shown}
                        aria-controls={control.id}
                        className="relative after:absolute after:-inset-1.5"
                        onClick={() => setShown((s) => !s)}
                      >
                        {shown ? <EyeOffIcon /> : <EyeIcon />}
                      </InputGroupButton>
                    </InputGroupAddon>
                  </InputGroup>
                )}
              </FormField>
              <FormField
                id="name"
                label="Name"
                description="How people in your workspaces will see you."
                error={state.errors?.name}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="name"
                    autoComplete="name"
                    maxLength={100}
                    required
                    className={tapHeight}
                    defaultValue={state.values?.name}
                  />
                )}
              </FormField>
              <FieldError>{formMessage(state, ["email", "password", "name"])}</FieldError>
              <div className="flex flex-col gap-4">
                <Button type="submit" className={`w-full ${tapHeight}`} disabled={submitting}>
                  {submitting ? (
                    <>
                      <Spinner data-icon="inline-start" aria-hidden="true" />
                      Creating your account…
                    </>
                  ) : (
                    <>
                      Create account
                      <ChevronRightIcon data-icon="inline-end" />
                    </>
                  )}
                </Button>
                <p className="text-center text-xs/relaxed text-balance text-muted-foreground">
                  By creating an account, you agree to the <Policy www={www} path="/terms" label="Terms of Service" />{" "}
                  and the <Policy www={www} path="/privacy" label="Privacy Policy" />. We&apos;ll send you
                  account-related emails.
                </p>
              </div>
            </FieldGroup>
          </form>
        </FieldGroup>
      )}
    </AuthFrame>
  );
}

// The hint under the password, as it's typed: the rule in one line, ticked once the password keeps to it. A screen
// reader hears it whole on focus (the field's description), and only once more, when it's met, rather than at every
// keystroke.
function PasswordHintLine({ hint }: { hint: PasswordHint }) {
  const Icon = hint.ok ? CheckIcon : CircleIcon;
  return (
    <span className={`flex gap-1.5 ${hint.ok ? "text-foreground" : ""}`}>
      {/* As tall as a line, so the icon sits by the first when the rule wraps. */}
      <span className="flex h-lh w-4 shrink-0 items-center justify-center">
        <Icon aria-hidden="true" className={hint.ok ? "size-4" : "size-3"} />
      </span>
      {passwordHintText(hint)}
      <span className="sr-only" aria-live="polite">
        {hint.ok ? "The password keeps to the rule." : ""}
      </span>
    </span>
  );
}

// One of www's policies, linked once www's address is known, its name alone until then.
function Policy({ www, path, label }: { www?: string; path: string; label: string }) {
  return www ? (
    <a href={www + path} className="underline underline-offset-4 hover:text-foreground">
      {label}
    </a>
  ) : (
    <>{label}</>
  );
}
