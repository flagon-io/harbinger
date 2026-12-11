"use client";

import { PlusIcon, XIcon } from "lucide-react";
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
import { addDays, dayIn, PRICE_PERS } from "@/lib/agreements";
import type { Item } from "@/lib/catalog";
import { errorFor, formMessage } from "@/lib/forms";
import { addressLine, type Customer, type Place } from "@/lib/jobs";
import { formatRate } from "@/lib/money";
import {
  emptyLine,
  type ItemPrice,
  type LineDraft,
  type Quote,
  quoteBody,
  type QuoteDraft,
  quoteDraftOf,
  quotePatch,
} from "@/lib/quotes";

import { isStale, type WriteResult } from "../_quotes/write-result";
import { createQuote, customerPlaces, updateQuote } from "./actions";

const FIELDS = ["id", "title", "customer_id", "place_id", "contact_id", "expires_on", "message", "zone", "lines"];

const subscribe = () => () => {};

/** The browser's time zone. */
const localZone = () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";

/** A contact the form can make a quote for. */
export type ContactChoice = { id: string; name: string };

function emptyDraft(): QuoteDraft {
  return {
    title: "",
    for: "customer",
    customer_id: "",
    place_id: "",
    contact_id: "",
    expires_on: "",
    message: "",
    zone: "",
    lines: [emptyLine()],
  };
}

// A quote's form, to make a draft or change one: who it's for (a customer and one of their places, or a contact), what
// it's called, until when it's good and a message for them, and its lines: each an item from the catalog, how many,
// a price of its own if it isn't the catalog's, billed once or on a schedule. A recurring line repeats every so many
// weeks or months from its first regular visit, at a local time in the quote's zone (the browser's, until chosen), is
// priced per visit or per period, and may have a first visit apart at its own time and price. Made as an offline
// client makes it: the quote's ID made here (a TypeID over a UUIDv7) and an Idempotency-Key, both kept for a retry of
// the same thing, so a double submit makes one quote. Changing a draft sends only what's different (a merge patch) with
// If-Match, the version shown: when it's changed since, the person is told and the page is reloaded under the form.
export function QuoteForm({
  slug,
  workspaceId,
  quote,
  customers,
  contacts,
  items,
  places: initialPlaces,
}: {
  slug: string;
  workspaceId: string;
  /** the draft being changed; none to make one */
  quote?: Quote;
  customers: readonly Customer[];
  contacts: readonly ContactChoice[];
  items: readonly Item[];
  /** the draft's customer's places, when it has one */
  places?: readonly Place[];
}) {
  const router = useRouter();
  const [draft, setDraft] = useState<QuoteDraft>(() => (quote ? quoteDraftOf(quote) : emptyDraft()));
  const [places, setPlaces] = useState<readonly Place[] | undefined>(initialPlaces);
  const [lineKeys, setLineKeys] = useState(() => draft.lines.map((_, i) => i));
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<WriteResult>();
  const id = useRef<string | null>(null);
  const last = useRef<{ body: string; key: string } | null>(null);
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const err = (field: string) => errorFor(errors, field);

  const set = <K extends keyof QuoteDraft>(name: K, value: QuoteDraft[K]) => setDraft((d) => ({ ...d, [name]: value }));
  const setLine = (i: number, patch: Partial<LineDraft>) =>
    setDraft((d) => ({ ...d, lines: d.lines.map((l, j) => (j === i ? { ...l, ...patch } : l)) }));

  // A schedule starts in the browser's zone, tomorrow, until someone chooses: the server can't know either, so it
  // draws them empty and the browser fills them in.
  const browserZone = useSyncExternalStore(subscribe, localZone, () => "");
  const zone = draft.zone || browserZone;
  const tomorrow = browserZone ? addDays(dayIn(browserZone), 1) : "";
  const recurring = draft.lines.some((l) => l.billing === "recurring");

  const zones = useMemo(() => {
    const all = Intl.supportedValuesOf("timeZone");
    return zone && !all.includes(zone) ? [zone, ...all] : all;
  }, [zone]);

  // What a typed price is in: its item's currency and unit, or for a line the quote has, the price it has.
  const prices = useMemo(() => {
    const map = new Map<string, ItemPrice>();
    for (const line of quote?.lines ?? []) {
      map.set(line.item_id, { currency: line.unit_price.currency, per: line.unit_price.per });
    }
    for (const item of items) {
      map.set(item.id, { currency: item.unit_price.currency, per: item.unit_price.per });
    }
    return map;
  }, [items, quote]);

  // The items to choose from: the catalog's active ones, and any a draft's line has that's no longer offered.
  const choices = useMemo(() => {
    const offered = new Set(items.map((i) => i.id));
    const kept = (quote?.lines ?? [])
      .filter((l) => !offered.has(l.item_id))
      .map((l) => ({ id: l.item_id, name: l.name, unit_price: l.unit_price }));
    return [...items.map((i) => ({ id: i.id, name: i.name, unit_price: i.unit_price })), ...kept];
  }, [items, quote]);

  async function chooseCustomer(customerId: string) {
    setDraft((d) => ({ ...d, customer_id: customerId, place_id: "" }));
    setPlaces(undefined);
    if (customerId === "") return;
    const res = await customerPlaces(workspaceId, customerId);
    if (res.ok) {
      setPlaces(res.places);
      if (res.places.length === 1) set("place_id", res.places[0].id);
    } else {
      setResult(res);
    }
  }

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    id.current ??= newTypeId("quote");
    const filled: QuoteDraft = {
      ...draft,
      id: quote?.id ?? id.current,
      zone,
      lines: draft.lines.map((l) =>
        l.billing === "recurring" && l.first_day === "" ? { ...l, first_day: tomorrow } : l,
      ),
    };
    const res = quoteBody(filled, prices);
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
    if (quote) {
      const patch = quotePatch(quote, res.body);
      if (Object.keys(patch).length === 0) {
        router.push(`/${slug}/quotes/${quote.id}`);
        return;
      }
      out = await updateQuote(slug, workspaceId, quote.id, quote.version, patch, last.current.key);
    } else {
      out = await createQuote(slug, workspaceId, res.body, last.current.key);
    }
    // On success the action goes on to the quote's page; only what went wrong comes back.
    setPending(false);
    setResult(out);
    if (isStale(out)) {
      last.current = null;
      router.refresh();
    }
  }

  const message = isStale(failed)
    ? "Someone changed this quote since you opened it. The page now has their change: check your edits, then save again to make them to the latest."
    : failed && formMessage(failed, FIELDS);

  return (
    <form ref={form} onSubmit={submit} noValidate className="flex flex-col gap-8">
      <FailedAlert
        title={quote ? "The quote wasn't saved" : "The quote wasn't added"}
        message={message}
        requestId={failed?.requestId}
      />

      <Part legend="Customer" description="Who it's for: one of your customers, at one of their places, or a contact.">
        <FormField id="quote-for" label="For">
          {(control) => (
            <NativeSelect
              {...control}
              value={draft.for}
              onChange={(e) => set("for", e.target.value as QuoteDraft["for"])}
              className="sm:max-w-md"
            >
              <NativeSelectOption value="customer">A customer</NativeSelectOption>
              <NativeSelectOption value="contact">A contact who isn&apos;t a customer yet</NativeSelectOption>
            </NativeSelect>
          )}
        </FormField>
        {draft.for === "customer" ? (
          <>
            <FormField
              id="quote-customer"
              label="Customer"
              description={customers.length === 0 ? "No customers yet: add one in the Customers app." : undefined}
              error={err("customer_id")}
            >
              {(control) => (
                <NativeSelect
                  {...control}
                  required
                  value={draft.customer_id}
                  onChange={(e) => chooseCustomer(e.target.value)}
                  className="sm:max-w-md"
                >
                  <NativeSelectOption value="">Choose a customer</NativeSelectOption>
                  {customers.map((c) => (
                    <NativeSelectOption key={c.id} value={c.id}>
                      {c.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
            <FormField
              id="quote-place"
              label="Place"
              description={
                draft.customer_id === ""
                  ? "Optional. Choose the customer first."
                  : places?.length === 0
                    ? "This customer has no places yet: add one in the Customers app."
                    : "Optional: where the work is done."
              }
              error={err("place_id")}
            >
              {(control) => (
                <NativeSelect
                  {...control}
                  disabled={!places || places.length === 0}
                  value={draft.place_id}
                  onChange={(e) => set("place_id", e.target.value)}
                  className="sm:max-w-md"
                >
                  <NativeSelectOption value="">{places ? "No place" : "No customer chosen"}</NativeSelectOption>
                  {places?.map((p) => (
                    <NativeSelectOption key={p.id} value={p.id}>
                      {p.label ? `${p.label}: ${addressLine(p.address)}` : addressLine(p.address)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
          </>
        ) : (
          <FormField
            id="quote-contact"
            label="Contact"
            description={contacts.length === 0 ? "No contacts yet: add one in the Contacts app." : undefined}
            error={err("contact_id")}
          >
            {(control) => (
              <NativeSelect
                {...control}
                required
                value={draft.contact_id}
                onChange={(e) => set("contact_id", e.target.value)}
                className="sm:max-w-md"
              >
                <NativeSelectOption value="">Choose a contact</NativeSelectOption>
                {contacts.map((c) => (
                  <NativeSelectOption key={c.id} value={c.id}>
                    {c.name}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
        )}
      </Part>

      <Part legend="Quote">
        <FormField id="quote-title" label="Title" error={err("title")}>
          {(control) => (
            <Input
              {...control}
              required
              maxLength={200}
              autoComplete="off"
              placeholder="Lawn care for the season"
              value={draft.title}
              onChange={(e) => set("title", e.target.value)}
              className="sm:max-w-md"
            />
          )}
        </FormField>
        <FormField
          id="quote-expires-on"
          label="Good until"
          description="Optional: the last day it can be accepted."
          error={err("expires_on")}
        >
          {(control) => (
            <Input
              {...control}
              type="date"
              value={draft.expires_on}
              onChange={(e) => set("expires_on", e.target.value)}
              className="sm:max-w-48"
            />
          )}
        </FormField>
        <FormField
          id="quote-message"
          label="Message"
          description="Optional: what the customer reads above the lines."
          error={err("message")}
        >
          {(control) => (
            <Textarea
              {...control}
              maxLength={5000}
              rows={3}
              value={draft.message}
              onChange={(e) => set("message", e.target.value)}
            />
          )}
        </FormField>
      </Part>

      <Part
        legend="Lines"
        description="What's offered, from the catalog. A recurring line becomes an agreement once the quote is accepted."
      >
        {draft.lines.length === 0 && <p className="text-sm text-muted-foreground">No lines yet.</p>}
        <ol className="flex flex-col gap-6">
          {draft.lines.map((line, i) => {
            const at = (field: string) => err(`lines.${i}.${field}`);
            const fid = (field: string) => `quote-line-${lineKeys[i]}-${field}`;
            const item = choices.find((c) => c.id === line.item_id);
            return (
              <li key={lineKeys[i]} className="rounded-lg border p-4">
                <FieldSet>
                  <div className="flex items-center justify-between gap-2">
                    <FieldLegend variant="label">Line {i + 1}</FieldLegend>
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`Remove line ${i + 1}`}
                      onClick={() => {
                        setLineKeys(lineKeys.filter((_, j) => j !== i));
                        setDraft((d) => ({ ...d, lines: d.lines.filter((_, j) => j !== i) }));
                      }}
                    >
                      <XIcon aria-hidden />
                    </Button>
                  </div>
                  <FieldGroup>
                    <FormField id={fid("item")} label="Item" error={at("item_id")}>
                      {(control) => (
                        <NativeSelect
                          {...control}
                          required
                          value={line.item_id}
                          onChange={(e) => setLine(i, { item_id: e.target.value, price: "" })}
                          className="w-full sm:max-w-md"
                        >
                          <NativeSelectOption value="">Choose an item</NativeSelectOption>
                          {choices.map((c) => (
                            <NativeSelectOption key={c.id} value={c.id}>
                              {c.name} · {formatRate(c.unit_price)}
                            </NativeSelectOption>
                          ))}
                        </NativeSelect>
                      )}
                    </FormField>
                    <div className="grid gap-4 sm:grid-cols-3">
                      <FormField id={fid("quantity")} label="Quantity" error={at("quantity")}>
                        {(control) => (
                          <Input
                            {...control}
                            inputMode="decimal"
                            autoComplete="off"
                            value={line.quantity}
                            onChange={(e) => setLine(i, { quantity: e.target.value })}
                          />
                        )}
                      </FormField>
                      <FormField
                        id={fid("price")}
                        label={item ? `Price, in ${item.unit_price.currency}` : "Price"}
                        description="Optional: the catalog's unless you say."
                        error={at("unit_price")}
                      >
                        {(control) => (
                          <Input
                            {...control}
                            inputMode="decimal"
                            autoComplete="off"
                            placeholder={item ? formatRate(item.unit_price) : undefined}
                            value={line.price}
                            onChange={(e) => setLine(i, { price: e.target.value })}
                          />
                        )}
                      </FormField>
                      <FormField id={fid("billing")} label="Billed">
                        {(control) => (
                          <NativeSelect
                            {...control}
                            value={line.billing}
                            onChange={(e) => setLine(i, { billing: e.target.value as LineDraft["billing"] })}
                            className="w-full"
                          >
                            <NativeSelectOption value="one_time">Once</NativeSelectOption>
                            <NativeSelectOption value="recurring">On a schedule</NativeSelectOption>
                          </NativeSelect>
                        )}
                      </FormField>
                    </div>
                    <FormField
                      id={fid("description")}
                      label="Description"
                      description="Optional: the catalog's description unless you say."
                      error={at("description")}
                    >
                      {(control) => (
                        <Input
                          {...control}
                          maxLength={2000}
                          autoComplete="off"
                          value={line.description}
                          onChange={(e) => setLine(i, { description: e.target.value })}
                        />
                      )}
                    </FormField>
                    {line.billing === "recurring" && (
                      <Recurring
                        fid={fid}
                        line={line}
                        tomorrow={tomorrow}
                        currency={item?.unit_price.currency ?? "USD"}
                        error={at}
                        onChange={(patch) => setLine(i, patch)}
                      />
                    )}
                  </FieldGroup>
                </FieldSet>
              </li>
            );
          })}
        </ol>
        <div>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              setLineKeys([...lineKeys, Math.max(-1, ...lineKeys) + 1]);
              setDraft((d) => ({ ...d, lines: [...d.lines, emptyLine()] }));
            }}
          >
            <PlusIcon aria-hidden data-icon="inline-start" />
            Add a line
          </Button>
        </div>
        {recurring && (
          <FormField
            id="quote-zone"
            label="Time zone"
            description="The schedules' times are in it: yours unless you say."
            error={err("zone")}
          >
            {(control) => (
              <NativeSelect
                {...control}
                value={zone}
                onChange={(e) => set("zone", e.target.value)}
                className="sm:max-w-md"
              >
                {zone === "" && <NativeSelectOption value="">Choose a zone</NativeSelectOption>}
                {zones.map((z) => (
                  <NativeSelectOption key={z} value={z}>
                    {z.replaceAll("_", " ")}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
        )}
      </Part>

      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Link
          href={quote ? `/${slug}/quotes/${quote.id}` : `/${slug}/quotes`}
          className={buttonVariants({ variant: "outline" })}
        >
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {quote ? "Save" : "Add quote"}
        </Button>
      </div>
    </form>
  );
}

/** A recurring line's schedule: how often, its first regular visit, what its price is per, and a first visit apart. */
function Recurring({
  fid,
  line,
  tomorrow,
  currency,
  error,
  onChange,
}: {
  fid: (field: string) => string;
  line: LineDraft;
  tomorrow: string;
  currency: string;
  error: (field: string) => string | undefined;
  onChange: (patch: Partial<LineDraft>) => void;
}) {
  return (
    <>
      <div className="grid gap-4 sm:grid-cols-3">
        <FormField id={fid("every")} label="Every" error={error("recurrence")}>
          {(control) => (
            <Input
              {...control}
              type="number"
              inputMode="numeric"
              min={1}
              max={52}
              value={line.every}
              onChange={(e) => onChange({ every: e.target.value })}
            />
          )}
        </FormField>
        <FormField id={fid("unit")} label="Weeks or months">
          {(control) => (
            <NativeSelect
              {...control}
              value={line.unit}
              onChange={(e) => onChange({ unit: e.target.value as LineDraft["unit"] })}
              className="w-full"
            >
              <NativeSelectOption value="week">Weeks</NativeSelectOption>
              <NativeSelectOption value="month">Months</NativeSelectOption>
            </NativeSelect>
          )}
        </FormField>
        <FormField id={fid("per")} label="Price per">
          {(control) => (
            <NativeSelect
              {...control}
              value={line.per}
              onChange={(e) => onChange({ per: e.target.value })}
              className="w-full"
            >
              {PRICE_PERS.map((p) => (
                <NativeSelectOption key={p.value} value={p.value}>
                  {p.label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
      </div>
      <div className="grid gap-4 sm:grid-cols-3">
        <FormField id={fid("first-day")} label="First regular visit" error={error("recurrence.starts")}>
          {(control) => (
            <Input
              {...control}
              type="date"
              required
              value={line.first_day || tomorrow}
              onChange={(e) => onChange({ first_day: e.target.value })}
            />
          )}
        </FormField>
        <FormField id={fid("first-time")} label="At">
          {(control) => (
            <Input
              {...control}
              type="time"
              required
              value={line.first_time}
              onChange={(e) => onChange({ first_time: e.target.value })}
            />
          )}
        </FormField>
      </div>
      <div className="flex items-center gap-2">
        <Checkbox id={fid("initial")} checked={line.initial} onCheckedChange={(on) => onChange({ initial: on })} />
        <Label htmlFor={fid("initial")}>Add a first visit apart from the rest, at its own time and price</Label>
      </div>
      {line.initial && (
        <div className="grid gap-4 sm:grid-cols-3">
          <FormField id={fid("initial-day")} label="First visit" error={error("initial.at")}>
            {(control) => (
              <Input
                {...control}
                type="date"
                value={line.initial_day}
                onChange={(e) => onChange({ initial_day: e.target.value })}
              />
            )}
          </FormField>
          <FormField id={fid("initial-time")} label="At">
            {(control) => (
              <Input
                {...control}
                type="time"
                value={line.initial_time}
                onChange={(e) => onChange({ initial_time: e.target.value })}
              />
            )}
          </FormField>
          <FormField id={fid("initial-price")} label={`Its price, in ${currency}`} error={error("initial.price")}>
            {(control) => (
              <Input
                {...control}
                inputMode="decimal"
                autoComplete="off"
                value={line.initial_price}
                onChange={(e) => onChange({ initial_price: e.target.value })}
              />
            )}
          </FormField>
        </div>
      )}
    </>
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
