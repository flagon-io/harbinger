"use client";

import { useSyncExternalStore } from "react";

import { FormField } from "@harbinger/ui/components/form-field";
import { FieldError } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Switch } from "@harbinger/ui/components/ui/switch";

import { displayName } from "@/lib/account";
import type { Member } from "@/lib/api";
import { errorFor } from "@/lib/forms";
import { type DayFields, formatHours, type ResourceFields, WEEK, weekdayLabel } from "@/lib/schedule";

const subscribe = () => () => {};

/**
 * The zones to choose from: every one the browser knows, once it's in the browser (the server's list may not be the
 * same), with the one chosen always among them.
 */
function useZones(current: string): string[] {
  const hydrated = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  if (!hydrated) {
    return current ? [current] : [];
  }
  const all = Intl.supportedValuesOf("timeZone");
  return current && !all.includes(current) ? [current, ...all] : all;
}

/** The browser's own zone: what a new resource's calendar starts in. */
export function browserZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone;
}

// A resource's fields, for adding one (its dialog) and changing it (its page) alike: the member it is, if it's a
// person, its name, its zone, and its week, a day each, open or closed, with the hours it opens and closes. A day with
// more than one interval shows its first, and keeps the rest as they are. Each control carries the API's name, so its
// errors land on it, and a form's data reads as lib/schedule's resourceFieldsOf reads it.
export function ResourceFieldset({
  idPrefix,
  values,
  onChange,
  errors,
  members,
}: {
  idPrefix: string;
  values: ResourceFields;
  onChange: (next: Partial<ResourceFields>) => void;
  errors?: Record<string, string>;
  members: readonly Member[];
}) {
  const zones = useZones(values.zone);
  const member = members.find((m) => m.id === values.user_id);
  const linked = values.user_id !== "" && !member;
  const setDay = (day: (typeof WEEK)[number], next: Partial<DayFields>) =>
    onChange({ week: { ...values.week, [day]: { ...values.week[day], ...next } } });
  return (
    <>
      <FormField
        id={`${idPrefix}-member`}
        label="Member"
        description="The person it is, when it's someone who does the work; none for equipment or a room."
        error={errorFor(errors, "user_id")}
      >
        {(control) => (
          <NativeSelect
            {...control}
            name="user_id"
            className="w-full sm:max-w-md"
            value={values.user_id}
            onChange={(e) => onChange({ user_id: e.target.value })}
          >
            <NativeSelectOption value="">None: equipment or a room</NativeSelectOption>
            {linked && <NativeSelectOption value={values.user_id}>A former member</NativeSelectOption>}
            {members.map((m) => (
              <NativeSelectOption key={m.id} value={m.id}>
                {m.name ? `${m.name} (${m.email})` : m.email}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      <input type="hidden" name="member_name" value={member ? displayName(member.name, member.email) : ""} />
      <FormField
        id={`${idPrefix}-name`}
        label="Name"
        description={member ? "Leave it empty to use the member's name." : "As people know it, such as Lift 2."}
        error={errorFor(errors, "name")}
      >
        {(control) => (
          <Input
            {...control}
            name="name"
            autoComplete="off"
            required={!member}
            maxLength={200}
            className="sm:max-w-md"
            placeholder={member ? displayName(member.name, member.email) : undefined}
            value={values.name}
            onChange={(e) => onChange({ name: e.target.value })}
          />
        )}
      </FormField>
      <FormField
        id={`${idPrefix}-zone`}
        label="Time zone"
        description="Its hours are in this zone, and so are its bookings."
        error={errorFor(errors, "calendar.zone")}
      >
        {(control) => (
          <NativeSelect
            {...control}
            name="zone"
            required
            className="w-full sm:max-w-md"
            value={values.zone}
            onChange={(e) => onChange({ zone: e.target.value })}
          >
            {zones.map((z) => (
              <NativeSelectOption key={z} value={z}>
                {z.replaceAll("_", " ")}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
      <fieldset className="flex flex-col gap-2" aria-describedby={`${idPrefix}-week-description`}>
        <legend className="mb-1 text-sm font-medium">Working hours</legend>
        <p id={`${idPrefix}-week-description`} className="text-sm text-muted-foreground">
          When it can be booked each week, from when it opens to when it closes. A close before the open runs past
          midnight.
        </p>
        <ul className="flex flex-col rounded-lg border">
          {WEEK.map((day) => {
            const d = values.week[day];
            const error = errorFor(errors, `calendar.weekly.${day}`);
            const labelId = `${idPrefix}-${day}-label`;
            return (
              <li key={day} className="flex flex-col gap-2 border-b px-3 py-2 last:border-b-0">
                <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                  <div className="flex w-36 items-center gap-2">
                    <Switch
                      aria-labelledby={labelId}
                      checked={d.open}
                      onCheckedChange={(open) => setDay(day, { open })}
                    />
                    <span id={labelId} className="text-sm">
                      {weekdayLabel(day, "long")}
                    </span>
                    <input type="hidden" name={`${day}_open`} value={d.open ? "on" : ""} />
                  </div>
                  {d.open ? (
                    <div className="flex flex-wrap items-center gap-2 text-sm">
                      <label htmlFor={`${idPrefix}-${day}-from`} className="sr-only">
                        {weekdayLabel(day, "long")} opens
                      </label>
                      <Input
                        id={`${idPrefix}-${day}-from`}
                        name={`${day}_from`}
                        type="time"
                        required
                        className="w-32"
                        aria-invalid={error ? true : undefined}
                        value={d.from}
                        onChange={(e) => setDay(day, { from: e.target.value })}
                      />
                      <span aria-hidden>to</span>
                      <label htmlFor={`${idPrefix}-${day}-to`} className="sr-only">
                        {weekdayLabel(day, "long")} closes
                      </label>
                      <Input
                        id={`${idPrefix}-${day}-to`}
                        name={`${day}_to`}
                        type="time"
                        required
                        className="w-32"
                        aria-invalid={error ? true : undefined}
                        value={d.to}
                        onChange={(e) => setDay(day, { to: e.target.value })}
                      />
                      {d.extra.length > 0 && (
                        <span className="text-muted-foreground">and {d.extra.map(formatHours).join(", ")}</span>
                      )}
                    </div>
                  ) : (
                    <span className="text-sm text-muted-foreground">Closed</span>
                  )}
                </div>
                <FieldError>{error}</FieldError>
              </li>
            );
          })}
        </ul>
      </fieldset>
    </>
  );
}
