"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Member } from "@/lib/api";
import { formMessage } from "@/lib/forms";
import { defaultWeek, type ResourceFields } from "@/lib/schedule";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { createResource } from "../actions";
import { browserZone, ResourceFieldset } from "./resource-fieldset";

const fields = ["name", "user_id", "calendar"];

// Adding a resource: a member who does the work, or equipment or a room by its name, its zone (the browser's to start
// with) and its week (Monday to Friday, 8:00 to 17:00, to start with), in its own dialog, with an Idempotency-Key, so
// a retry never adds two. Once it's added, its page opens.
export function NewResourceDialog({
  slug,
  workspaceId,
  members,
}: {
  slug: string;
  workspaceId: string;
  members: readonly Member[];
}) {
  const [stamp] = useIdempotencyKey();
  const [open, setOpen] = useState(false);
  // Where focus goes back to on closing.
  const opener = useRef<HTMLButtonElement>(null);
  const [pending, setPending] = useState(false);
  const [values, setValues] = useState<ResourceFields>({ name: "", user_id: "", zone: "", week: defaultWeek() });
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    // On success the action goes on to the resource's page; only what went wrong comes back.
    const res = await createResource(slug, workspaceId, data);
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
          setValues({ name: "", user_id: "", zone: browserZone(), week: defaultWeek() });
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        Add resource
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-xl" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>Add resource</DialogTitle>
              <DialogDescription>
                Someone who does the work, or equipment or a room, with the hours it can be booked. You can change any
                of it later.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The resource wasn't added"
              message={failed && formMessage(failed, fields)}
              requestId={failed?.requestId}
            />
            <ResourceFieldset
              idPrefix="new-resource"
              values={values}
              onChange={(next) => setValues((v) => ({ ...v, ...next }))}
              errors={failed?.errors}
              members={members}
            />
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Add resource
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
