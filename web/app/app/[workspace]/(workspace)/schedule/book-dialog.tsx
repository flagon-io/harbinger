"use client";

import { type FormEvent, type RefObject, useRef, useState } from "react";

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
import { inputLocal, MAX_BOOKING_MINUTES, type Resource } from "@/lib/schedule";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";
import { convertLocal, isZone } from "@/lib/zoned";

import { createBooking } from "./actions";

const fields = ["resource_id", "start_at", "duration", "title"];

// Booking time: what's booked, when it starts on the board's clock and for how long, and what it's for, in its own
// dialog, the resource and the time filled in from what was pressed, with an Idempotency-Key, so a retry never books
// twice. It's booked in the resource's own zone, its start moved to that zone's clock. Time already booked is refused,
// and the dialog says so.
export function BookDialog({
  workspaceId,
  zone,
  resources,
  value,
  onClose,
  finalFocus,
}: {
  workspaceId: string;
  /** the board's zone, which the start is typed in */
  zone: string;
  resources: Resource[];
  /** what to book and when, as the dialog opens; undefined while it's closed */
  value?: { resourceId: string; start: string };
  onClose: () => void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const [pending, setPending] = useState(false);
  return (
    <Dialog open={value !== undefined} onOpenChange={(next) => !next && !pending && onClose()}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-md" finalFocus={finalFocus}>
        {value && (
          <BookForm
            key={`${value.resourceId} ${value.start}`}
            workspaceId={workspaceId}
            zone={zone}
            resources={resources}
            value={value}
            pending={pending}
            setPending={setPending}
            onClose={onClose}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function BookForm({
  workspaceId,
  zone,
  resources,
  value,
  pending,
  setPending,
  onClose,
}: {
  workspaceId: string;
  zone: string;
  resources: Resource[];
  value: { resourceId: string; start: string };
  pending: boolean;
  setPending: (pending: boolean) => void;
  onClose: () => void;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    // Booked on the resource's own clock: the start typed on the board's, moved to its zone.
    const resource = resources.find((r) => r.id === data.get("resource_id"));
    const theirs = resource && isZone(resource.calendar.zone) ? resource.calendar.zone : zone;
    const start = data.get("start");
    if (typeof start === "string" && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(start)) {
      data.set("start", inputLocal(convertLocal(`${start}:00`, zone, theirs)));
    }
    data.set("zone", theirs);
    stamp(data);
    setPending(true);
    const res = await createBooking(workspaceId, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      onClose();
      toast.add({ title: `${resource?.name ?? "It"} is booked`, type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <DialogHeader>
        <DialogTitle>Book time</DialogTitle>
        <DialogDescription>
          Book a resource from a time, for as long as it takes. Times are in {zone.replaceAll("_", " ")}.
        </DialogDescription>
      </DialogHeader>
      <FailedAlert
        title="The time wasn't booked"
        message={failed && formMessage(failed, fields)}
        requestId={failed?.requestId}
      />
      <FormField id="book-resource" label="Resource" error={errorFor(failed?.errors, "resource_id")}>
        {(control) => (
          <NativeSelect {...control} name="resource_id" required defaultValue={value.resourceId} className="w-full">
            {resources.map((r) => (
              <NativeSelectOption key={r.id} value={r.id}>
                {r.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField id="book-start" label="Starts" error={errorFor(failed?.errors, "start_at")}>
          {(control) => (
            <Input
              {...control}
              name="start"
              type="datetime-local"
              required
              step={900}
              defaultValue={inputLocal(value.start)}
            />
          )}
        </FormField>
        <FormField id="book-duration" label="Minutes" error={errorFor(failed?.errors, "duration")}>
          {(control) => (
            <Input
              {...control}
              name="duration"
              type="number"
              inputMode="numeric"
              required
              min={1}
              max={MAX_BOOKING_MINUTES}
              step={1}
              defaultValue="60"
            />
          )}
        </FormField>
      </div>
      <FormField
        id="book-title"
        label="Title"
        description="Optional: what it is, for whoever does it."
        error={errorFor(failed?.errors, "title")}
      >
        {(control) => <Input {...control} name="title" autoComplete="off" maxLength={200} />}
      </FormField>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onClose} disabled={pending}>
          Cancel
        </Button>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          Book
        </Button>
      </DialogFooter>
    </form>
  );
}
