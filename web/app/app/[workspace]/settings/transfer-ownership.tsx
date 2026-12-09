"use client";

import { type FormEvent, useState } from "react";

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
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { displayName } from "@/lib/account";
import type { Member, Workspace } from "@/lib/api";

import { transferOwnership } from "@/app/[workspace]/(workspace)/members/actions";

// Handing the workspace over, in one dialog: the member chosen becomes an owner, and you an admin. Two of the API's
// ordinary role changes, so it's never left without an owner in between.
export function TransferOwnership({ workspace, candidates }: { workspace: Workspace; candidates: Member[] }) {
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const failed = result && !result.ok ? result : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await transferOwnership(workspace.id, chosen);
    setPending(false);
    setResult(res);
    if (res.ok) {
      setOpen(false);
      toast.add({ title: `${workspace.name} is handed over`, type: "success" });
    }
  }

  return (
    <>
      <Button
        variant="outline"
        size="sm"
        disabled={candidates.length === 0}
        onClick={() => {
          setChosen(candidates[0]?.id ?? "");
          setResult(undefined);
          setOpen(true);
        }}
      >
        Transfer
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md">
          <form onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Transfer {workspace.name}</DialogTitle>
              <DialogDescription>
                They become an owner, and you become an admin: you keep managing its people, but no longer its address
                or whether it exists.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert title="It wasn't handed over" message={failed?.message} requestId={failed?.requestId} />
            <FormField id="transfer-to" label="New owner">
              {(control) => (
                <NativeSelect {...control} value={chosen} onChange={(e) => setChosen(e.target.value)}>
                  {candidates.map((m) => (
                    <NativeSelectOption key={m.id} value={m.id}>
                      {displayName(m.name, m.email)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending || chosen === ""}>
                {pending && <Spinner aria-hidden />}
                Transfer ownership
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
