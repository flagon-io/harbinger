"use client";

import { useActionState, useEffect, useRef } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Alert, AlertDescription, AlertTitle } from "@harbinger/ui/components/ui/alert";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { formMessage } from "@/lib/forms";

import { AuthFrame, AuthSwitch } from "../_auth/auth-frame";
import { type SSOFormState, startForEmail } from "./actions";

// Signing in through a workspace's single sign-on: the address first, whose domain says which workspace's identity
// provider to go to. The action answers the provider's address, and the page goes there itself (a form's redirect to
// another origin is blocked by form-action 'self'), its button busy until it's gone. `failed` is why the last try
// didn't work, when the callback or a workspace's link sent them back here saying so.
export function SSOForm({ home, failed }: { home?: string; failed?: string }) {
  const [state, start, starting] = useActionState<SSOFormState, FormData>(startForEmail, {});
  const form = useRef<HTMLFormElement>(null);
  useFocusFirstInvalid(form, state);
  const leaving = Boolean(state.redirectTo);
  useEffect(() => {
    if (state.redirectTo) {
      window.location.assign(state.redirectTo);
    }
  }, [state.redirectTo]);
  return (
    <AuthFrame
      home={home}
      title="Sign in with single sign-on"
      subtitle="Through your workspace's identity provider, at your work address."
      footer={
        <AuthSwitch prompt="No single sign-on?" href="/login">
          Sign in another way
        </AuthSwitch>
      }
    >
      <form ref={form} action={start}>
        <FieldGroup>
          {failed && !state.message && !leaving && (
            <Alert variant="destructive">
              <AlertTitle>You weren&apos;t signed in</AlertTitle>
              <AlertDescription>{failed}</AlertDescription>
            </Alert>
          )}
          <FormField id="email" label="Work email address" error={state.errors?.email}>
            {(control) => (
              <Input
                {...control}
                name="email"
                type="email"
                autoComplete="username"
                required
                // eslint-disable-next-line jsx-a11y/no-autofocus -- the page is this form: focus starts in its first field
                autoFocus
                className={tapHeight}
                defaultValue={state.values?.email}
              />
            )}
          </FormField>
          <FieldError>{formMessage(state, ["email"])}</FieldError>
          <Button type="submit" className={`w-full ${tapHeight}`} disabled={starting || leaving}>
            {starting || leaving ? "Going to your identity provider…" : "Continue"}
          </Button>
        </FieldGroup>
      </form>
    </AuthFrame>
  );
}
