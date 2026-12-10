"use client";

import { type FormEvent, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { FieldError } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";

import { recoverWithCode } from "./sso-actions";

// An owner's way in should the identity provider fail: one of their recovery codes, entered here, gives an hour in
// the workspace to fix single sign-on or stop requiring it. Out of the way until it's wanted: a link's look, then the
// field.
export function RecoveryCode({ workspaceId, slug }: { workspaceId: string; slug: string }) {
  const [open, setOpen] = useState(false);
  const [code, setCode] = useState("");
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    setFailed(undefined);
    // Worked, it goes on to the workspace's settings; only a failure comes back.
    const res = await recoverWithCode(workspaceId, slug, code);
    setPending(false);
    if (!res.ok) {
      setFailed(res);
    }
  }

  if (!open) {
    return (
      <button
        type="button"
        className="relative text-sm font-medium text-primary underline-offset-4 after:absolute after:inset-x-0 after:-inset-y-3 hover:underline"
        onClick={() => setOpen(true)}
      >
        Use a recovery code
      </button>
    );
  }
  return (
    <form onSubmit={submit} className="flex w-full max-w-sm flex-col gap-3 text-left">
      <FormField
        id="recovery-code"
        label="Recovery code"
        description="One of the codes you saved when single sign-on was required. It works once, and gives you an hour to fix single sign-on."
        error={failed?.errors?.code}
      >
        {(control) => (
          <Input
            {...control}
            name="code"
            autoComplete="one-time-code"
            autoCapitalize="none"
            spellCheck={false}
            required
            maxLength={32}
            // eslint-disable-next-line jsx-a11y/no-autofocus -- it was just asked for: focus goes to its field
            autoFocus
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
        )}
      </FormField>
      {failed && !failed.errors?.code && <FieldError>{failed.message}</FieldError>}
      <div className="flex justify-end gap-2">
        <Button type="button" variant="outline" disabled={pending} onClick={() => setOpen(false)}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending || code.trim() === ""}>
          {pending && <Spinner aria-hidden />}
          Use code
        </Button>
      </div>
    </form>
  );
}
