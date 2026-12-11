"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { type FormEvent, type ReactNode, useMemo, useRef, useState, useSyncExternalStore } from "react";

import { newTypeId } from "@harbinger/config/typeid";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
import { FieldDescription, FieldGroup, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import {
  ARRIVAL_WINDOW_MINUTES,
  type Agreement,
  type AgreementDraft,
  JOB_HORIZON_DAYS,
  MONTHS,
  NTHS,
  type Nth,
  PRICE_PERS,
  type PricePer,
  type Repeat,
  WEEKDAYS,
  type Weekday,
  addDays,
  agreementBody,
  agreementPatch,
  amountInput,
  buildRule,
  dayIn,
  dayOrdinal,
  describeRule,
  isDay,
  nthWord,
  parseRule,
  weekdayName,
} from "@/lib/agreements";
import type { Item } from "@/lib/catalog";
import { type Customer, type Place, addressLine } from "@/lib/customers";
import { errorFor, formMessage } from "@/lib/forms";

import { type WriteResult, isStale } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";
import { createAgreement, customerPlaces, updateAgreement } from "./actions";

const FIELDS = [
  "id",
  "customer",
  "place_id",
  "service",
  "recurrence",
  "initial",
  "price",
  "starts_on",
  "ends_on",
  "job_horizon_days",
  "arrival_window_seconds",
  "notes",
];

/** A service's own time per visit, in whole minutes, as the form's field shows it: "" for none. */
const minutesOf = (seconds: number | null | undefined) => (seconds ? String(Math.round(seconds / 60)) : "");

/** A place as a menu lists it: its label, then its address. */
const placeLabel = (p: Place) => (p.label ? `${p.label}: ${addressLine(p.address)}` : addressLine(p.address));

const subscribe = () => () => {};

/** The browser's time zone. */
const localZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

/** The weekday a day falls on. */
function weekdayOf(day: string): Weekday {
  return WEEKDAYS[(new Date(`${day}T00:00:00Z`).getUTCDay() + 6) % 7];
}

/** Which of its month's weekdays a day is: the first to the fourth, or the last for the fifth. */
function nthOf(day: string): Nth {
  const n = Math.ceil(Number(day.slice(8, 10)) / 7);
  return n > 4 ? -1 : (n as Nth);
}

type RepeatState = {
  mode: "weekly" | "monthly" | "custom";
  interval: string;
  /** the days chosen; null until someone chooses, when it's the first visit's day */
  weekdays: Weekday[] | null;
  monthlyBy: "weekday" | "day";
  nth: Nth;
  weekday: Weekday;
  day: string;
  seasonal: boolean;
  months: number[];
  rule: string;
};

function repeatState(rule: string | undefined): RepeatState {
  const base: RepeatState = {
    mode: "weekly",
    interval: "1",
    weekdays: null,
    monthlyBy: "weekday",
    nth: 1,
    weekday: "MO",
    day: "1",
    seasonal: false,
    months: [],
    rule: rule ?? "",
  };
  if (rule === undefined) return base;
  const r = parseRule(rule);
  if (r.kind === "custom") return { ...base, mode: "custom" };
  const common = { ...base, interval: String(r.interval), seasonal: r.months.length > 0, months: r.months };
  if (r.kind === "weekly") return { ...common, mode: "weekly", weekdays: r.weekdays.length > 0 ? r.weekdays : null };
  return r.on.by === "weekday"
    ? { ...common, mode: "monthly", monthlyBy: "weekday", nth: r.on.nth, weekday: r.on.weekday }
    : { ...common, mode: "monthly", monthlyBy: "day", day: String(r.on.day) };
}

/** The weekdays a weekly repeat is on: those chosen, or until someone chooses, the first visit's. */
function weekdaysOf(s: RepeatState, firstDay: string): Weekday[] {
  return s.weekdays ?? (isDay(firstDay) ? [weekdayOf(firstDay)] : []);
}

function repeatOf(s: RepeatState, firstDay: string): Repeat {
  const interval = Number(s.interval) || 1;
  const months = s.seasonal ? s.months : [];
  if (s.mode === "custom") return { kind: "custom", rule: s.rule };
  if (s.mode === "weekly") return { kind: "weekly", interval, weekdays: weekdaysOf(s, firstDay), months };
  return {
    kind: "monthly",
    interval,
    on:
      s.monthlyBy === "weekday" ? { by: "weekday", nth: s.nth, weekday: s.weekday } : { by: "day", day: Number(s.day) },
    months,
  };
}

type Fields = Omit<AgreementDraft, "id" | "repeat">;

function fieldsOf(a: Agreement | undefined, customerId: string, places: readonly Place[] | undefined): Fields {
  const [first_day = "", time = ""] = a ? a.recurrence.starts.split("T") : [];
  return {
    customer_id: a?.customer.id ?? customerId,
    place_id: a?.place_id ?? (places?.length === 1 ? places[0].id : ""),
    service_id: a?.service.id ?? "",
    duration_minutes: a ? minutesOf(a.service.duration_seconds) : "",
    first_day,
    first_time: time ? time.slice(0, 5) : "09:00",
    zone: a?.recurrence.zone ?? "",
    price: a ? amountInput(a.price) : "",
    currency: a?.price.currency ?? "USD",
    per: a?.price.per ?? "visit",
    initial: false,
    initial_day: "",
    initial_time: "09:00",
    initial_price: "",
    starts_on: a?.starts_on ?? "",
    ends_on: a?.ends_on ?? "",
    job_horizon_days: String(a?.job_horizon_days ?? JOB_HORIZON_DAYS.default),
    arrival_window_minutes: a?.arrival_window_seconds ? minutesOf(a.arrival_window_seconds) : "",
    notes: a?.notes ?? "",
  };
}

// An agreement's form, to make one or change one: who it's for (one of Customers' customers) and where (one of that
// customer's places, whose address is copied), which of the catalog's services is done at each visit and how long a
// visit takes (the service's own time unless it says), how often (a picker that builds the recurrence's rule: every so
// many weeks on chosen days, or months on the nth weekday or a day of the month, only in some months if it's seasonal;
// or the rule written out), the first regular visit's day and time in its zone, the price and what it's the price of,
// a first visit apart from the rest at its own time and price, how far ahead each occurrence becomes a job in Field
// service and the arrival window promised, when it starts and ends, and notes. Made as an offline client makes it:
// the agreement's ID made here (a TypeID over a UUIDv7) and an Idempotency-Key, both kept for a retry of the same
// thing, so a double submit makes one agreement. Changing one sends only what's different (a merge patch) with
// If-Match, the version shown: when it's changed since, the person is told and the page is reloaded under the form,
// so a second save makes the change to the latest.
export function AgreementForm({
  slug,
  workspaceId,
  agreement,
  customerId = "",
  customers,
  places: initialPlaces,
  services,
  currencies,
}: {
  slug: string;
  workspaceId: string;
  /** the agreement being changed; none to make one */
  agreement?: Agreement;
  /** a new agreement's customer, Customers', when the page was opened from one */
  customerId?: string;
  /** who it can be for: the workspace's customers */
  customers: readonly Pick<Customer, "id" | "name">[];
  /** the places of the customer it's for, when it's known as the page is drawn */
  places?: readonly Place[];
  /** what can be done: the catalog's active services */
  services: readonly Item[];
  currencies: readonly { code: string; name: string }[];
}) {
  const router = useRouter();
  const [fields, setFields] = useState<Fields>(() => fieldsOf(agreement, customerId, initialPlaces));
  const [places, setPlaces] = useState<readonly Place[] | undefined>(initialPlaces);
  const [repeat, setRepeat] = useState<RepeatState>(() => repeatState(agreement?.recurrence.rule));
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const id = useRef<string | null>(null);
  const last = useRef<{ body: string; key: string } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const set = <K extends keyof Fields>(name: K, value: Fields[K]) => setFields((f) => ({ ...f, [name]: value }));
  const setR = (patch: Partial<RepeatState>) => setRepeat((r) => ({ ...r, ...patch }));

  // A new agreement starts in the browser's zone, tomorrow, until someone chooses: the server can't know either, so
  // it draws them empty and the browser fills them in.
  const browserZone = useSyncExternalStore(subscribe, localZone, () => "");
  const zone = fields.zone || browserZone;
  const firstDay = fields.first_day || (browserZone ? addDays(dayIn(browserZone), 1) : "");

  const zones = useMemo(() => {
    const all = Intl.supportedValuesOf("timeZone");
    return zone && !all.includes(zone) ? [zone, ...all] : all;
  }, [zone]);

  const built = repeatOf(repeat, firstDay);
  const weekdays = weekdaysOf(repeat, firstDay);
  const rule = buildRule(built);
  const words = rule ? describeRule(rule) : null;

  // The agreement's own customer and service stay choices, named as it has them, when they're past the first 100 or
  // the service is no longer offered.
  const customerChoices =
    agreement && !customers.some((c) => c.id === agreement.customer.id)
      ? [{ id: agreement.customer.id, name: agreement.customer.name }, ...customers]
      : customers;
  const serviceChoices: readonly Pick<Item, "id" | "name" | "duration">[] =
    agreement?.service.id && !services.some((s) => s.id === agreement.service.id)
      ? [{ id: agreement.service.id, name: agreement.service.name, duration: null }, ...services]
      : services;
  const service = serviceChoices.find((s) => s.id === fields.service_id);

  /** Chooses who it's for, then asks for their places; one place is chosen for them. */
  async function chooseCustomer(customer: string) {
    setFields((f) => ({ ...f, customer_id: customer, place_id: "" }));
    setPlaces(undefined);
    if (customer === "") {
      return;
    }
    const res = await customerPlaces(workspaceId, customer);
    if (!res.ok) {
      setResult(res);
      return;
    }
    setPlaces(res.places);
    if (res.places.length === 1) {
      setFields((f) => (f.customer_id === customer ? { ...f, place_id: res.places[0].id } : f));
    }
  }

  /** Chooses the service, and a visit's length with it: its own time, empty when it has none. */
  function chooseService(serviceId: string) {
    const chosen = serviceChoices.find((s) => s.id === serviceId);
    setFields((f) => ({ ...f, service_id: serviceId, duration_minutes: minutesOf(chosen?.duration) }));
  }

  function chooseMode(mode: RepeatState["mode"]) {
    const day = isDay(firstDay) ? firstDay : undefined;
    setRepeat((r) => ({
      ...r,
      mode,
      ...(mode === "monthly" && day
        ? { nth: nthOf(day), weekday: weekdayOf(day), day: String(Number(day.slice(8))) }
        : {}),
      ...(mode === "custom" && r.rule === "" ? { rule } : {}),
    }));
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    id.current ??= newTypeId("agreement");
    const draft: AgreementDraft = {
      ...fields,
      zone,
      first_day: firstDay,
      id: agreement?.id ?? id.current,
      repeat: built,
    };
    const res = agreementBody(draft);
    if (!res.ok) {
      setResult({ ok: false, message: "Check the fields marked.", errors: res.errors });
      return;
    }
    const body = JSON.stringify(res.body);
    if (!last.current || last.current.body !== body) {
      last.current = { body, key: crypto.randomUUID() };
    }
    setPending(true);
    let out: WriteResult;
    if (agreement) {
      const patch = agreementPatch(agreement, res.body);
      if (Object.keys(patch).length === 0) {
        router.push(`/${slug}/agreements/${agreement.id}`);
        return;
      }
      out = await updateAgreement(slug, workspaceId, agreement.id, agreement.version, patch, last.current.key);
    } else {
      out = await createAgreement(slug, workspaceId, res.body, last.current.key);
    }
    // On success the action goes on to the agreement's page; only what went wrong comes back.
    setPending(false);
    setResult(out);
    if (isStale(out)) {
      last.current = null;
      router.refresh();
    }
  }

  const err = (field: string) => errorFor(errors, field);
  const message = isStale(failed)
    ? "Someone changed this agreement since you opened it. The page now has their change: check your edits, then save again to make them to the latest."
    : failed && formMessage(failed, FIELDS);

  return (
    <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-8">
      <FailedAlert
        title={agreement ? "The agreement wasn't saved" : "The agreement wasn't added"}
        message={message}
        requestId={failed?.requestId}
      />

      <Part legend="Customer" description="Who the visits are for, and where they are: one of the customer's places.">
        {customerChoices.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            The workspace has no customers yet. Add a customer and one of their places in the Customers app first.
          </p>
        ) : (
          <>
            <FormField id="agreement-customer" label="Customer" error={err("customer.id") ?? err("customer")}>
              {(control) => (
                <NativeSelect
                  {...control}
                  required
                  value={fields.customer_id}
                  onChange={(e) => chooseCustomer(e.target.value)}
                  className="w-full sm:max-w-md"
                >
                  <NativeSelectOption value="">Choose a customer</NativeSelectOption>
                  {customerChoices.map((c) => (
                    <NativeSelectOption key={c.id} value={c.id}>
                      {c.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            <FormField
              id="agreement-place"
              label="Place"
              description={
                fields.customer_id === ""
                  ? "Choose the customer first."
                  : places?.length === 0
                    ? "This customer has no places yet: add one in the Customers app."
                    : "Its address is kept with the agreement, for each visit."
              }
              error={err("place_id")}
            >
              {(control) => (
                <NativeSelect
                  {...control}
                  required
                  disabled={!places || places.length === 0}
                  value={fields.place_id}
                  onChange={(e) => set("place_id", e.target.value)}
                  className="w-full sm:max-w-md"
                >
                  <NativeSelectOption value="">
                    {places ? "Choose a place" : fields.customer_id === "" ? "No customer chosen" : "Loading places…"}
                  </NativeSelectOption>
                  {places?.map((p) => (
                    <NativeSelectOption key={p.id} value={p.id}>
                      {placeLabel(p)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
          </>
        )}
      </Part>

      <Part legend="Service" description="What's done at each visit, from the catalog, and how long a visit takes.">
        {serviceChoices.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            The catalog has no services yet. Add the service you provide to the catalog first.
          </p>
        ) : (
          <>
            <FormField id="agreement-service" label="Service" error={err("service.id") ?? err("service")}>
              {(control) => (
                <NativeSelect
                  {...control}
                  required
                  value={fields.service_id}
                  onChange={(e) => chooseService(e.target.value)}
                  className="w-full sm:max-w-md"
                >
                  <NativeSelectOption value="">Choose a service</NativeSelectOption>
                  {serviceChoices.map((s) => (
                    <NativeSelectOption key={s.id} value={s.id}>
                      {s.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            <FormField
              id="agreement-duration"
              label="Visit length, in minutes"
              description={
                service?.duration
                  ? `The service takes ${minutesOf(service.duration)} minutes unless you say.`
                  : "The service has no time of its own: say how long a visit takes."
              }
              error={err("service.duration_seconds")}
            >
              {(control) => (
                <Input
                  {...control}
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={1440}
                  value={fields.duration_minutes}
                  onChange={(e) => set("duration_minutes", e.target.value)}
                  className="sm:max-w-40"
                />
              )}
            </FormField>
          </>
        )}
      </Part>

      <Part legend="How often" description="When the visits fall, from the first regular one on.">
        <FormField id="agreement-repeats" label="Repeats" error={err("recurrence")}>
          {(control) => (
            <NativeSelect
              {...control}
              value={repeat.mode}
              onChange={(e) => chooseMode(e.target.value as RepeatState["mode"])}
              className="sm:max-w-md"
            >
              <NativeSelectOption value="weekly">Every so many weeks</NativeSelectOption>
              <NativeSelectOption value="monthly">Every so many months</NativeSelectOption>
              <NativeSelectOption value="custom">A rule written out (advanced)</NativeSelectOption>
            </NativeSelect>
          )}
        </FormField>
        {repeat.mode !== "custom" && (
          <FormField
            id="agreement-interval"
            label={repeat.mode === "weekly" ? "Every how many weeks" : "Every how many months"}
          >
            {(control) => (
              <Input
                {...control}
                type="number"
                inputMode="numeric"
                min={1}
                max={52}
                value={repeat.interval}
                onChange={(e) => setR({ interval: e.target.value })}
                className="sm:max-w-40"
              />
            )}
          </FormField>
        )}
        {repeat.mode === "weekly" && (
          <FieldSet className="gap-3">
            <FieldLegend variant="label">On</FieldLegend>
            <div className="flex flex-wrap gap-x-5 gap-y-3">
              {WEEKDAYS.map((d) => (
                <div key={d} className="flex items-center gap-2">
                  <Checkbox
                    id={`agreement-day-${d}`}
                    checked={weekdays.includes(d)}
                    onCheckedChange={(on) =>
                      setR({ weekdays: on ? [...weekdays, d] : weekdays.filter((w) => w !== d) })
                    }
                  />
                  <Label htmlFor={`agreement-day-${d}`} className="font-normal">
                    {weekdayName(d)}
                  </Label>
                </div>
              ))}
            </div>
          </FieldSet>
        )}
        {repeat.mode === "monthly" && (
          <FieldSet className="gap-3">
            <FieldLegend variant="label">On</FieldLegend>
            <div className="flex flex-wrap items-center gap-2">
              <label htmlFor="agreement-monthly-by" className="sr-only">
                On a weekday or a day of the month
              </label>
              <NativeSelect
                id="agreement-monthly-by"
                value={repeat.monthlyBy}
                onChange={(e) => setR({ monthlyBy: e.target.value as RepeatState["monthlyBy"] })}
              >
                <NativeSelectOption value="weekday">A weekday of the month</NativeSelectOption>
                <NativeSelectOption value="day">A day of the month</NativeSelectOption>
              </NativeSelect>
              {repeat.monthlyBy === "weekday" ? (
                <>
                  <label htmlFor="agreement-nth" className="sr-only">
                    Which one
                  </label>
                  <NativeSelect
                    id="agreement-nth"
                    value={String(repeat.nth)}
                    onChange={(e) => setR({ nth: Number(e.target.value) as Nth })}
                  >
                    {NTHS.map((n) => (
                      <NativeSelectOption key={n} value={String(n)}>
                        The {nthWord(n)}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                  <label htmlFor="agreement-month-weekday" className="sr-only">
                    Weekday
                  </label>
                  <NativeSelect
                    id="agreement-month-weekday"
                    value={repeat.weekday}
                    onChange={(e) => setR({ weekday: e.target.value as Weekday })}
                  >
                    {WEEKDAYS.map((d) => (
                      <NativeSelectOption key={d} value={d}>
                        {weekdayName(d)}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                </>
              ) : (
                <>
                  <label htmlFor="agreement-month-day" className="sr-only">
                    Day of the month
                  </label>
                  <NativeSelect
                    id="agreement-month-day"
                    value={repeat.day}
                    onChange={(e) => setR({ day: e.target.value })}
                  >
                    {[...Array.from({ length: 31 }, (_, i) => i + 1), -1].map((n) => (
                      <NativeSelectOption key={n} value={String(n)}>
                        The {dayOrdinal(n)}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                </>
              )}
            </div>
          </FieldSet>
        )}
        {repeat.mode !== "custom" && (
          <FieldSet className="gap-3">
            <div className="flex items-center gap-2">
              <Checkbox
                id="agreement-seasonal"
                checked={repeat.seasonal}
                onCheckedChange={(on) => setR({ seasonal: on })}
              />
              <Label htmlFor="agreement-seasonal" className="font-normal">
                Only in some months of the year
              </Label>
            </div>
            {repeat.seasonal && (
              <fieldset className="flex flex-col gap-3">
                <legend className="sr-only">Months</legend>
                <div className="grid grid-cols-2 gap-x-5 gap-y-3 sm:grid-cols-4">
                  {MONTHS.map((name, i) => (
                    <div key={name} className="flex items-center gap-2">
                      <Checkbox
                        id={`agreement-month-${i + 1}`}
                        checked={repeat.months.includes(i + 1)}
                        onCheckedChange={(on) =>
                          setR({ months: on ? [...repeat.months, i + 1] : repeat.months.filter((m) => m !== i + 1) })
                        }
                      />
                      <Label htmlFor={`agreement-month-${i + 1}`} className="font-normal">
                        {name}
                      </Label>
                    </div>
                  ))}
                </div>
              </fieldset>
            )}
          </FieldSet>
        )}
        {repeat.mode === "custom" && (
          <FormField
            id="agreement-rule"
            label="Rule"
            description="An RFC 5545 RRULE without DTSTART, such as FREQ=MONTHLY;INTERVAL=2;BYDAY=1WE. The first visit below anchors it."
          >
            {(control) => (
              <Input
                {...control}
                maxLength={500}
                autoComplete="off"
                spellCheck={false}
                value={repeat.rule}
                onChange={(e) => setR({ rule: e.target.value })}
                className="font-mono sm:max-w-xl"
              />
            )}
          </FormField>
        )}
        <p aria-live="polite" className="text-sm text-muted-foreground">
          {words ? (
            <>
              <span className="font-medium text-foreground">{words}</span>
              {repeat.mode !== "custom" && <span className="font-mono"> · {rule}</span>}
            </>
          ) : rule ? (
            <span className="font-mono">{rule}</span>
          ) : null}
        </p>
        <div className="grid gap-4 sm:grid-cols-3">
          <FormField id="agreement-first-day" label="First regular visit" error={err("recurrence.starts")}>
            {(control) => (
              <Input
                {...control}
                type="date"
                required
                value={firstDay}
                onChange={(e) => set("first_day", e.target.value)}
              />
            )}
          </FormField>
          <FormField id="agreement-first-time" label="At">
            {(control) => (
              <Input
                {...control}
                type="time"
                required
                value={fields.first_time}
                onChange={(e) => set("first_time", e.target.value)}
              />
            )}
          </FormField>
          <FormField id="agreement-zone" label="Time zone" error={err("recurrence.zone")}>
            {(control) => (
              <NativeSelect {...control} value={zone} onChange={(e) => set("zone", e.target.value)}>
                {zone === "" && <NativeSelectOption value="">Choose a zone</NativeSelectOption>}
                {zones.map((z) => (
                  <NativeSelectOption key={z} value={z}>
                    {z.replaceAll("_", " ")}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
        </div>
      </Part>

      <Part legend="Price">
        <div className="grid gap-4 sm:grid-cols-3">
          <FormField id="agreement-price" label="Amount" error={err("price.amount")}>
            {(control) => (
              <Input
                {...control}
                inputMode="decimal"
                required
                autoComplete="off"
                placeholder="45.00"
                value={fields.price}
                onChange={(e) => set("price", e.target.value)}
              />
            )}
          </FormField>
          <FormField id="agreement-currency" label="Currency" error={err("price.currency")}>
            {(control) => (
              <NativeSelect {...control} value={fields.currency} onChange={(e) => set("currency", e.target.value)}>
                {currencies.map((c) => (
                  <NativeSelectOption key={c.code} value={c.code}>
                    {c.code} · {c.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
          <FormField id="agreement-per" label="Per" error={err("price.per")}>
            {(control) => (
              <NativeSelect {...control} value={fields.per} onChange={(e) => set("per", e.target.value as PricePer)}>
                {PRICE_PERS.map((p) => (
                  <NativeSelectOption key={p.value} value={p.value}>
                    {p.label}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
        </div>
      </Part>

      {!agreement && (
        <Part
          legend="First visit"
          description="Optional: a visit before the regular ones, at its own time and price, such as a first treatment."
        >
          <div className="flex items-center gap-2">
            <Checkbox id="agreement-initial" checked={fields.initial} onCheckedChange={(on) => set("initial", on)} />
            <Label htmlFor="agreement-initial" className="font-normal">
              Add a first visit apart from the rest
            </Label>
          </div>
          {fields.initial && (
            <div className="grid gap-4 sm:grid-cols-3">
              <FormField id="agreement-initial-day" label="Day" error={err("initial.at")}>
                {(control) => (
                  <Input
                    {...control}
                    type="date"
                    value={fields.initial_day}
                    onChange={(e) => set("initial_day", e.target.value)}
                  />
                )}
              </FormField>
              <FormField id="agreement-initial-time" label="At">
                {(control) => (
                  <Input
                    {...control}
                    type="time"
                    value={fields.initial_time}
                    onChange={(e) => set("initial_time", e.target.value)}
                  />
                )}
              </FormField>
              <FormField
                id="agreement-initial-price"
                label={`Price, in ${fields.currency}`}
                error={err("initial.price")}
              >
                {(control) => (
                  <Input
                    {...control}
                    inputMode="decimal"
                    autoComplete="off"
                    value={fields.initial_price}
                    onChange={(e) => set("initial_price", e.target.value)}
                  />
                )}
              </FormField>
            </div>
          )}
        </Part>
      )}

      <Part
        legend="Jobs"
        description="Each visit becomes a job in Field service ahead of its day, to book a technician for it."
      >
        <div className="grid gap-4 sm:max-w-md sm:grid-cols-2">
          <FormField
            id="agreement-job-horizon"
            label="Days ahead"
            description={`How far ahead each job is made: ${JOB_HORIZON_DAYS.min} to ${JOB_HORIZON_DAYS.max} days.`}
            error={err("job_horizon_days")}
          >
            {(control) => (
              <Input
                {...control}
                type="number"
                inputMode="numeric"
                min={JOB_HORIZON_DAYS.min}
                max={JOB_HORIZON_DAYS.max}
                required
                value={fields.job_horizon_days}
                onChange={(e) => set("job_horizon_days", e.target.value)}
              />
            )}
          </FormField>
          <FormField
            id="agreement-arrival-window"
            label="Arrival window, in minutes"
            description="Optional: how long after each visit's time the customer is told to expect the technician."
            error={err("arrival_window_seconds")}
          >
            {(control) => (
              <Input
                {...control}
                type="number"
                inputMode="numeric"
                min={ARRIVAL_WINDOW_MINUTES.min}
                max={ARRIVAL_WINDOW_MINUTES.max}
                value={fields.arrival_window_minutes}
                onChange={(e) => set("arrival_window_minutes", e.target.value)}
              />
            )}
          </FormField>
        </div>
      </Part>

      <Part legend="Term" description="When it covers: until it's cancelled unless it ends on a day.">
        <div className="grid gap-4 sm:max-w-md sm:grid-cols-2">
          {!agreement && (
            <FormField
              id="agreement-starts-on"
              label="Starts on"
              description="Optional: the first regular visit's day unless you say."
              error={err("starts_on")}
            >
              {(control) => (
                <Input
                  {...control}
                  type="date"
                  value={fields.starts_on}
                  onChange={(e) => set("starts_on", e.target.value)}
                />
              )}
            </FormField>
          )}
          <FormField
            id="agreement-ends-on"
            label="Ends on"
            description="Optional: its last day."
            error={err("ends_on")}
          >
            {(control) => (
              <Input {...control} type="date" value={fields.ends_on} onChange={(e) => set("ends_on", e.target.value)} />
            )}
          </FormField>
        </div>
      </Part>

      <FormField
        id="agreement-notes"
        label="Notes"
        description="Optional: what whoever does the visits should know, such as how to get in."
        error={err("notes")}
      >
        {(control) => (
          <Textarea
            {...control}
            maxLength={5000}
            rows={3}
            value={fields.notes}
            onChange={(e) => set("notes", e.target.value)}
          />
        )}
      </FormField>

      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Link
          href={agreement ? `/${slug}/agreements/${agreement.id}` : `/${slug}/agreements`}
          className={buttonVariants({ variant: "outline" })}
        >
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {agreement ? "Save" : "Add agreement"}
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
