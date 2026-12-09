"use client";

import { LogOutIcon, Trash2Icon } from "lucide-react";
import { type FormEvent, useState } from "react";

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

import type { ActionResult } from "@/app/settings/_settings/action-result";
import { FailedAlert } from "@/app/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@/app/settings/_settings/list-row";
import { useStepUp } from "@/app/settings/_settings/step-up";
import type { Workspace } from "@/lib/api";
import { errorFor, formMessage } from "@/lib/forms";
import { can } from "@/lib/workspaces";

import { deleteWorkspace, leaveWorkspace } from "./actions";

// What can't be undone: leaving the workspace (anyone, but never its last owner, who makes someone else an owner
// first), and deleting it (its owners alone).
export function DangerZone({ workspace }: { workspace: Workspace }) {
  return (
    <SettingsSection id="danger" title="Danger zone" destructive>
      <SettingsList label="Danger zone">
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
        <DialogContent className="sm:max-w-md">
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
