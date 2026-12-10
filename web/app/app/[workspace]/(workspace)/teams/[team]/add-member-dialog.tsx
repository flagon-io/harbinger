"use client";

import { UserPlusIcon } from "lucide-react";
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
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { displayName } from "@/lib/account";
import type { Member } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { TEAM_ROLES, teamRoleLabel } from "@/lib/teams";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { addTeamMember } from "../actions";

// Adding someone to the team: one of the workspace's members not in it yet, as a member or a maintainer, in its own
// dialog, with an Idempotency-Key, so a retry never adds them twice. With nobody left to add, it says so instead.
export function AddTeamMemberDialog({
  workspaceId,
  teamId,
  candidates,
}: {
  workspaceId: string;
  teamId: string;
  candidates: Member[];
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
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
    const res = await addTeamMember(workspaceId, teamId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      setOpen(false);
      const added = candidates.find((m) => m.id === data.get("user_id"));
      toast.add({
        title: `${added ? displayName(added.name, added.email) : "They"} ${added ? "is" : "are"} in the team`,
        type: "success",
      });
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
                {candidates.length > 0
                  ? "Anyone in the workspace can be in its teams. To add someone from outside it, invite them to the workspace first."
                  : "Everyone in the workspace is in this team already. To add someone else, invite them to the workspace first."}
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="They weren't added"
              message={failed && formMessage(failed, ["user_id", "role"])}
              requestId={failed?.requestId}
            />
            {candidates.length > 0 && (
              <>
                <FormField id="team-member-user" label="Person" error={errorFor(failed?.errors, "user_id")}>
                  {(control) => (
                    <NativeSelect {...control} name="user_id" required>
                      {candidates.map((m) => (
                        <NativeSelectOption key={m.id} value={m.id}>
                          {m.name ? `${m.name} (${m.email})` : m.email}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  )}
                </FormField>
                <FormField
                  id="team-member-role"
                  label="Role in the team"
                  description="A maintainer changes the team and chooses who's in it."
                  error={errorFor(failed?.errors, "role")}
                >
                  {(control) => (
                    <NativeSelect {...control} name="role" defaultValue="member">
                      {TEAM_ROLES.map((r) => (
                        <NativeSelectOption key={r} value={r}>
                          {teamRoleLabel(r)}
                        </NativeSelectOption>
                      ))}
                    </NativeSelect>
                  )}
                </FormField>
              </>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                {candidates.length > 0 ? "Cancel" : "Close"}
              </Button>
              {candidates.length > 0 && (
                <Button type="submit" disabled={pending}>
                  {pending && <Spinner aria-hidden />}
                  Add to team
                </Button>
              )}
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
