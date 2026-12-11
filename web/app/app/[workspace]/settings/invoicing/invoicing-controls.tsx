"use client";

import { PlusIcon } from "lucide-react";
import { type FormEvent, useRef, useState } from "react";

import { ConfirmButton } from "@harbinger/ui/components/confirm-button";
import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button } from "@harbinger/ui/components/ui/button";
import { Checkbox } from "@harbinger/ui/components/ui/checkbox";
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
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { COUNTRIES } from "@/lib/customers";
import { errorFor, formMessage } from "@/lib/forms";
import {
  type InvoicingSettings,
  lateFeeAmountInput,
  type LateFeeKind,
  settingsPatch,
  taxRateBody,
} from "@/lib/invoicing";

import { addTaxRate, removeTaxRate, saveSettings } from "./actions";

// The Invoicing settings' forms, for its owners and admins: the terms, saved whole against the version shown, and the
// tax rates, each added in its own dialog and removed, asked first.

const TERMS_FIELDS = [
  "number_prefix",
  "net_days",
  "autopay_retry_days",
  "late_fee",
  "late_fee.kind",
  "late_fee.amount",
  "late_fee.percent",
  "late_fee.after_days",
  "bill_agreements",
];

/** The workspace's terms: numbering, net days, autopay's retries, the late fee and billing agreements by themselves. */
export function TermsForm({
  workspaceId,
  settings,
  manage,
}: {
  workspaceId: string;
  settings: InvoicingSettings;
  manage: boolean;
}) {
  const [kind, setKind] = useState<LateFeeKind>(settings.late_fee.kind);
  const [billAgreements, setBillAgreements] = useState(settings.bill_agreements);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const text = (name: string) => String(data.get(name) ?? "");
    const built = settingsPatch({
      number_prefix: text("number_prefix"),
      net_days: text("net_days"),
      autopay_retry_days: text("autopay_retry_days"),
      late_fee_kind: kind,
      late_fee_amount: text("late_fee_amount"),
      late_fee_percent: text("late_fee_percent"),
      late_fee_after_days: text("late_fee_after_days"),
      bill_agreements: billAgreements,
    });
    if (!built.ok) {
      setResult({ ok: false, message: "Check the terms.", errors: built.errors });
      return;
    }
    setPending(true);
    const res = await saveSettings(workspaceId, settings.version, built.patch, crypto.randomUUID());
    setPending(false);
    setResult(res);
    if (res.ok) toast.add({ title: "The terms are saved", type: "success" });
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6 sm:max-w-xl" noValidate>
      <FailedAlert
        title="The terms weren't saved"
        message={failed && formMessage(failed, TERMS_FIELDS)}
        requestId={failed?.requestId}
      />
      <fieldset disabled={!manage || pending} className="flex flex-col gap-6">
        <div className="grid gap-4 sm:grid-cols-2">
          <FormField
            id="terms-prefix"
            label="Number prefix"
            description="What invoice numbers begin with, before their count: INV-0042."
            error={errorFor(errors, "number_prefix")}
          >
            {(control) => (
              <Input
                {...control}
                name="number_prefix"
                maxLength={12}
                autoComplete="off"
                defaultValue={settings.number_prefix}
              />
            )}
          </FormField>
          <FormField
            id="terms-net-days"
            label="Due after (days)"
            description="Days from issue until an invoice is due, unless it says otherwise."
            error={errorFor(errors, "net_days")}
          >
            {(control) => (
              <Input
                {...control}
                name="net_days"
                inputMode="numeric"
                autoComplete="off"
                defaultValue={String(settings.net_days)}
              />
            )}
          </FormField>
        </div>
        <FormField
          id="terms-retry"
          label="Autopay retries (days)"
          description="After a soft decline, the days autopay waits before each next try, such as 3, 7, 14. A hard decline is never retried."
          error={errorFor(errors, "autopay_retry_days")}
        >
          {(control) => (
            <Input
              {...control}
              name="autopay_retry_days"
              autoComplete="off"
              defaultValue={settings.autopay_retry_days.join(", ")}
            />
          )}
        </FormField>
        <FieldSet className="gap-4">
          <FieldLegend variant="label">Late fee</FieldLegend>
          <FormField id="terms-fee-kind" label="Kind" error={errorFor(errors, "late_fee.kind")}>
            {(control) => (
              <NativeSelect
                {...control}
                value={kind}
                onChange={(e) => setKind(e.target.value as LateFeeKind)}
                className="sm:max-w-64"
              >
                <NativeSelectOption value="none">None</NativeSelectOption>
                <NativeSelectOption value="flat">A flat amount</NativeSelectOption>
                <NativeSelectOption value="percent">A percent of the balance</NativeSelectOption>
              </NativeSelect>
            )}
          </FormField>
          {kind !== "none" && (
            <div className="grid gap-4 sm:grid-cols-2">
              {kind === "flat" ? (
                <FormField
                  id="terms-fee-amount"
                  label="Amount"
                  description="In each late invoice's own currency, such as 25.00."
                  error={errorFor(errors, "late_fee.amount")}
                >
                  {(control) => (
                    <Input
                      {...control}
                      name="late_fee_amount"
                      inputMode="decimal"
                      autoComplete="off"
                      defaultValue={lateFeeAmountInput(settings.late_fee)}
                    />
                  )}
                </FormField>
              ) : (
                <FormField
                  id="terms-fee-percent"
                  label="Percent"
                  description="Of the balance, such as 1.5."
                  error={errorFor(errors, "late_fee.percent")}
                >
                  {(control) => (
                    <Input
                      {...control}
                      name="late_fee_percent"
                      inputMode="decimal"
                      autoComplete="off"
                      defaultValue={settings.late_fee.kind === "percent" ? settings.late_fee.percent : ""}
                    />
                  )}
                </FormField>
              )}
              <FormField
                id="terms-fee-after"
                label="After (days past due)"
                error={errorFor(errors, "late_fee.after_days")}
              >
                {(control) => (
                  <Input
                    {...control}
                    name="late_fee_after_days"
                    inputMode="numeric"
                    autoComplete="off"
                    defaultValue={String(settings.late_fee.after_days || 30)}
                  />
                )}
              </FormField>
            </div>
          )}
        </FieldSet>
        <div className="flex items-start gap-3">
          <Checkbox
            id="terms-bill-agreements"
            checked={billAgreements}
            onCheckedChange={(on) => setBillAgreements(on)}
            disabled={!manage || pending}
            aria-describedby="terms-bill-agreements-hint"
            className="mt-0.5"
          />
          <div className="flex flex-col gap-0.5">
            <Label htmlFor="terms-bill-agreements" className="font-normal">
              Bill agreements by themselves
            </Label>
            <p id="terms-bill-agreements-hint" className="text-sm text-muted-foreground">
              Each day, an invoice is issued for each agreement&apos;s period starting that day, and for each visit
              completed on an agreement priced by the visit.
            </p>
          </div>
        </div>
      </fieldset>
      {manage && (
        <div className="flex justify-end border-t pt-4">
          <Button type="submit" disabled={pending}>
            {pending && <Spinner aria-hidden />}
            Save terms
          </Button>
        </div>
      )}
    </form>
  );
}

const RATE_FIELDS = ["country", "region", "tax_code", "percent", "label"];

/** Adding a tax rate, in its own dialog. */
export function AddTaxRate({ workspaceId }: { workspaceId: string }) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const key = useRef("");
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const text = (name: string) => String(data.get(name) ?? "");
    const built = taxRateBody({
      country: text("country"),
      region: text("region"),
      tax_code: text("tax_code"),
      percent: text("percent"),
      label: text("label"),
    });
    if (!built.ok) {
      setResult({ ok: false, message: "Check the rate.", errors: built.errors });
      return;
    }
    setPending(true);
    const res = await addTaxRate(workspaceId, built.body, key.current);
    setPending(false);
    setResult(res);
    if (res.ok) {
      setOpen(false);
      toast.add({ title: "The tax rate is added", type: "success" });
    }
  }

  return (
    <>
      <Button
        ref={opener}
        size="sm"
        onClick={() => {
          key.current = crypto.randomUUID();
          setResult(undefined);
          setOpen(true);
        }}
      >
        <PlusIcon aria-hidden data-icon="inline-start" />
        Add a tax rate
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={submit} className="flex flex-col gap-4" noValidate>
            <DialogHeader>
              <DialogTitle>Add a tax rate</DialogTitle>
              <DialogDescription>
                The rate charged where the work is done: a country, or a region of it, and a tax code if it applies to
                one kind of item only. A rate of 0 says the place charges none.
              </DialogDescription>
            </DialogHeader>
            <FailedAlert
              title="The tax rate wasn't added"
              message={failed && formMessage(failed, RATE_FIELDS)}
              requestId={failed?.requestId}
            />
            <div className="grid gap-4 sm:grid-cols-2">
              <FormField id="rate-country" label="Country" error={errorFor(errors, "country")}>
                {(control) => (
                  <NativeSelect {...control} name="country" defaultValue="US">
                    {COUNTRIES.map((c) => (
                      <NativeSelectOption key={c.code} value={c.code}>
                        {c.name}
                      </NativeSelectOption>
                    ))}
                  </NativeSelect>
                )}
              </FormField>
              <FormField
                id="rate-region"
                label="Region"
                description="Optional: a state's or province's code, such as CA."
                error={errorFor(errors, "region")}
              >
                {(control) => <Input {...control} name="region" maxLength={8} autoComplete="off" />}
              </FormField>
              <FormField
                id="rate-percent"
                label="Rate (%)"
                description="Such as 8.25, or 0."
                error={errorFor(errors, "percent")}
              >
                {(control) => <Input {...control} name="percent" inputMode="decimal" autoComplete="off" required />}
              </FormField>
              <FormField
                id="rate-tax-code"
                label="Tax code"
                description="Optional: for one kind of item only."
                error={errorFor(errors, "tax_code")}
              >
                {(control) => <Input {...control} name="tax_code" maxLength={64} autoComplete="off" />}
              </FormField>
            </div>
            <FormField
              id="rate-label"
              label="Label"
              description="Optional: what invoices call it, such as State sales tax."
              error={errorFor(errors, "label")}
            >
              {(control) => <Input {...control} name="label" maxLength={100} autoComplete="off" />}
            </FormField>
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                Add rate
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

/** Removing a tax rate, asked first: issued invoices keep theirs. */
export function RemoveTaxRate({ workspaceId, rateId, name }: { workspaceId: string; rateId: string; name: string }) {
  return (
    <ConfirmButton
      label="Remove"
      ariaLabel={`Remove ${name}`}
      title={`Remove ${name}?`}
      description="Invoices issued from now on don't use it. Those already issued keep the rate they were issued with."
      confirm="Remove"
      action={async () => {
        const res = await removeTaxRate(workspaceId, rateId);
        return res.ok ? undefined : res;
      }}
      onConfirmed={() => {
        document.getElementById("invoicing-tax-rates")?.focus();
        toast.add({ title: "The tax rate is removed", type: "success" });
      }}
    />
  );
}
