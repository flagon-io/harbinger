"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, type ReactNode, useRef, useState } from "react";

import { newTypeId } from "@harbinger/config/typeid";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { type MapArea, type MapSource, MapView, type Position } from "@harbinger/ui/components/map";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldDescription, FieldError, FieldGroup, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type Territory, territoryBody, territoryPatch, WEEKDAYS } from "@/lib/routing";

import { isStale, type WriteResult } from "@/app/[workspace]/(workspace)/(field-service)/_routes/write-result";
import { createTerritory, updateTerritory } from "./actions";

const FIELDS = ["id", "name", "color", "postal_codes", "area", "route_days", "technician_ids", "depot"];

/** A new territory's color until someone chooses: the first of a few that read on the map, by how many there are. */
const COLORS = ["#2563eb", "#16a34a", "#d97706", "#db2777", "#7c3aed", "#0891b2"];

export type TerritoryFormProps = {
  slug: string;
  workspaceId: string;
  /** the territory changed, or none to make one */
  territory?: Territory;
  /** the workspace's members, who can work it */
  members: readonly { id: string; name: string | null; email: string }[];
  /** the workspace's other territories' areas, drawn under this one's */
  others: readonly MapArea[];
  /** how many territories there are, to start a new one in a color of its own */
  count: number;
  source: MapSource;
};

// A territory's form, to make one or change it: its name and color; where it is, as postal codes, an area drawn on
// the map, or both; the weekdays it's worked; who works it; and its depot, where their routes start and end. A new
// territory is made with an ID made here, so a retry is the same one; a change sends only what changed, against the
// version shown, and when someone changed it first the page reloads with theirs, to make the change again.
export function TerritoryForm({ slug, workspaceId, territory, members, others, count, source }: TerritoryFormProps) {
  const router = useRouter();
  const [name, setName] = useState(territory?.name ?? "");
  const [color, setColor] = useState(territory?.color ?? COLORS[count % COLORS.length]!);
  const [codes, setCodes] = useState(territory?.postal_codes.join(", ") ?? "");
  const [corners, setCorners] = useState<Position[]>(() => {
    const ring = territory?.area?.coordinates[0] ?? [];
    return ring.slice(0, Math.max(0, ring.length - 1));
  });
  const [days, setDays] = useState<number[]>(territory?.route_days ?? [1, 2, 3, 4, 5]);
  const [technicians, setTechnicians] = useState<string[]>(territory?.technician_ids ?? []);
  const [latitude, setLatitude] = useState(territory?.depot ? String(territory.depot.latitude) : "");
  const [longitude, setLongitude] = useState(territory?.depot ? String(territory.depot.longitude) : "");
  const [result, setResult] = useState<WriteResult>();
  const [pending, setPending] = useState(false);
  const id = useRef<string | null>(null);
  const last = useRef<{ body: string; key: string } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const err = (field: string) => errorFor(failed?.errors, field);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const made = territoryBody({
      name,
      color,
      postal_codes: codes,
      corners,
      route_days: days.map(String),
      technician_ids: technicians,
      depot_latitude: latitude,
      depot_longitude: longitude,
    });
    if (!made.ok) {
      setResult({ ok: false, message: "Check the fields marked.", errors: made.errors });
      return;
    }
    id.current ??= newTypeId("territory");
    const body = territory ? made.body : { ...made.body, id: id.current };
    const text = JSON.stringify(body);
    if (!last.current || last.current.body !== text) {
      last.current = { body: text, key: crypto.randomUUID() };
    }
    setPending(true);
    let out: WriteResult;
    if (territory) {
      const patch = territoryPatch(territory, made.body);
      if (Object.keys(patch).length === 0) {
        router.push(`/${slug}/territories`);
        return;
      }
      out = await updateTerritory(slug, workspaceId, territory.id, territory.version, patch, last.current.key);
    } else {
      out = await createTerritory(slug, workspaceId, body, last.current.key);
    }
    // On success the action goes on to the territories; only what went wrong comes back.
    setPending(false);
    setResult(out);
    if (isStale(out)) {
      last.current = null;
      router.refresh();
    }
  }

  const message = isStale(failed)
    ? "Someone changed this territory since you opened it. The page now has their change: check your edits, then save again."
    : failed && formMessage(failed, FIELDS);
  const depot = latitude && longitude && Number.isFinite(Number(latitude)) && Number.isFinite(Number(longitude));

  return (
    <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-8">
      <FailedAlert
        title={territory ? "The territory wasn't saved" : "The territory wasn't added"}
        message={message}
        requestId={failed?.requestId}
      />

      <div className="grid gap-4 sm:grid-cols-[1fr_auto]">
        <FormField id="territory-name" label="Name" error={err("name")}>
          {(control) => (
            <Input
              {...control}
              required
              maxLength={100}
              autoComplete="off"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
          )}
        </FormField>
        <FormField id="territory-color" label="Color" error={err("color")}>
          {(control) => (
            <Input
              {...control}
              type="color"
              value={color}
              onChange={(e) => setColor(e.target.value)}
              className="w-20 p-1"
            />
          )}
        </FormField>
      </div>

      <Part
        legend="Where it is"
        description="Its postal codes, an area drawn on the map, or both: a place in either is in the territory."
      >
        <FormField
          id="territory-postal-codes"
          label="Postal codes"
          description="Separated by commas or spaces, such as 19707, 19808."
          error={err("postal_codes")}
        >
          {(control) => <Textarea {...control} rows={2} value={codes} onChange={(e) => setCodes(e.target.value)} />}
        </FormField>
        <FieldSet className="gap-3">
          <FieldLegend variant="label">Area</FieldLegend>
          <FieldDescription id="territory-area-help">
            Click the map at each corner of the area, in order around it, or move the map and add a corner at its
            center.{" "}
            <span aria-live="polite">
              {corners.length === 0
                ? "No area drawn."
                : `${corners.length} ${corners.length === 1 ? "corner" : "corners"} drawn.`}
            </span>
          </FieldDescription>
          <MapView
            label="The territory's area"
            source={source}
            areas={others}
            points={
              depot
                ? [
                    {
                      id: "depot",
                      position: [Number(longitude), Number(latitude)],
                      title: "The depot",
                      label: "D",
                      kind: "depot",
                      color,
                    },
                  ]
                : []
            }
            drawing={{ corners, onChange: setCorners, color }}
            className="h-96"
          />
          <FieldError id="territory-area-error">{err("area")}</FieldError>
        </FieldSet>
      </Part>

      <Part legend="Route days" description="The weekdays it's worked: its places are planned on these days.">
        <div className="flex flex-wrap gap-x-5 gap-y-3">
          {WEEKDAYS.map(([n, day]) => (
            <div key={n} className="flex items-center gap-2">
              <Checkbox
                id={`territory-day-${n}`}
                checked={days.includes(n)}
                onCheckedChange={(on) => setDays(on ? [...days, n] : days.filter((d) => d !== n))}
              />
              <Label htmlFor={`territory-day-${n}`} className="font-normal">
                {day}
              </Label>
            </div>
          ))}
        </div>
        <FieldError>{err("route_days")}</FieldError>
      </Part>

      <Part legend="Technicians" description="The members who work it: a plan for it gives each of them a route.">
        {members.length === 0 ? (
          <p className="text-sm text-muted-foreground">The workspace&apos;s members can&apos;t be listed just now.</p>
        ) : (
          <div className="grid gap-3 sm:grid-cols-2">
            {members.map((m) => (
              <div key={m.id} className="flex min-w-0 items-center gap-2">
                <Checkbox
                  id={`territory-technician-${m.id}`}
                  checked={technicians.includes(m.id)}
                  onCheckedChange={(on) =>
                    setTechnicians(on ? [...technicians, m.id] : technicians.filter((t) => t !== m.id))
                  }
                />
                <Label htmlFor={`territory-technician-${m.id}`} className="min-w-0 truncate font-normal">
                  {m.name || m.email}
                </Label>
              </div>
            ))}
          </div>
        )}
        <FieldError>{err("technician_ids")}</FieldError>
      </Part>

      <Part
        legend="Depot"
        description="Optional: where its routes start and end, such as the shop. Shown on the map as D."
      >
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField id="territory-depot-latitude" label="Latitude" error={err("depot.latitude")}>
            {(control) => (
              <Input
                {...control}
                inputMode="decimal"
                autoComplete="off"
                placeholder="39.7447"
                value={latitude}
                onChange={(e) => setLatitude(e.target.value)}
              />
            )}
          </FormField>
          <FormField id="territory-depot-longitude" label="Longitude" error={err("depot.longitude")}>
            {(control) => (
              <Input
                {...control}
                inputMode="decimal"
                autoComplete="off"
                placeholder="-75.5484"
                value={longitude}
                onChange={(e) => setLongitude(e.target.value)}
              />
            )}
          </FormField>
        </div>
      </Part>

      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Link href={`/${slug}/territories`} className={buttonVariants({ variant: "outline" })}>
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {territory ? "Save" : "Add territory"}
        </Button>
      </div>
    </form>
  );
}

/** One part of the form, under its heading: a fieldset, so a screen reader says which part a field is in. */
function Part({ legend, description, children }: { legend: string; description?: string; children: ReactNode }) {
  return (
    <FieldSet>
      <FieldLegend>{legend}</FieldLegend>
      {description && <FieldDescription>{description}</FieldDescription>}
      <FieldGroup>{children}</FieldGroup>
    </FieldSet>
  );
}
