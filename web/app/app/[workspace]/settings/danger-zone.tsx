"use client";

import { CrownIcon, LogOutIcon, Trash2Icon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { FormField } from "@harbinger/ui/components/form-field";
import { SettingsSection } from "@harbinger/ui/components/settings-section";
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

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@/app/(account)/settings/_settings/list-row";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";
import type { Member, Workspace } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { can } from "@/lib/workspaces";

import { deleteWorkspace, leaveWorkspace } from "./actions";
import { TransferOwnership } from "./transfer-ownership";

// What can't be undone: handing the workspace over (its owners, to another member), leaving it (anyone, but never
// its last owner, who hands it over first), and deleting it (its owners alone). candidates are who it can go to.
export function DangerZone({ workspace, candidates }: { workspace: Workspace; candidates?: Member[] }) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
        {candidates && (
          <ListRow
            icon={<CrownIcon />}
            title="Transfer ownership"
            description={
              candidates.length > 0
                ? "Make another member an owner, and become an admin yourself."
                : "There's nobody else in it to hand it to yet: invite someone first."
            }
            actions={<TransferOwnership workspace={workspace} candidates={candidates} />}
          />
        )}
        <ListRow
          icon={<LogOutIcon />}
          title="Leave this workspace"
          description="You lose your access to it at once. To come back, someone in it invites you again."
          actions={<LeaveWorkspace workspace={workspace} />}
        />
        {can(workspace.role, "administer") && (
          <ListRow
            icon={<Trash2Icon />}
            title="Delete this workspace"
            description="Everything in it goes, for everyone, and can't be brought back. Its address is free at once."
            actions={<DeleteWorkspace workspace={workspace} />}
          />
        )}
      </SettingsList>
    </SettingsSection>
  );
}

function LeaveWorkspace({ workspace }: { workspace: Workspace }) {
  return (
    <ConfirmButton
      label="Leave"
      variant="outline"
      title={`Leave ${workspace.name}?`}
      description="You lose your access to it at once, and nothing of yours in it is deleted. To come back, someone in it invites you again."
      confirm="Leave workspace"
      action={async () => {
        const res = await leaveWorkspace(workspace.id);
        return res.ok ? undefined : res;
      }}
    />
  );
}

// Deleting: a dialog of its own, asking for the slug typed out, and, when the session is older than the API allows
// for it, for the person to confirm it's them, then trying once more.
function DeleteWorkspace({ workspace }: { workspace: Workspace }) {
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
    const res = await withStepUp(() => deleteWorkspace(workspace.id, typed));
    setPending(false);
    setResult(res);
  }

  return (
    <>
      <Button
        ref={opener}
        variant="destructive"
        size="sm"
        onClick={() => {
          setTyped("");
          setResult(undefined);
          setOpen(true);
        }}
      >
        Delete
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Delete {workspace.name}?</DialogTitle>
              <DialogDescription>
                Its members, invitations and everything in it go, for everyone, at once. It can&apos;t be undone.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The workspace wasn't deleted"
              message={failed && formMessage(failed, ["confirm"])}
              requestId={failed?.requestId}
            />
            <FormField
              id="delete-confirm"
              label={
                <>
                  Type <span className="font-mono">{workspace.slug}</span> to confirm
                </>
              }
              error={errorFor(failed?.errors, "confirm")}
            >
              {(control) => (
                <Input
                  {...control}
                  name="confirm"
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
              <Button type="submit" variant="destructive" disabled={pending || typed.trim() !== workspace.slug}>
                {pending && <Spinner aria-hidden />}
                Delete workspace
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
