"use client";

import { RotateCwIcon } from "lucide-react";
import { useRouter } from "next/navigation";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { canUnschedule, type Job, MAX_VISIT_MINUTES, visitBody, visitEnded, visitMinutes } from "@/lib/jobs";
import { inputLocal } from "@/lib/schedule";

import { scheduleVisit, unscheduleVisit } from "../actions";

const fields = ["resource_id", "start_at", "duration"];

/** A technician the form offers: a resource, and the zone its day is in. */
export type Technician = { id: string; name: string; zone: string };

// Booking the job's visit, or moving the one it has: the technician, when it starts on their clock, and for how long,
// the job's services' usual times when that's left empty. Unschedule cancels the visit while the work hasn't started.
// Both are made against the version the page was drawn with; a time the technician is already booked for is refused,
// and the form says so. The page draws a new form for each version.
export function VisitForm({
  workspaceId,
  job,
  technicians,
  defaultStart,
}: {
  workspaceId: string;
  job: Job;
  technicians: Technician[];
  /** where the start begins with no visit: the technicians' today, at 9:00 */
  defaultStart: string;
}) {
  const router = useRouter();
  // Theirs while they can still be booked; the first who can otherwise.
  const [technician, setTechnician] = useState(
    technicians.find((t) => t.id === job.technician?.resource_id)?.id ?? technicians[0]?.id ?? "",
  );
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  // The visit under way, with its time: what moving it starts from. One that ended leaves a new one to book.
  const current = job.visit && !visitEnded(job.visit.status) ? job.visit : null;
  const zone = technicians.find((t) => t.id === technician)?.zone ?? current?.start_at?.zone ?? "UTC";
  const booked = current?.start_at != null;
  const minutes = current ? visitMinutes(current) : null;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const get = (name: string) => {
      const v = data.get(name);
      return typeof v === "string" ? v.trim() : "";
    };
    const made = visitBody({ resource_id: technician, start: get("start"), duration: get("duration") }, zone);
    if ("errors" in made) {
      setResult({ ok: false, message: "Check the fields marked.", errors: made.errors });
      return;
    }
    setPending(true);
    const res = await scheduleVisit(workspaceId, job.id, job.version, made.body);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: booked ? "The visit is moved" : "The visit is booked", type: "success" });
    }
  }

  async function unschedule() {
    setPending(true);
    const res = await unscheduleVisit(workspaceId, job.id, job.version);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: "The visit is unscheduled", type: "success" });
    }
  }

  if (technicians.length === 0) {
    return (
      <Empty className="border">
        <EmptyHeader>
          <EmptyTitle>No technician to book</EmptyTitle>
          <EmptyDescription>Add the members who do the work as resources on the schedule.</EmptyDescription>
        </EmptyHeader>
      </Empty>
    );
  }
  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-4">
      <FailedAlert
        title={booked ? "The visit didn't move" : "The visit wasn't booked"}
        message={failed && formMessage(failed, fields)}
        requestId={failed?.requestId}
      />
      <FormField id="visit-technician" label="Technician" error={errorFor(failed?.errors, "resource_id")}>
        {(control) => (
          <NativeSelect
            {...control}
            name="resource_id"
            required
            value={technician}
            onChange={(e) => setTechnician(e.target.value)}
            className="w-full sm:max-w-md"
          >
            {technicians.map((t) => (
              <NativeSelectOption key={t.id} value={t.id}>
                {t.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField
          id="visit-start"
          label="Starts"
          description={`In ${zone.replaceAll("_", " ")}, the technician's time zone.`}
          error={errorFor(failed?.errors, "start_at")}
        >
          {(control) => (
            <Input
              {...control}
              name="start"
              type="datetime-local"
              required
              step={900}
              defaultValue={current?.start_at ? inputLocal(current.start_at.local) : defaultStart}
            />
          )}
        </FormField>
        <FormField
          id="visit-duration"
          label="Minutes"
          description="Optional: the services' usual times when it's empty."
          error={errorFor(failed?.errors, "duration")}
        >
          {(control) => (
            <Input
              {...control}
              name="duration"
              type="number"
              inputMode="numeric"
              min={5}
              max={MAX_VISIT_MINUTES}
              step={1}
              defaultValue={minutes === null ? "" : String(minutes)}
            />
          )}
        </FormField>
      </div>
      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        {failed && !failed.errors && (
          <Button type="button" variant="outline" onClick={() => router.refresh()} disabled={pending}>
            <RotateCwIcon aria-hidden data-icon="inline-start" />
            Reload
          </Button>
        )}
        {canUnschedule(job) && (
          <Button type="button" variant="outline" onClick={unschedule} disabled={pending}>
            Unschedule
          </Button>
        )}
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {booked ? "Move visit" : "Book visit"}
        </Button>
      </div>
    </form>
  );
}
