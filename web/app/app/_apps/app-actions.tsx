"use client";

import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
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
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { useStepUp } from "@/app/(account)/settings/_settings/step-up";

import { deleteApp, publishApp } from "./actions";

// Publishing an app's draft, asked first: a published version never changes.
export function PublishDraft({ appId, versionId, version }: { appId: string; versionId: string; version: string }) {
  return (
    <ConfirmButton
      label={`Publish version ${version}`}
      variant="default"
      destructive={false}
      title={`Publish version ${version}?`}
      description="It becomes what people agree to and workspaces install, and it never changes again: your next change starts the next version. A workspace it's installed on gets it at once, unless it asks for more than the workspace accepted: then its owners and admins are asked first."
      confirm="Publish"
      action={async () => {
        const res = await publishApp(appId, versionId);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => toast.add({ title: `Version ${version} published`, type: "success" })}
    />
  );
}

// Deleting an app: a dialog of its own, asking for its slug typed out, and, when the session is older than the API
// allows for it, for the person to confirm it's them, then trying once more. Deleted, it's back to the list.
export function DeleteApp({ appId, name, slug, back }: { appId: string; name: string; slug: string; back: string }) {
  const router = useRouter();
  const withStepUp = useStepUp();
  const [open, setOpen] = useState(false);
  const opener = useRef<HTMLButtonElement>(null);
  const [typed, setTyped] = useState("");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const failed = result && !result.ok ? result : undefined;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await withStepUp(() => deleteApp(appId));
    if (res.ok) {
      toast.add({ title: `${name} deleted`, type: "success" });
      router.push(back);
      return;
    }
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
              <DialogTitle>Delete {name}?</DialogTitle>
              <DialogDescription>
                Its client secrets are revoked and its tokens stop working at once. Nobody can let it in or install it
                again, it stops working wherever it&apos;s installed, and its slug is never used again. It can&apos;t be
                undone.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert title="The app wasn't deleted" message={failed?.message} requestId={failed?.requestId} />
            <FormField
              id="delete-app-confirm"
              label={
                <>
                  Type <span className="font-mono">{slug}</span> to confirm
                </>
              }
            >
              {(control) => (
                <Input
                  {...control}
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
              <Button type="submit" variant="destructive" disabled={pending || typed.trim() !== slug}>
                {pending && <Spinner aria-hidden />}
                Delete app
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
