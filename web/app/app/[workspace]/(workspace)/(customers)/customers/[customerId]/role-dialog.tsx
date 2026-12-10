"use client";

import { UserPlusIcon } from "lucide-react";
import { type FormEvent, useCallback, useRef, useState } from "react";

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
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { CUSTOMER_ROLES, roleDescription, roleLabel } from "@/lib/customers";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { RecordPicker } from "@/app/[workspace]/(workspace)/_crm/record-picker";
import { findContacts } from "@/app/[workspace]/(workspace)/_crm/search-actions";
import { addRole } from "../actions";

// Giving a contact a role on the customer, in its own dialog: anyone from the workspace's contacts, searched by name,
// and what they do for it. With an Idempotency-Key, so a retry never adds the role twice.
export function RoleDialog({
  workspaceId,
  customerId,
  customerName,
}: {
  workspaceId: string;
  customerId: string;
  customerName: string;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [role, setRole] = useState<string>("primary");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const find = useCallback((q: string) => findContacts(workspaceId, q), [workspaceId]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await addRole(workspaceId, customerId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      toast.add({ title: `They're ${roleLabel(role).toLowerCase()} for ${customerName}`, type: "success" });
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
        <UserPlusIcon aria-hidden data-icon="inline-start" />
        Add someone
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Add someone</DialogTitle>
              <DialogDescription>
                Someone from your contacts who acts for {customerName}. One person can hold several roles, and act for
                several customers.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="They weren't added"
              message={failed && formMessage(failed, ["contact_id", "role"])}
              requestId={failed?.requestId}
            />
            <FormField id="role-contact" label="Contact" error={errorFor(failed?.errors, "contact_id")}>
              {(control) => (
                <RecordPicker
                  control={control}
                  name="contact_id"
                  find={find}
                  placeholder="Find a contact"
                  empty="No contact by that name. Add them as a contact first."
                />
              )}
            </FormField>
            <FormField
              id="role-role"
              label="Role"
              description={roleDescription(role)}
              error={errorFor(failed?.errors, "role")}
            >
              {(control) => (
                <NativeSelect {...control} name="role" value={role} onChange={(e) => setRole(e.target.value)}>
                  {CUSTOMER_ROLES.map((r) => (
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
                Add
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
