"use client";

import { PlusIcon, XIcon } from "lucide-react";
import Link from "next/link";
import { type FormEvent, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type LineDraft, linesBody } from "@/lib/invoicing";
import { CURRENCIES, formatRate, type Rate } from "@/lib/money";

import { createInvoice } from "../actions";
import { formParts } from "../invoices-sections";

const FIELDS = ["customer_id", "currency", "lines", "memo", "due_on"];

/** A customer the form offers: its ID, name and the currency it's billed in. */
export type CustomerChoice = { id: string; name: string; currency: string | null };

/** A catalog item the form offers: its ID, name and price. */
export type ItemChoice = { id: string; name: string; unit_price: Rate };

const blank = (key: number): LineDraft => ({ key, item_id: "", description: "", quantity: "1", unit_price: "" });

// A new invoice, a draft until it's issued: who it's to, in what currency (the customer's, when it has one), its lines
// (each an item from the catalog at its price unless another is typed, or one written in with its own), a memo shown
// on it, and when it's due, or the workspace's terms from its issue. Checked here first for what the API would refuse;
// sent with one Idempotency-Key for as long as what's sent stays the same, so a retry never makes two.
export function InvoiceForm({
  slug,
  workspaceId,
  customers,
  items,
  customerId,
}: {
  slug: string;
  workspaceId: string;
  customers: CustomerChoice[];
  items: ItemChoice[];
  /** the customer to start with: a link from their page names them */
  customerId?: string;
}) {
  const [customer, setCustomer] = useState(customerId ?? "");
  const chosen = customers.find((c) => c.id === customer);
  const [currency, setCurrency] = useState(chosen?.currency ?? "USD");
  const [lines, setLines] = useState<LineDraft[]>([blank(0)]);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const key = useRef<{ body: string; key: string } | null>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const offered = [...new Set([currency, ...CURRENCIES])];

  const setLine = (k: number, change: Partial<LineDraft>) =>
    setLines((all) => all.map((l) => (l.key === k ? { ...l, ...change } : l)));

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const built = linesBody(lines, currency, items);
    if (!customer) {
      setResult({
        ok: false,
        message: "Choose who it's to.",
        errors: { customer_id: "Choose who it's to.", ...(built.ok ? {} : built.errors) },
      });
      return;
    }
    if (!built.ok) {
      setResult({ ok: false, message: "Check the lines.", errors: built.errors });
      return;
    }
    const memo = String(data.get("memo") ?? "").trim();
    const due = String(data.get("due_on") ?? "");
    const body = {
      customer_id: customer,
      currency,
      lines: built.lines,
      ...(memo ? { memo } : {}),
      ...(due ? { due_on: due } : {}),
    };
    const text = JSON.stringify(body);
    if (key.current?.body !== text) key.current = { body: text, key: crypto.randomUUID() };
    setPending(true);
    const res = await createInvoice(slug, workspaceId, body, key.current.key);
    setPending(false);
    setResult(res);
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-10" noValidate>
      <FailedAlert
        title="The invoice wasn't made"
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldSet className="gap-4">
        <FieldLegend>{formParts[0].legend}</FieldLegend>
        {customers.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            The workspace has no customers yet.{" "}
            <Link href={`/${slug}/customers/new`} className="underline underline-offset-4">
              Add a customer
            </Link>{" "}
            first.
          </p>
        ) : (
          <FormField id="invoice-customer" label="Customer" error={errorFor(errors, "customer_id")}>
            {(control) => (
              <NativeSelect
                {...control}
                required
                value={customer}
                onChange={(e) => {
                  setCustomer(e.target.value);
                  const c = customers.find((x) => x.id === e.target.value);
                  if (c?.currency) setCurrency(c.currency);
                }}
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
        )}
        <FormField
          id="invoice-currency"
          label="Currency"
          description="The customer's, when it has one. Catalog items are priced in their own."
          error={errorFor(errors, "currency")}
        >
          {(control) => (
            <NativeSelect
              {...control}
              value={currency}
              onChange={(e) => setCurrency(e.target.value)}
              className="sm:max-w-40"
            >
              {offered.map((c) => (
                <NativeSelectOption key={c} value={c}>
                  {c}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
      </FieldSet>
      <FieldSet className="gap-4">
        <FieldLegend>{formParts[1].legend}</FieldLegend>
        <ol aria-label="Lines" className="flex flex-col gap-4">
          {lines.map((line, i) => {
            const id = `invoice-line-${line.key}`;
            const item = items.find((it) => it.id === line.item_id);
            const at = `lines.${i}`;
            return (
              <li key={line.key} className="flex flex-col gap-3 rounded-lg border p-4">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-sm font-medium">Line {i + 1}</span>
                  {lines.length > 1 && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      aria-label={`Remove line ${i + 1}`}
                      onClick={() => setLines((all) => all.filter((l) => l.key !== line.key))}
                    >
                      <XIcon aria-hidden />
                    </Button>
                  )}
                </div>
                <div className="grid gap-3 sm:grid-cols-2">
                  <FormField id={`${id}-item`} label="Item" error={errorFor(errors, `${at}.item_id`)}>
                    {(control) => (
                      <NativeSelect
                        {...control}
                        value={line.item_id}
                        onChange={(e) => setLine(line.key, { item_id: e.target.value })}
                      >
                        <NativeSelectOption value="">Written in</NativeSelectOption>
                        {items.map((it) => (
                          <NativeSelectOption key={it.id} value={it.id}>
                            {it.name} ({formatRate(it.unit_price)})
                          </NativeSelectOption>
                        ))}
                      </NativeSelect>
                    )}
                  </FormField>
                  <FormField
                    id={`${id}-description`}
                    label="Description"
                    description={item ? "Optional: the item's name when left empty." : undefined}
                    error={errorFor(errors, `${at}.description`)}
                  >
                    {(control) => (
                      <Input
                        {...control}
                        maxLength={500}
                        autoComplete="off"
                        value={line.description}
                        onChange={(e) => setLine(line.key, { description: e.target.value })}
                      />
                    )}
                  </FormField>
                  <FormField id={`${id}-quantity`} label="Quantity" error={errorFor(errors, `${at}.quantity`)}>
                    {(control) => (
                      <Input
                        {...control}
                        inputMode="decimal"
                        autoComplete="off"
                        value={line.quantity}
                        onChange={(e) => setLine(line.key, { quantity: e.target.value })}
                        className="sm:max-w-32"
                      />
                    )}
                  </FormField>
                  <FormField
                    id={`${id}-price`}
                    label={`Unit price (${item ? item.unit_price.currency : currency})`}
                    description={item ? "Optional: the item's price when left empty." : undefined}
                    error={errorFor(errors, `${at}.unit_price`)}
                  >
                    {(control) => (
                      <Input
                        {...control}
                        inputMode="decimal"
                        autoComplete="off"
                        placeholder={item ? undefined : "0.00"}
                        value={line.unit_price}
                        onChange={(e) => setLine(line.key, { unit_price: e.target.value })}
                        className="sm:max-w-40"
                      />
                    )}
                  </FormField>
                </div>
              </li>
            );
          })}
        </ol>
        <FieldError>{errors?.lines}</FieldError>
        {lines.length < 200 && (
          <div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => setLines((all) => [...all, blank(Math.max(-1, ...all.map((l) => l.key)) + 1)])}
            >
              <PlusIcon aria-hidden data-icon="inline-start" />
              Add a line
            </Button>
          </div>
        )}
      </FieldSet>
      <FieldSet className="gap-4">
        <FieldLegend>{formParts[2].legend}</FieldLegend>
        <FormField
          id="invoice-due"
          label="Due"
          description="Optional: the workspace's terms from the day it's issued when left empty."
          error={errorFor(errors, "due_on")}
        >
          {(control) => <Input {...control} name="due_on" type="date" className="sm:max-w-48" />}
        </FormField>
        <FormField
          id="invoice-memo"
          label="Memo"
          description="Optional: a note shown on the invoice."
          error={errorFor(errors, "memo")}
        >
          {(control) => <Textarea {...control} name="memo" maxLength={2000} rows={3} />}
        </FormField>
      </FieldSet>
      <div className="flex justify-end gap-2 border-t pt-4">
        <Link href={`/${slug}/invoices`} className={buttonVariants({ variant: "outline" })}>
          Cancel
        </Link>
        <Button type="submit" disabled={pending || customers.length === 0}>
          {pending && <Spinner aria-hidden />}
          Save draft
        </Button>
      </div>
    </form>
  );
}
