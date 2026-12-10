"use client";

import { PlusIcon } from "lucide-react";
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
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createTeam } from "./actions";

// Making a team, for owners and admins: its name, and what it's for, in its own dialog, with an Idempotency-Key, so a
// retry never makes two. Once it's made, its page opens, to add people to it.
export function NewTeamDialog({ slug, workspaceId }: { slug: string; workspaceId: string }) {
  const [stamp] = useIdempotencyKey();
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
    // On success the action goes on to the team's page; only what went wrong comes back.
    const res = await createTeam(slug, workspaceId, data);
    setPending(false);
    setResult(res);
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
        <PlusIcon aria-hidden data-icon="inline-start" />
        New team
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-md" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>New team</DialogTitle>
              <DialogDescription>
                A group of the workspace&apos;s people. Its address is made from its name; you can change both later.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The team wasn't made"
              message={failed && formMessage(failed, ["name", "description"])}
              requestId={failed?.requestId}
            />
            <FormField id="team-name" label="Name" error={errorFor(failed?.errors, "name")}>
              {(control) => (
                <Input
                  {...control}
                  name="name"
                  autoComplete="off"
                  required
                  maxLength={100}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <FormField
              id="team-description"
              label="Description"
              description="Optional: what it's for, up to 500 characters."
              error={errorFor(failed?.errors, "description")}
            >
              {(control) => <Textarea {...control} name="description" maxLength={500} rows={3} />}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Create team
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
