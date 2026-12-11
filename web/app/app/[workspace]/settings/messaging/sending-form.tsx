"use client";

import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Input } from "@harbinger/ui/components/ui/input";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import type { Settings } from "@/lib/messaging";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { saveSettings } from "./actions";

const FIELDS = ["window_start", "window_end", "time_zone", "rate_per_minute", "postal_address"];

// The workspace's sending settings: the hours messages that aren't urgent may go in the recipient's day, the time
// zone of a recipient whose own isn't known, how many go a minute, and the postal address marketing email carries.
// Owners and admins change them; every other member reads them, the controls disabled.
export function SendingForm({
  workspaceId,
  settings,
  manage,
}: {
  workspaceId: string;
  settings: Settings;
  manage: boolean;
}) {
  const [stamp, renew] = useIdempotencyKey();
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const disabled = !manage || pending;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    const res = await saveSettings(workspaceId, settings.version, data);
    setPending(false);
    setResult(res);
    if (res.ok) {
      renew();
      toast.add({ title: "The sending settings are saved", type: "success" });
    }
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title="The settings weren't saved"
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <FormField
          id="messaging-window-start"
          label="Send from"
          description="In the recipient's day, 24-hour."
          error={errorFor(errors, "window_start")}
        >
          {(control) => (
            <Input
              {...control}
              name="window_start"
              required
              pattern="([01][0-9]|2[0-3]):[0-5][0-9]"
              placeholder="08:00"
              disabled={disabled}
              defaultValue={settings.window_start}
              className="w-32"
            />
          )}
        </FormField>
        <FormField
          id="messaging-window-end"
          label="Until"
          description="24:00 is midnight."
          error={errorFor(errors, "window_end")}
        >
          {(control) => (
            <Input
              {...control}
              name="window_end"
              required
              pattern="([01][0-9]|2[0-3]):[0-5][0-9]|24:00"
              placeholder="20:00"
              disabled={disabled}
              defaultValue={settings.window_end}
              className="w-32"
            />
          )}
        </FormField>
      </div>
      <FormField
        id="messaging-time-zone"
        label="Time zone"
        description="For a recipient whose own isn't known, such as America/Chicago. Without one, a message that must wait for the window, to someone whose zone isn't known, isn't sent."
        error={errorFor(errors, "time_zone")}
      >
        {(control) => (
          <Input
            {...control}
            name="time_zone"
            maxLength={64}
            autoComplete="off"
            disabled={disabled}
            defaultValue={settings.time_zone ?? ""}
          />
        )}
      </FormField>
      <FormField
        id="messaging-rate"
        label="Messages a minute"
        description="The most the workspace sends a minute, 1 to 1000: more wait their turn."
        error={errorFor(errors, "rate_per_minute")}
      >
        {(control) => (
          <Input
            {...control}
            name="rate_per_minute"
            type="number"
            inputMode="numeric"
            min={1}
            max={1000}
            required
            disabled={disabled}
            defaultValue={settings.rate_per_minute}
            className="w-32"
          />
        )}
      </FormField>
      <FormField
        id="messaging-postal-address"
        label="Postal address"
        description="Every marketing email carries it at its foot, as the law requires in many places: marketing email isn't sent without one."
        error={errorFor(errors, "postal_address")}
      >
        {(control) => (
          <Textarea
            {...control}
            name="postal_address"
            maxLength={500}
            rows={2}
            disabled={disabled}
            defaultValue={settings.postal_address}
          />
        )}
      </FormField>
      {manage && (
        <div className="flex justify-end">
          <Button type="submit" disabled={pending}>
            {pending && <Spinner aria-hidden />}
            Save
          </Button>
        </div>
      )}
    </form>
  );
}
