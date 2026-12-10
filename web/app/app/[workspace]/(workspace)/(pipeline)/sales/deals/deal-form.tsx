"use client";

import Link from "next/link";
import { type FormEvent, useCallback, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { FieldError, FieldGroup, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { Textarea } from "@harbinger/ui/components/ui/textarea";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import { type Deal, type Pipeline, amountInput } from "@/lib/sales";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { type Owner, OwnerSelect } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { RecordPicker, RecordsPicker } from "@/app/[workspace]/(workspace)/_crm/record-picker";
import type { Choice } from "@/app/[workspace]/(workspace)/_crm/choices";
import { findContacts, findCustomers } from "@/app/[workspace]/(workspace)/_crm/search-actions";
import { createDeal, updateDeal } from "../actions";

const FIELDS = [
  "name",
  "pipeline_id",
  "stage",
  "value",
  "expected_close_on",
  "customer_id",
  "contact_ids",
  "owner_id",
  "description",
];

/** The most contacts one deal names. */
const MAX_CONTACTS = 20;

// A deal's form, to make one or change one: what it's called, the pipeline and stage it's at, what it's worth (an
// amount in a currency, typed as people write it and sent in the currency's smallest unit), when it's expected to
// close, the customer it's for and the contacts on it (each searched by name), who owns it, and notes. A new deal is
// made with an Idempotency-Key, so a retry never makes two. Saved, it's on to the deal's page.
export function DealForm({
  slug,
  workspaceId,
  pipelines,
  deal,
  pipelineId,
  stage: initialStage,
  customer,
  contacts = [],
  currencies,
  currency,
  owners,
  defaultOwner,
}: {
  slug: string;
  workspaceId: string;
  pipelines: readonly Pipeline[];
  /** the deal being changed; none to make one */
  deal?: Deal;
  /** the pipeline a new deal starts in */
  pipelineId?: string;
  stage?: string;
  customer?: Choice;
  contacts?: Choice[];
  currencies: readonly { code: string; name: string }[];
  /** a new deal's currency: its customer's, or the one most deals here are in */
  currency: string;
  owners: readonly Owner[];
  defaultOwner?: string;
}) {
  const [stamp] = useIdempotencyKey();
  const [pipeline, setPipeline] = useState(
    deal?.pipeline_id ?? pipelines.find((p) => p.id === pipelineId)?.id ?? pipelines[0]?.id ?? "",
  );
  const stages = pipelines.find((p) => p.id === pipeline)?.stages ?? [];
  const [stage, setStage] = useState(deal?.stage ?? initialStage ?? stages[0]?.key ?? "");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const findCustomer = useCallback((q: string) => findCustomers(workspaceId, q), [workspaceId]);
  const findContact = useCallback((q: string) => findContacts(workspaceId, q, "person"), [workspaceId]);
  const valueError = errorFor(errors, "value");

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    let res: ActionResult;
    if (deal) {
      res = await updateDeal(slug, workspaceId, deal.id, data);
    } else {
      res = await createDeal(slug, workspaceId, data);
    }
    // On success the action goes on to the deal's page; only what went wrong comes back.
    setPending(false);
    setResult(res);
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title={deal ? "The deal wasn't saved" : "The deal wasn't added"}
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        <FormField id="deal-name" label="Name" error={errorFor(errors, "name")}>
          {(control) => (
            <Input
              {...control}
              name="name"
              required
              maxLength={200}
              autoComplete="off"
              defaultValue={deal?.name}
              placeholder="Office refit, phase 2"
              className="sm:max-w-md"
            />
          )}
        </FormField>
        <div className="grid gap-4 sm:max-w-md sm:grid-cols-2">
          {pipelines.length > 1 ? (
            <FormField id="deal-pipeline" label="Pipeline" error={errorFor(errors, "pipeline_id")}>
              {(control) => (
                <NativeSelect
                  {...control}
                  name="pipeline_id"
                  value={pipeline}
                  onChange={(e) => {
                    setPipeline(e.target.value);
                    setStage(pipelines.find((p) => p.id === e.target.value)?.stages[0]?.key ?? "");
                  }}
                >
                  {pipelines.map((p) => (
                    <NativeSelectOption key={p.id} value={p.id}>
                      {p.name}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
          ) : (
            <input type="hidden" name="pipeline_id" value={pipeline} />
          )}
          <FormField id="deal-stage" label="Stage" error={errorFor(errors, "stage")}>
            {(control) => (
              <NativeSelect {...control} name="stage" value={stage} onChange={(e) => setStage(e.target.value)}>
                {stages.map((s) => (
                  <NativeSelectOption key={s.key} value={s.key}>
                    {s.label}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
            )}
          </FormField>
        </div>
        <FieldSet className="gap-3">
          <FieldLegend variant="label">Value</FieldLegend>
          <div className="flex flex-wrap gap-2 sm:max-w-md">
            <label htmlFor="deal-amount" className="sr-only">
              Amount
            </label>
            <Input
              id="deal-amount"
              name="amount"
              inputMode="decimal"
              autoComplete="off"
              placeholder="12,500.00"
              defaultValue={deal?.value ? amountInput(deal.value) : ""}
              aria-invalid={valueError ? true : undefined}
              aria-describedby={valueError ? "deal-value-error" : "deal-value-description"}
              className="min-w-0 flex-1 basis-40 tabular-nums"
            />
            <label htmlFor="deal-currency" className="sr-only">
              Currency
            </label>
            <NativeSelect
              id="deal-currency"
              name="currency"
              defaultValue={deal?.value?.currency ?? currency}
              className="w-28"
            >
              {currencies.map((c) => (
                <NativeSelectOption key={c.code} value={c.code}>
                  {c.code}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </div>
          <p id="deal-value-description" className="text-sm text-muted-foreground">
            Optional: what it&apos;s worth if it&apos;s won.
          </p>
          <FieldError id="deal-value-error">{valueError}</FieldError>
        </FieldSet>
        <FormField
          id="deal-close"
          label="Expected close"
          description="Optional: the day you expect it to be won or lost."
          error={errorFor(errors, "expected_close_on")}
        >
          {(control) => (
            <Input
              {...control}
              type="date"
              name="expected_close_on"
              defaultValue={deal?.expected_close_on ?? ""}
              className="sm:max-w-48"
            />
          )}
        </FormField>
        <FormField
          id="deal-customer"
          label="Customer"
          description="Optional: who it's for, from your customers."
          error={errorFor(errors, "customer_id")}
        >
          {(control) => (
            <RecordPicker
              control={control}
              name="customer_id"
              find={findCustomer}
              initial={customer}
              placeholder="Find a customer"
              empty="No customer by that name. Make one from Customers first."
            />
          )}
        </FormField>
        <FormField
          id="deal-contacts"
          label="Contacts"
          description={`Optional: the people you're dealing with, up to ${MAX_CONTACTS}.`}
          error={errorFor(errors, "contact_ids")}
        >
          {(control) => (
            <RecordsPicker
              control={control}
              name="contact_ids"
              find={findContact}
              initial={contacts}
              placeholder="Find a person"
              empty="No person by that name. Add them as a contact first."
              max={MAX_CONTACTS}
            />
          )}
        </FormField>
        <FormField
          id="deal-owner"
          label="Owner"
          description="The member working the deal."
          error={errorFor(errors, "owner_id")}
        >
          {(control) => (
            <OwnerSelect control={control} owners={owners} value={deal ? deal.owner_id : (defaultOwner ?? null)} />
          )}
        </FormField>
        <FormField
          id="deal-description"
          label="Notes"
          description="Optional: what's been agreed, what's next."
          error={errorFor(errors, "description")}
        >
          {(control) => (
            <Textarea
              {...control}
              name="description"
              maxLength={10000}
              rows={4}
              defaultValue={deal?.description ?? ""}
              className="sm:max-w-xl"
            />
          )}
        </FormField>
      </FieldGroup>
      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Link
          href={deal ? `/${slug}/sales/deals/${deal.id}` : `/${slug}/sales`}
          className={buttonVariants({ variant: "outline" })}
        >
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {deal ? "Save" : "Add deal"}
        </Button>
      </div>
    </form>
  );
}
