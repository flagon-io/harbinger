"use client";

import { CalendarOffIcon, CalendarPlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Empty, EmptyDescription, EmptyHeader, EmptyTitle } from "@harbinger/ui/components/ui/empty";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { useReaderLocale } from "@/app/_schedule/day-board";
import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { ListRow, SettingsList } from "@harbinger/ui/components/list-row";
import { errorFor, formMessage } from "@/lib/forms";
import { formatHours, type Resource, withClosedDate, withoutException } from "@/lib/schedule";
import { formatDate } from "@/lib/zoned";

import { setResourceCalendar } from "../../actions";

// The dates the resource keeps other hours than its week's, closed on most: each with why, and the way to open it
// again; then a date to close, with why. Each change sends the whole calendar, made against the version the page was
// drawn with, so a change someone made since is never written over unseen. The page draws it again for each version.
export function ClosedDates({ workspaceId, resource }: { workspaceId: string; resource: Resource }) {
  const locale = useReaderLocale();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const exceptions = resource.calendar.exceptions;

  async function save(calendar: Resource["calendar"], done: string) {
    setPending(true);
    const res = await setResourceCalendar(workspaceId, resource.id, resource.version, calendar);
    setPending(false);
    setResult(res);
    if (res.ok) {
      toast.add({ title: done, type: "success" });
    }
  }

  async function add(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const on = String(data.get("on") ?? "");
    const next = withClosedDate(resource.calendar, on, String(data.get("reason") ?? ""));
    if ("errors" in next) {
      setResult({ ok: false, message: "Check the fields marked.", errors: next.errors });
      return;
    }
    await save(next.calendar, `${formatDate(on, locale)} is closed`);
  }

  return (
    <div className="flex flex-col gap-4">
      {exceptions.length > 0 ? (
        <SettingsList label="Closed dates">
          {exceptions.map((e) => (
            <ListRow
              key={e.on}
              icon={<CalendarOffIcon />}
              title={<span id={`closed-${e.on}`}>{formatDate(e.on, locale)}</span>}
              description={
                <>
                  {e.hours.length === 0 ? "Closed" : `Open ${e.hours.map(formatHours).join(", ")}`}
                  {e.reason && <> · {e.reason}</>}
                </>
              }
              actions={
                <Button
                  id={`open-${e.on}`}
                  variant="outline"
                  size="sm"
                  disabled={pending}
                  aria-labelledby={`open-${e.on} closed-${e.on}`}
                  onClick={() =>
                    save(withoutException(resource.calendar, e.on), `${formatDate(e.on, locale)} has its usual hours`)
                  }
                >
                  Remove
                </Button>
              }
            />
          ))}
        </SettingsList>
      ) : (
        <Empty className="border">
          <EmptyHeader>
            <EmptyTitle>No closed dates</EmptyTitle>
            <EmptyDescription>It keeps its week&apos;s hours every day.</EmptyDescription>
          </EmptyHeader>
        </Empty>
      )}
      <form ref={form} onSubmit={add} className="flex flex-col gap-4" aria-label="Close a date">
        <FailedAlert
          title="The dates weren't changed"
          message={failed && formMessage(failed, ["on", "reason", "calendar"])}
          requestId={failed?.requestId}
        />
        <div className="grid gap-4 sm:grid-cols-[auto_1fr_auto] sm:items-start">
          <FormField id="closed-on" label="Date" error={errorFor(failed?.errors, "on")}>
            {(control) => <Input {...control} name="on" type="date" required className="sm:w-44" />}
          </FormField>
          <FormField id="closed-reason" label="Reason" description="Optional, such as a holiday.">
            {(control) => <Input {...control} name="reason" autoComplete="off" maxLength={200} />}
          </FormField>
          <Button type="submit" variant="outline" disabled={pending} className="sm:mt-6">
            {pending ? <Spinner aria-hidden /> : <CalendarPlusIcon aria-hidden data-icon="inline-start" />}
            Close this date
          </Button>
        </div>
      </form>
    </div>
  );
}
