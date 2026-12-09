"use client";

import { MailPlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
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
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import { roleLabel } from "@/lib/workspaces";

import { invite } from "./actions";

// Inviting someone by their email, as one of the roles the caller may give: its own dialog, with an Idempotency-Key,
// so a retry never invites twice. What's said is the same whether or not the address has an account.
export function InviteDialog({ workspaceId, roles }: { workspaceId: string; roles: string[] }) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  // Where focus goes back to on closing: the field's autoFocus takes it before the dialog notes where it came from.
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await invite(workspaceId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: `${String(data.get("email")).trim()} is invited`, type: "success" });
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        onClick={() => {
          setResult(undefined);
          setOpen(true);
        }}
      >
        <MailPlusIcon aria-hidden data-icon="inline-start" />
        Invite someone
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Invite someone</DialogTitle>
              <DialogDescription>
                We&apos;ll email them a link. They join once they accept, signed in with this address or signing up with
                it.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="They weren't invited"
              message={failed && formMessage(failed, ["email", "role"])}
              requestId={failed?.requestId}
            />
            <FormField id="invite-email" label="Email" error={errorFor(failed?.errors, "email")}>
              {(control) => (
                <Input
                  {...control}
                  type="email"
                  name="email"
                  autoComplete="off"
                  required
                  maxLength={254}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <FormField id="invite-role" label="Role" error={errorFor(failed?.errors, "role")}>
              {(control) => (
                <NativeSelect {...control} name="role" defaultValue="member">
                  {roles.map((r) => (
                    <NativeSelectOption key={r} value={r}>
                      {roleLabel(r)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Send invitation
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
