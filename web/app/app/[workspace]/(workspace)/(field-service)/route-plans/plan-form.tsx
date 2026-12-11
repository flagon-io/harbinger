"use client";

import { RouteIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldDescription, FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { planBody, routeDaysLabel } from "@/lib/routing";

import type { WriteResult } from "@/app/[workspace]/(workspace)/(field-service)/_routes/write-result";
import { planDay } from "./actions";

const FIELDS = ["day", "zone", "territory_id", "technician_ids", "resource_ids", "depot", "shift_start", "shift_end"];

export type PlanFormProps = {
  slug: string;
  workspaceId: string;
  day: string;
  zone: string;
  /** the territories to plan for, those worked on the day's weekday first */
  territories: readonly { id: string; name: string; route_days: number[]; worked: boolean }[];
  members: readonly { id: string; name: string | null; email: string }[];
  /** Scheduling's resources that aren't members, such as a crew or a contractor, to plan for too */
  resources: readonly { id: string; name: string }[];
};

// Planning a day: for a territory (its technicians and depot), or for technicians and other resources chosen here
// from a depot typed in; each one's hours come from their calendar in Scheduling, within the earliest start and latest
// finish if the form gives them. Plan previews it (apply false): the API orders the day's visits into routes and the
// page goes on to the plan, where it's applied or not. The key stays for retries of the same plan.
export function PlanForm({ slug, workspaceId, day, zone, territories, members, resources }: PlanFormProps) {
  const first = territories.find((t) => t.worked) ?? territories[0];
  const [territory, setTerritory] = useState(first?.id ?? "");
  const [technicians, setTechnicians] = useState<string[]>([]);
  const [latitude, setLatitude] = useState("");
  const [longitude, setLongitude] = useState("");
  const [crews, setCrews] = useState<string[]>([]);
  const [start, setStart] = useState("");
  const [end, setEnd] = useState("");
  const [result, setResult] = useState<WriteResult>();
  const [pending, setPending] = useState(false);
  const last = useRef<{ body: string; key: string } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const err = (field: string) => errorFor(failed?.errors, field);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const made = planBody({
      day,
      zone,
      territory_id: territory,
      technician_ids: technicians,
      resource_ids: crews,
      depot_latitude: territory ? "" : latitude,
      depot_longitude: territory ? "" : longitude,
      shift_start: start,
      shift_end: end,
    });
    if (!made.ok) {
      setResult({ ok: false, message: "Check the fields marked.", errors: made.errors });
      return;
    }
    const text = JSON.stringify(made.body);
    if (!last.current || last.current.body !== text) {
      last.current = { body: text, key: crypto.randomUUID() };
    }
    setPending(true);
    // On success the action goes on to the plan; only what went wrong comes back.
    const out = await planDay(slug, workspaceId, made.body, last.current.key);
    setPending(false);
    setResult(out);
  }

  return (
    <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-6">
      <FailedAlert
        title="The day wasn't planned"
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FormField
        id="plan-territory"
        label="Territory"
        description={
          territory
            ? "Its technicians, from its depot, unless you choose technicians below."
            : "Without one, choose the technicians and say where their routes start."
        }
        error={err("territory_id")}
      >
        {(control) => (
          <NativeSelect
            {...control}
            value={territory}
            onChange={(e) => setTerritory(e.target.value)}
            className="sm:max-w-md"
          >
            {territories.map((t) => (
              <NativeSelectOption key={t.id} value={t.id}>
                {t.name} ({routeDaysLabel(t.route_days)})
              </NativeSelectOption>
            ))}
            <NativeSelectOption value="">No territory: technicians I choose</NativeSelectOption>
          </NativeSelect>
        )}
      </FormField>

      <FieldSet className="gap-3">
        <FieldLegend variant="label">Technicians</FieldLegend>
        <FieldDescription>
          {territory ? "Optional: only these, in place of the territory's." : "Who to plan routes for."}
        </FieldDescription>
        <div className="grid gap-3 sm:grid-cols-2">
          {members.map((m) => (
            <div key={m.id} className="flex min-w-0 items-center gap-2">
              <Checkbox
                id={`plan-technician-${m.id}`}
                checked={technicians.includes(m.id)}
                onCheckedChange={(on) =>
                  setTechnicians(on ? [...technicians, m.id] : technicians.filter((t) => t !== m.id))
                }
              />
              <Label htmlFor={`plan-technician-${m.id}`} className="min-w-0 truncate font-normal">
                {m.name || m.email}
              </Label>
            </div>
          ))}
        </div>
        <FieldError>{err("technician_ids")}</FieldError>
      </FieldSet>

      {resources.length > 0 && (
        <FieldSet className="gap-3">
          <FieldLegend variant="label">Other resources</FieldLegend>
          <FieldDescription>Optional: crews or contractors in the schedule to plan routes for too.</FieldDescription>
          <div className="grid gap-3 sm:grid-cols-2">
            {resources.map((r) => (
              <div key={r.id} className="flex min-w-0 items-center gap-2">
                <Checkbox
                  id={`plan-resource-${r.id}`}
                  checked={crews.includes(r.id)}
                  onCheckedChange={(on) => setCrews(on ? [...crews, r.id] : crews.filter((c) => c !== r.id))}
                />
                <Label htmlFor={`plan-resource-${r.id}`} className="min-w-0 truncate font-normal">
                  {r.name}
                </Label>
              </div>
            ))}
          </div>
          <FieldError>{err("resource_ids")}</FieldError>
        </FieldSet>
      )}

      {!territory && (
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField
            id="plan-depot-latitude"
            label="Depot latitude"
            description="Where routes start and end."
            error={err("depot.latitude")}
          >
            {(control) => (
              <Input
                {...control}
                inputMode="decimal"
                autoComplete="off"
                value={latitude}
                onChange={(e) => setLatitude(e.target.value)}
              />
            )}
          </FormField>
          <FormField id="plan-depot-longitude" label="Depot longitude" error={err("depot.longitude")}>
            {(control) => (
              <Input
                {...control}
                inputMode="decimal"
                autoComplete="off"
                value={longitude}
                onChange={(e) => setLongitude(e.target.value)}
              />
            )}
          </FormField>
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        <FormField
          id="plan-shift-start"
          label="Earliest start"
          description="Optional: each one's calendar sets their hours within it."
          error={err("shift_start")}
        >
          {(control) => <Input {...control} type="time" value={start} onChange={(e) => setStart(e.target.value)} />}
        </FormField>
        <FormField id="plan-shift-end" label="Latest finish" description="Optional." error={err("shift_end")}>
          {(control) => <Input {...control} type="time" value={end} onChange={(e) => setEnd(e.target.value)} />}
        </FormField>
      </div>

      <div className="flex justify-end">
        <Button type="submit" disabled={pending}>
          {pending ? <Spinner aria-hidden /> : <RouteIcon aria-hidden data-icon="inline-start" />}
          Plan
        </Button>
      </div>
    </form>
  );
}
