"use client";

import { FlaskConicalIcon, PencilLineIcon, PlusIcon } from "lucide-react";
import { type FormEvent, type ReactNode, useId, useRef, useState } from "react";

import { newTypeId } from "@harbinger/config/typeid";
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
import { FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { recordedAt } from "@/lib/agreements";
import {
  AMOUNT_UNITS,
  APPLIED_FIELDS,
  AREA_UNITS,
  type AppliedAt,
  type AppliedBody,
  type AppliedFields,
  type ApplicationRecord,
  type Applicator,
  type Jurisdiction,
  RATE_UNITS,
  type RegulatedProduct,
  TEMPERATURE_UNITS,
  WIND_DIRECTIONS,
  WIND_SPEED_UNITS,
  appliedAtOf,
  appliedBody,
  applicatorOf,
  appliedFieldsOf,
  blankFields,
  fieldsFromRecord,
  formatQuantity,
  jurisdictionFor,
  nextProduct,
  requiredInputs,
} from "@/lib/application-records";
import { errorFor, formMessage } from "@/lib/forms";

import { recordApplication } from "./actions";

/** Where the device is, when it's allowed to say and says within a few seconds; nothing otherwise. */
function locate(): Promise<GeolocationPosition | null> {
  return new Promise((resolve) => {
    if (typeof navigator === "undefined" || !navigator.geolocation) {
      resolve(null);
      return;
    }
    navigator.geolocation.getCurrentPosition(resolve, () => resolve(null), {
      enableHighAccuracy: true,
      timeout: 8000,
      maximumAge: 60_000,
    });
  });
}

/** What every form needs from the page: the workspace, its products and jurisdictions, and who's applying. */
export type RecordsContext = {
  workspaceId: string;
  products: RegulatedProduct[];
  jurisdictions: Jurisdiction[];
  applicator: Applicator;
  /** the license number the applicator last recorded, to start with */
  license?: string;
};

// What was applied at one stop, and the way to record more, phone-first: each product recorded there, with Correct,
// and a button to record products applied. Takes the stop as a reference (a visit's or a job's), so the technician's
// day and a job's page show it alike.
export function ProductsApplied({
  context,
  at,
  label,
  records,
}: {
  context: RecordsContext;
  at: AppliedAt;
  /** whom the stop is for, as the dialogs' titles name it */
  label: string;
  records: ApplicationRecord[];
}) {
  return (
    <div className="flex flex-col gap-2">
      {records.length > 0 && (
        <ul aria-label={`Products applied at ${label}`} className="flex flex-col gap-2">
          {records.map((r) => (
            <li key={r.id} className="flex flex-wrap items-center justify-between gap-2 rounded-md border p-3 text-sm">
              <span className="min-w-0 wrap-break-word">
                <span className="font-medium">{r.product.name}</span>
                <span className="text-muted-foreground">
                  {" "}
                  · {formatQuantity(r.amount)}
                  {r.location && <> · {r.location}</>}
                </span>
              </span>
              <ProductsAppliedForm
                context={context}
                at={at}
                label={label}
                correcting={r}
                trigger={
                  <>
                    <PencilLineIcon aria-hidden data-icon="inline-start" />
                    Correct
                  </>
                }
                triggerLabel={`Correct the record of ${r.product.name}`}
              />
            </li>
          ))}
        </ul>
      )}
      <ProductsAppliedForm
        context={context}
        at={at}
        label={label}
        trigger={
          <>
            <FlaskConicalIcon aria-hidden data-icon="inline-start" />
            Record products applied
          </>
        }
      />
    </div>
  );
}

/**
 * The form recording a product applied, in a dialog: the product from the catalog, how much, at what rate over what
 * area, against what and how, where at the place, the weather, the applicator's license, when, and notes. What the
 * stop's jurisdiction requires is required. Each record is made here, once, with its own ID and Idempotency-Key, and
 * the device's time and place: sending the same thing again records it once. With `correcting`, it starts from that
 * record and records a correction naming it; the record itself is never changed.
 */
export function ProductsAppliedForm({
  context,
  at,
  label,
  correcting,
  trigger,
  triggerLabel,
  size = "lg",
}: {
  context: RecordsContext;
  at: AppliedAt;
  label: string;
  correcting?: ApplicationRecord;
  trigger: ReactNode;
  /** the trigger's name, when its words alone don't say which record it's for */
  triggerLabel?: string;
  size?: "lg" | "sm";
}) {
  const where = correcting ? appliedAtOf(correcting) : at;
  const start = (): AppliedFields =>
    correcting
      ? fieldsFromRecord(correcting)
      : blankFields({
          jurisdiction:
            jurisdictionFor(at.place.address, context.jurisdictions)?.code ??
            (context.jurisdictions.length === 1 ? context.jurisdictions[0].code : ""),
          license: context.license,
          zone: at.zone,
        });
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [values, setValues] = useState<AppliedFields>(start);
  const [result, setResult] = useState<ActionResult>();
  const [count, setCount] = useState(0);
  const op = useRef<{ fingerprint: string; body: AppliedBody; key: string } | null>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const id = `applied-${useId().replace(/:/g, "")}`;
  const jurisdiction = context.jurisdictions.find((j) => j.code === values.jurisdiction);
  const required = requiredInputs(jurisdiction);
  const set = (next: Partial<AppliedFields>) => setValues((v) => ({ ...v, ...next }));
  const hint = (field: keyof AppliedFields, optional?: string) =>
    required.has(field) && jurisdiction && !["product.item_id", "amount.value", "applied_at"].includes(field)
      ? `Required in ${jurisdiction.name}.`
      : required.has(field)
        ? undefined
        : (optional ?? "Optional.");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const another = (event.nativeEvent as SubmitEvent).submitter?.getAttribute("value") === "another";
    const fields = appliedFieldsOf(new FormData(event.currentTarget));
    const fingerprint = JSON.stringify(fields);
    if (!op.current || op.current.fingerprint !== fingerprint) {
      const built = appliedBody({
        id: newTypeId("apprecord"),
        fields,
        jurisdictions: context.jurisdictions,
        products: context.products,
        at: where,
        applicator: correcting ? applicatorOf(correcting) : context.applicator,
        recorded: recordedAt(new Date(), await locate()),
        correctsId: correcting?.id,
      });
      if (!built.ok) {
        setResult({ ok: false, message: built.message, errors: built.errors });
        return;
      }
      op.current = { fingerprint, body: built.body, key: crypto.randomUUID() };
    }
    setPending(true);
    const res = await recordApplication(context.workspaceId, op.current.body, op.current.key);
    setPending(false);
    setResult(res);
    if (!res.ok) {
      return;
    }
    const name = op.current.body.product.name;
    op.current = null;
    toast.add({ title: correcting ? `The record of ${name} is corrected` : `${name} is recorded`, type: "success" });
    if (another) {
      setValues(nextProduct(fields));
      setCount((n) => n + 1);
      form.current?.querySelector<HTMLElement>(`#${id}-product`)?.focus();
    } else {
      setOpen(false);
    }
  }

  const words = correcting
    ? {
        title: `Correct the record of ${correcting.product.name}`,
        description:
          "Records a correction naming this record, which is kept as it was. Change what was wrong, and say why in the notes.",
        submit: "Record correction",
      }
    : {
        title: `Record products applied at ${label}`,
        description: "One product at a time: record it, then the next. Kept as it is, with when and where you are.",
        submit: "Record",
      };

  return (
    <>
      <Button
        ref={opener}
        size={size}
        variant={correcting ? "ghost" : "outline"}
        className={correcting ? undefined : "flex-1 sm:flex-none"}
        aria-label={triggerLabel}
        onClick={() => {
          setResult(undefined);
          setValues(start());
          setCount(0);
          op.current = null;
          setOpen(true);
        }}
      >
        {trigger}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-xl" finalFocus={opener}>
          <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-4">
            <DialogHeader>
              <DialogTitle>{words.title}</DialogTitle>
              <DialogDescription>
                {words.description}
                {count > 0 && ` ${count} recorded so far.`}
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="Nothing was recorded"
              message={failed && formMessage(failed, APPLIED_FIELDS)}
              requestId={failed?.requestId}
            />
            {context.products.length === 0 && (
              <p className="text-sm text-muted-foreground">
                The catalog has no regulated products yet: a product with a registration number is one. Ask whoever
                keeps the catalog to add yours.
              </p>
            )}
            {context.jurisdictions.length === 0 && (
              <p className="text-sm text-muted-foreground">
                The workspace has no jurisdictions yet, which say what a record must hold. Ask whoever runs the
                workspace to add the one you work in.
              </p>
            )}
            <FormField
              id={`${id}-product`}
              label="Product"
              description={productHint(context.products.find((p) => p.id === values["product.item_id"]))}
              error={errorFor(failed?.errors, "product.item_id") ?? errorFor(failed?.errors, "product")}
            >
              {(control) => (
                <NativeSelect
                  {...control}
                  name="product.item_id"
                  required
                  className="w-full"
                  value={values["product.item_id"]}
                  onChange={(e) => set({ "product.item_id": e.target.value })}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                >
                  <NativeSelectOption value="">Choose a product</NativeSelectOption>
                  {context.products.map((p) => (
                    <NativeSelectOption key={p.id} value={p.id}>
                      {p.name}
                    </NativeSelectOption>
                  ))}
                  {correcting?.product.item_id &&
                    !context.products.some((p) => p.id === correcting.product.item_id) && (
                      <NativeSelectOption value={correcting.product.item_id}>
                        {correcting.product.name} (no longer offered)
                      </NativeSelectOption>
                    )}
                </NativeSelect>
              )}
            </FormField>
            <QuantityFields
              id={`${id}-amount`}
              field="amount"
              label="Amount applied"
              units={AMOUNT_UNITS}
              values={values}
              set={set}
              errors={failed?.errors}
              hint="How much of the product went down, as the label measures it."
              required
            />
            <QuantityFields
              id={`${id}-rate`}
              field="rate"
              label="Rate"
              units={RATE_UNITS}
              values={values}
              set={set}
              errors={failed?.errors}
              hint={hint("rate.value", "Optional: the mix or rate it was applied at.")}
              required={required.has("rate.value")}
            />
            <QuantityFields
              id={`${id}-area`}
              field="area"
              label="Area treated"
              units={AREA_UNITS}
              values={values}
              set={set}
              errors={failed?.errors}
              hint={hint("area.value")}
              required={required.has("area.value")}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                id={`${id}-target`}
                name="target"
                label="Target"
                max={500}
                values={values}
                set={set}
                errors={failed?.errors}
                hint={hint("target", "Optional: what it was applied against.")}
                required={required.has("target")}
              />
              <TextField
                id={`${id}-method`}
                name="method"
                label="Method"
                max={200}
                values={values}
                set={set}
                errors={failed?.errors}
                hint={hint("method", "Optional: how it was applied.")}
                required={required.has("method")}
              />
            </div>
            <TextField
              id={`${id}-location`}
              name="location"
              label="Where at the place"
              max={500}
              values={values}
              set={set}
              errors={failed?.errors}
              hint={hint("location", "Optional: precisely enough to find the spot again, such as the back perimeter.")}
              required={required.has("location")}
            />
            <FieldSet>
              <FieldLegend variant="label">Weather</FieldLegend>
              <div className="grid gap-4 sm:grid-cols-2">
                <ValueAndUnit
                  id={`${id}-temperature`}
                  field="weather.temperature"
                  label="Temperature"
                  units={TEMPERATURE_UNITS}
                  unitLabel={(u) => `°${u}`}
                  values={values}
                  set={set}
                  errors={failed?.errors}
                  hint={hint("weather.temperature.value")}
                  required={required.has("weather.temperature.value")}
                />
                <ValueAndUnit
                  id={`${id}-wind-speed`}
                  field="weather.wind_speed"
                  label="Wind speed"
                  units={WIND_SPEED_UNITS}
                  values={values}
                  set={set}
                  errors={failed?.errors}
                  hint={hint("weather.wind_speed.value")}
                  required={required.has("weather.wind_speed.value")}
                />
                <FormField
                  id={`${id}-wind-direction`}
                  label="Wind from"
                  description={hint("weather.wind_direction")}
                  error={errorFor(failed?.errors, "weather.wind_direction")}
                >
                  {(control) => (
                    <NativeSelect
                      {...control}
                      name="weather.wind_direction"
                      className="w-full"
                      required={required.has("weather.wind_direction")}
                      value={values["weather.wind_direction"]}
                      onChange={(e) => set({ "weather.wind_direction": e.target.value })}
                    >
                      <NativeSelectOption value="">Not given</NativeSelectOption>
                      {WIND_DIRECTIONS.map((d) => (
                        <NativeSelectOption key={d} value={d}>
                          {d}
                        </NativeSelectOption>
                      ))}
                      {values["weather.wind_direction"] &&
                        !(WIND_DIRECTIONS as readonly string[]).includes(values["weather.wind_direction"]) && (
                          <NativeSelectOption value={values["weather.wind_direction"]}>
                            {values["weather.wind_direction"]}
                          </NativeSelectOption>
                        )}
                    </NativeSelect>
                  )}
                </FormField>
                <TextField
                  id={`${id}-conditions`}
                  name="weather.conditions"
                  label="Conditions"
                  max={500}
                  values={values}
                  set={set}
                  errors={failed?.errors}
                  hint={hint("weather.conditions", "Optional: the sky, rain, anything of note.")}
                  required={required.has("weather.conditions")}
                />
              </div>
            </FieldSet>
            <div className="grid gap-4 sm:grid-cols-2">
              <TextField
                id={`${id}-license`}
                name="applicator.license_number"
                label={`${correcting ? correcting.applicator.name : context.applicator.name}'s license number`}
                max={100}
                values={values}
                set={set}
                errors={failed?.errors}
                hint={hint("applicator.license_number", "Optional: as it stands today.")}
                required={required.has("applicator.license_number")}
              />
              <FormField
                id={`${id}-applied-at`}
                label="Applied at"
                description={`In ${where.zone.replaceAll("_", " ")}.`}
                error={errorFor(failed?.errors, "applied_at")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="applied_at"
                    type="datetime-local"
                    required
                    value={values.applied_at}
                    onChange={(e) => set({ applied_at: e.target.value })}
                  />
                )}
              </FormField>
            </div>
            {context.jurisdictions.length !== 1 || !jurisdiction ? (
              <FormField
                id={`${id}-jurisdiction`}
                label="Jurisdiction"
                description="Whose rules the record is kept by: where the place is."
                error={errorFor(failed?.errors, "jurisdiction")}
              >
                {(control) => (
                  <NativeSelect
                    {...control}
                    name="jurisdiction"
                    required
                    className="w-full"
                    value={values.jurisdiction}
                    onChange={(e) => set({ jurisdiction: e.target.value })}
                  >
                    <NativeSelectOption value="">Choose a jurisdiction</NativeSelectOption>
                    {context.jurisdictions.map((j) => (
                      <NativeSelectOption key={j.code} value={j.code}>
                        {j.name} ({j.code})
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                )}
              </FormField>
            ) : (
              <>
                <input type="hidden" name="jurisdiction" value={values.jurisdiction} />
                <p className="text-sm text-muted-foreground">
                  Kept by {jurisdiction.name}&apos;s rules ({jurisdiction.code}).
                  {errorFor(failed?.errors, "jurisdiction") && (
                    <span className="block text-destructive">{errorFor(failed?.errors, "jurisdiction")}</span>
                  )}
                </p>
              </>
            )}
            <FormField
              id={`${id}-notes`}
              label={correcting ? "What's corrected, and why" : "Notes"}
              description={correcting ? undefined : hint("notes")}
              error={errorFor(failed?.errors, "notes")}
            >
              {(control) => (
                <Textarea
                  {...control}
                  name="notes"
                  maxLength={5000}
                  rows={2}
                  required={Boolean(correcting) || required.has("notes")}
                  value={values.notes}
                  onChange={(e) => set({ notes: e.target.value })}
                />
              )}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" size="lg" onClick={() => setOpen(false)} disabled={pending}>
                {count > 0 ? "Done" : "Back"}
              </Button>
              {!correcting && (
                <Button type="submit" variant="outline" size="lg" value="another" disabled={pending}>
                  <PlusIcon aria-hidden data-icon="inline-start" />
                  Record and add another
                </Button>
              )}
              <Button type="submit" size="lg" value="done" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {words.submit}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

/** What the form says of the product chosen: what the record copies from the catalog. */
function productHint(p: RegulatedProduct | undefined): string {
  if (!p) {
    return "From the catalog's regulated products.";
  }
  return [
    p.registration_number && `Registration number ${p.registration_number}`,
    p.active_ingredient && `active ingredients ${p.active_ingredient}`,
  ]
    .filter(Boolean)
    .join(", ");
}

type Setter = (next: Partial<AppliedFields>) => void;

/** A text field of the form, by its API name. */
function TextField({
  id,
  name,
  label,
  max,
  values,
  set,
  errors,
  hint,
  required,
}: {
  id: string;
  name: "target" | "method" | "location" | "weather.conditions" | "applicator.license_number";
  label: string;
  max: number;
  values: AppliedFields;
  set: Setter;
  errors?: Record<string, string>;
  hint?: string;
  required: boolean;
}) {
  return (
    <FormField id={id} label={label} description={hint} error={errorFor(errors, name)}>
      {(control) => (
        <Input
          {...control}
          name={name}
          autoComplete="off"
          maxLength={max}
          required={required}
          value={values[name]}
          onChange={(e) => set({ [name]: e.target.value })}
        />
      )}
    </FormField>
  );
}

/** A decimal and its unit, typed or picked from what's common: an amount, a rate or an area. */
function QuantityFields({
  id,
  field,
  label,
  units,
  values,
  set,
  errors,
  hint,
  required,
}: {
  id: string;
  field: "amount" | "rate" | "area";
  label: string;
  units: readonly string[];
  values: AppliedFields;
  set: Setter;
  errors?: Record<string, string>;
  hint?: string;
  required: boolean;
}) {
  const value = `${field}.value` as const;
  const unit = `${field}.unit` as const;
  return (
    <div className="grid grid-cols-2 gap-4">
      <FormField id={id} label={label} description={hint} error={errorFor(errors, value)}>
        {(control) => (
          <Input
            {...control}
            name={value}
            inputMode="decimal"
            autoComplete="off"
            required={required}
            value={values[value]}
            onChange={(e) => set({ [value]: e.target.value })}
          />
        )}
      </FormField>
      <FormField id={`${id}-unit`} label={`${label}: unit`} error={errorFor(errors, unit)}>
        {(control) => (
          <>
            <Input
              {...control}
              name={unit}
              list={`${id}-units`}
              autoComplete="off"
              maxLength={30}
              required={required}
              value={values[unit]}
              onChange={(e) => set({ [unit]: e.target.value })}
            />
            <datalist id={`${id}-units`}>
              {units.map((u) => (
                <option key={u} value={u} />
              ))}
            </datalist>
          </>
        )}
      </FormField>
    </div>
  );
}

/** A reading and its unit, from a fixed list: a temperature or a wind speed. */
function ValueAndUnit({
  id,
  field,
  label,
  units,
  unitLabel = (u) => u,
  values,
  set,
  errors,
  hint,
  required,
}: {
  id: string;
  field: "weather.temperature" | "weather.wind_speed";
  label: string;
  units: readonly string[];
  unitLabel?: (unit: string) => string;
  values: AppliedFields;
  set: Setter;
  errors?: Record<string, string>;
  hint?: string;
  required: boolean;
}) {
  const value = `${field}.value` as const;
  const unit = `${field}.unit` as const;
  return (
    <div className="grid grid-cols-[1fr_auto] items-start gap-2">
      <FormField id={id} label={label} description={hint} error={errorFor(errors, value)}>
        {(control) => (
          <Input
            {...control}
            name={value}
            inputMode="decimal"
            autoComplete="off"
            required={required}
            value={values[value]}
            onChange={(e) => set({ [value]: e.target.value })}
          />
        )}
      </FormField>
      <FormField id={`${id}-unit`} label={`${label}: unit`} error={errorFor(errors, unit)}>
        {(control) => (
          <NativeSelect {...control} name={unit} value={values[unit]} onChange={(e) => set({ [unit]: e.target.value })}>
            {units.map((u) => (
              <NativeSelectOption key={u} value={u}>
                {unitLabel(u)}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        )}
      </FormField>
    </div>
  );
}
