"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { errorFor, formMessage } from "@/lib/forms";
import { PASSWORD_MAX_LENGTH, PASSWORD_RULE, PASSWORD_SHORT_MIN_LENGTH } from "@/lib/password";

import type { ActionResult } from "../_settings/action-result";
import { FailedAlert } from "../_settings/failed-alert";
import { useStepUp } from "../_settings/step-up";
import { setPassword } from "./actions";

// Changing your password, or setting one if you sign in only by codes (hasPassword says which: only a change needs
// the current one). It confirms it's you first when the API asks. Done, the fields are cleared and a toast says what
// else happened: every other session signed out, every token revoked. The username field is hidden, for password
// managers to file the new password under the right account.
export function PasswordForm({ email, hasPassword }: { email: string; hasPassword: boolean }) {
  const withStepUp = useStepUp();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const target = event.currentTarget;
    const data = new FormData(target);
    setPending(true);
    const res = await withStepUp(() => setPassword(data));
    setPending(false);
    setResult(res);
    if (res.ok) {
      target.reset();
      toast.add({
        title: hasPassword ? "Your password is changed" : "Your password is set",
        description: "Every other session is signed out, and your personal access tokens are revoked.",
        type: "success",
      });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title={hasPassword ? "Your password wasn't changed" : "Your password wasn't set"}
        message={failed && formMessage(failed, ["current_password", "password"])}
        requestId={failed?.requestId}
      />
      <input type="email" name="username" autoComplete="username" value={email} readOnly hidden />
      <FieldGroup>
        {hasPassword && (
          <FormField
            id="current-password"
            label="Current password"
            error={errorFor(failed?.errors, "current_password")}
          >
            {(control) => (
              <Input
                {...control}
                type="password"
                name="current_password"
                autoComplete="current-password"
                required
                className="sm:max-w-md"
              />
            )}
          </FormField>
        )}
        <FormField
          id="new-password"
          label="New password"
          description={PASSWORD_RULE}
          error={errorFor(failed?.errors, "password")}
        >
          {(control) => (
            <Input
              {...control}
              type="password"
              name="password"
              autoComplete="new-password"
              required
              minLength={PASSWORD_SHORT_MIN_LENGTH}
              maxLength={PASSWORD_MAX_LENGTH}
              className="sm:max-w-md"
            />
          )}
        </FormField>
      </FieldGroup>
      <div className="flex justify-end border-t pt-4">
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {hasPassword ? "Change password" : "Set password"}
        </Button>
      </div>
    </form>
  );
}
