"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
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
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { confirmsAddress } from "@/lib/account-deletion";
import { errorFor, formMessage } from "@/lib/forms";

import type { ActionResult } from "../_settings/action-result";
import { FailedAlert } from "../_settings/failed-alert";
import { useStepUp } from "../_settings/step-up";
import { deleteAccount } from "./actions";

// Deleting your account: a dialog of its own, asking for your primary address typed out, and, when the session is
// older than the API allows for it, for you to confirm it's you, then trying once more. Done, it's on to sign in.
// disabled while a workspace still needs you: the page says which, and how to free it.
export function DeleteAccount({ email, deletes, disabled }: { email: string; deletes: number; disabled: boolean }) {
  const withStepUp = useStepUp();
  const [open, setOpen] = useState(false);
  // Where focus goes back to on closing: the field's autoFocus takes it before the dialog notes where it came from.
  const opener = useRef<HTMLButtonElement>(null);
  const [typed, setTyped] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const failed = result && !result.ok ? result : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await withStepUp(() => deleteAccount(typed));
    setPending(false);
    setResult(res);
  }

  return (
    <>
      <Button
        ref={opener}
        variant="destructive"
        size="sm"
        disabled={disabled}
        onClick={() => {
          setTyped("");
          setResult(undefined);
          setOpen(true);
        }}
      >
        Delete account
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Delete your account?</DialogTitle>
              <DialogDescription>{consequences(deletes)}</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="Your account wasn't deleted"
              message={failed && formMessage(failed, ["confirm"])}
              requestId={failed?.requestId}
            />
            <FormField
              id="delete-account-confirm"
              label={
                <>
                  Type <span className="font-mono break-all">{email}</span> to confirm
                </>
              }
              error={errorFor(failed?.errors, "confirm")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="confirm"
                  type="email"
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                  className="font-mono"
                  value={typed}
                  onChange={(e) => setTyped(e.target.value)}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" variant="destructive" disabled={pending || !confirmsAddress(typed, email)}>
                {pending && <Spinner aria-hidden />}
                Delete account
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

// What deleting does, with how many workspaces go with it.
function consequences(deletes: number): string {
  const workspaces =
    deletes === 0
      ? ""
      : deletes === 1
        ? ", deleting the one only you are in"
        : `, deleting the ${deletes} only you are in`;
  return `You're signed out everywhere, your tokens and the apps you've let in stop working, and you leave every workspace${workspaces}. It can't be undone.`;
}
