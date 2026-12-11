"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { type FormEvent, type ReactNode, type RefObject, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { FactList } from "@harbinger/ui/components/settings-section";
import { Button } from "@harbinger/ui/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@harbinger/ui/components/ui/dialog";
import { FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Separator } from "@harbinger/ui/components/ui/separator";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { useReaderLocale } from "@/app/_schedule/day-board";
import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { JOB_SUBJECT } from "@/lib/jobs";
import {
  type Booking,
  bookingTimes,
  bookingTitle,
  formatDuration,
  inputLocal,
  movePatch,
  type Resource,
} from "@/lib/schedule";
import { convertLocal, formatDate } from "@/lib/zoned";

import { cancelBooking, moveBooking } from "./actions";
import { toastFailure } from "./toast-failure";

// A booking, opened from the board: what it is, whose and when, then moving it to another resource or start, keeping
// its length (the way by keyboard to what dragging does), and cancelling it. The start is typed on the board's clock
// and moved to the booking's own zone; each change is made against the version the board was drawn with (If-Match).
export function BookingDialog({
  workspaceId,
  zone,
  resources,
  booking,
  onClose,
  finalFocus,
}: {
  workspaceId: string;
  zone: string;
  resources: Resource[];
  /** the booking open; undefined while it's closed */
  booking?: Booking;
  onClose: () => void;
  finalFocus: RefObject<HTMLElement | null>;
}) {
  const [pending, setPending] = useState(false);
  return (
    <Dialog open={booking !== undefined} onOpenChange={(next) => !next && !pending && onClose()}>
      <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto" finalFocus={finalFocus}>
        {booking && (
          <BookingDetails
            key={`${booking.id} ${booking.version}`}
            workspaceId={workspaceId}
            zone={zone}
            resources={resources}
            booking={booking}
            pending={pending}
            setPending={setPending}
            onClose={onClose}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

function BookingDetails({
  workspaceId,
  zone,
  resources,
  booking,
  pending,
  setPending,
  onClose,
}: {
  workspaceId: string;
  zone: string;
  resources: Resource[];
  booking: Booking;
  pending: boolean;
  setPending: (pending: boolean) => void;
  onClose: () => void;
}) {
  const locale = useReaderLocale();
  const { workspace: slug } = useParams<{ workspace: string }>();
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const resource = resources.find((r) => r.id === booking.resource_id);
  const title = bookingTitle(booking);

  async function move(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const start = String(data.get("start") ?? "");
    const change = movePatch(booking, {
      resource_id: String(data.get("resource_id") ?? ""),
      start: /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(start)
        ? convertLocal(`${start}:00`, zone, booking.start_at.zone)
        : start,
    });
    if ("errors" in change) {
      setResult({ ok: false, message: "Check the fields marked.", errors: change.errors });
      return;
    }
    if (Object.keys(change.patch).length === 0) {
      onClose();
      return;
    }
    setPending(true);
    const res = await moveBooking(workspaceId, booking.id, booking.version, change.patch);
    setPending(false);
    setResult(res);
    if (res.ok) {
      onClose();
      toast.add({ title: `${title} is moved`, type: "success" });
    }
  }

  async function cancel() {
    setPending(true);
    const res = await cancelBooking(workspaceId, booking.id, booking.version);
    setPending(false);
    if (!res.ok) {
      toastFailure(res, "It wasn't cancelled");
      return;
    }
    onClose();
    toast.add({ title: `${title} is cancelled`, type: "success" });
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      <DialogHeader>
        <DialogTitle className="wrap-break-word">{title}</DialogTitle>
        <DialogDescription>
          {resource?.name ?? "A resource no longer booked"}, {formatDate(booking.start_at.local.slice(0, 10), locale)}
        </DialogDescription>
      </DialogHeader>
      <FactList
        facts={[
          ["When", `${bookingTimes(booking, locale)} (${booking.start_at.zone.replaceAll("_", " ")})`],
          ["Length", formatDuration(booking.duration)],
          ...(booking.subject?.object === JOB_SUBJECT
            ? [
                [
                  "For",
                  <Link key="job" href={`/${slug}/jobs/${booking.subject.id}`} className="underline underline-offset-4">
                    Open the job
                  </Link>,
                ] as [string, ReactNode],
              ]
            : []),
        ]}
      />
      <Separator />
      <form ref={form} onSubmit={move} className="flex flex-col gap-4" aria-labelledby="booking-move">
        <FieldSet>
          <FieldLegend id="booking-move">Move it</FieldLegend>
          <FailedAlert
            title="It didn't move"
            message={failed && formMessage(failed, ["resource_id", "start_at"])}
            requestId={failed?.requestId}
          />
          <FormField id="booking-resource" label="Resource" error={errorFor(failed?.errors, "resource_id")}>
            {(control) => (
              <NativeSelect {...control} name="resource_id" defaultValue={booking.resource_id} className="w-full">
                {resources.map((r) => (
                  <NativeSelectOption key={r.id} value={r.id}>
                    {r.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
          <FormField
            id="booking-start"
            label="Starts"
            description={`It keeps its length. Times are in ${zone.replaceAll("_", " ")}.`}
            error={errorFor(failed?.errors, "start_at")}
          >
            {(control) => (
              <Input
                {...control}
                name="start"
                type="datetime-local"
                required
                step={900}
                defaultValue={inputLocal(convertLocal(booking.start_at.local, booking.start_at.zone, zone))}
              />
            )}
          </FormField>
        </FieldSet>
        <DialogFooter className="sm:justify-between">
          <Button type="button" variant="destructive" onClick={cancel} disabled={pending}>
            Cancel booking
          </Button>
          <div className="flex flex-col-reverse gap-2 sm:flex-row">
            <Button type="button" variant="outline" onClick={onClose} disabled={pending}>
              Close
            </Button>
            <Button type="submit" disabled={pending}>
              {pending && <Spinner aria-hidden />}
              Move
            </Button>
          </div>
        </DialogFooter>
      </form>
    </div>
  );
}
