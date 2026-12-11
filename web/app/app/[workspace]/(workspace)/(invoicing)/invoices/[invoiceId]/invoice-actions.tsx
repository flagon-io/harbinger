"use client";

import { BanknoteIcon, CreditCardIcon, ReceiptIcon } from "lucide-react";
import { type FormEvent, type ReactNode, useRef, useState } from "react";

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
import { FieldError, FieldLegend, FieldSet } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { Label } from "@harbinger/ui/components/ui/label";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { errorFor, formMessage } from "@/lib/forms";
import {
  type CreditChoice,
  creditBody,
  type InvoiceActions,
  minorInput,
  PAYMENT_METHODS,
  parseMinor,
  paymentMethodLabel,
  type PaymentMethodKind,
} from "@/lib/invoicing";
import { formatAmount } from "@/lib/money";

import { changeInvoiceStatus, chargeInvoice, creditInvoice, recordPayment } from "../actions";

// What an invoice's page does to it, by where it stands (lib/invoicing's invoiceActions): issuing a draft, recording
// a payment received another way, charging the customer's method on file, crediting lines, voiding one nothing's been
// paid on, and writing one off. What can't be undone is asked first. Each press is one write: a dialog keeps one key
// for as long as it's open, so a retry is the same payment, charge or credit note.

/** What the actions need of the invoice. */
export type InvoiceFacts = {
  id: string;
  version: number;
  number: string;
  currency: string;
  balance: number;
  lines: { id: string; description: string; creditable: number }[];
};

/** A method on file the charge can be made to. */
export type MethodChoice = { id: string; label: string; is_default: boolean };

export function InvoiceActionsBar({
  workspaceId,
  invoice,
  can,
  methods,
  today,
}: {
  workspaceId: string;
  invoice: InvoiceFacts;
  can: InvoiceActions;
  methods: MethodChoice[];
  today: string;
}) {
  const done = (title: string) => toast.add({ title, type: "success" });
  const status = (to: "open" | "void" | "uncollectible") => async () => {
    const res = await changeInvoiceStatus(workspaceId, invoice.id, invoice.version, to, crypto.randomUUID());
    return res.ok ? undefined : res;
  };
  const name = invoice.number || "this draft";
  return (
    <>
      {can.issue && (
        <ConfirmButton
          label="Issue"
          variant="default"
          destructive={false}
          title={`Issue ${name}?`}
          description="It's numbered, its tax is worked out and fixed, and it's due on the workspace's terms. If its customer has autopay, their default payment method is charged."
          confirm="Issue invoice"
          action={status("open")}
          onConfirmed={() => done("The invoice is issued")}
        />
      )}
      {can.recordPayment && <RecordPayment workspaceId={workspaceId} invoice={invoice} today={today} />}
      {can.charge && methods.length > 0 && (
        <ChargeOnFile workspaceId={workspaceId} invoice={invoice} methods={methods} />
      )}
      {can.credit && <CreditDialog workspaceId={workspaceId} invoice={invoice} />}
      {can.void && (
        <ConfirmButton
          label="Void"
          title={`Void ${name}?`}
          description="It's cancelled: nothing is owed on it any more, and its number stays used. This can't be undone."
          confirm="Void invoice"
          action={status("void")}
          onConfirmed={() => done("The invoice is void")}
        />
      )}
      {can.writeOff && (
        <ConfirmButton
          label="Write off"
          title={`Write off ${name}?`}
          description="Its balance is counted as uncollectible: it no longer shows as owed. This can't be undone."
          confirm="Write off"
          action={status("uncollectible")}
          onConfirmed={() => done("The invoice is written off")}
        />
      )}
    </>
  );
}

/** A dialog with a form, opened by a button: one key for as long as it's open, its result shown in it. */
function ActionDialog({
  label,
  icon,
  title,
  description,
  submit,
  submitLabel,
  failedTitle,
  fields,
  onOpen,
  children,
}: {
  label: string;
  icon: ReactNode;
  title: string;
  description: string;
  /** what the form does with its data and the dialog's key: what went wrong, or nothing once done */
  submit: (data: FormData, key: string) => Promise<ActionResult>;
  submitLabel: string;
  failedTitle: string;
  fields: readonly string[];
  /** what to set up each time it opens */
  onOpen?: () => void;
  children: (errors: Record<string, string> | undefined) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const opener = useRef<HTMLButtonElement>(null);
  const form = useRef<HTMLFormElement>(null);
  const key = useRef("");
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);

  async function onSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPending(true);
    const res = await submit(new FormData(event.currentTarget), key.current);
    setPending(false);
    setResult(res);
    if (res.ok) setOpen(false);
  }

  return (
    <>
      <Button
        ref={opener}
        variant="outline"
        size="sm"
        onClick={() => {
          key.current = crypto.randomUUID();
          setResult(undefined);
          onOpen?.();
          setOpen(true);
        }}
      >
        {icon}
        {label}
      </Button>
      <Dialog open={open} onOpenChange={(next) => !pending && setOpen(next)}>
        <DialogContent className="max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-lg" finalFocus={opener}>
          <form ref={form} onSubmit={onSubmit} className="flex flex-col gap-4" noValidate>
            <DialogHeader>
              <DialogTitle>{title}</DialogTitle>
              <DialogDescription>{description}</DialogDescription>
            </DialogHeader>
            <FailedAlert
              title={failedTitle}
              message={failed && formMessage(failed, fields)}
              requestId={failed?.requestId}
            />
            {children(failed?.errors)}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={() => setOpen(false)} disabled={pending}>
                Cancel
              </Button>
              <Button type="submit" disabled={pending}>
                {pending && <Spinner aria-hidden />}
                {submitLabel}
              </Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}

// A payment received another way: how much (its balance, unless less was paid), how, a check's number or a transfer's
// reference, and when it came in.
function RecordPayment({ workspaceId, invoice, today }: { workspaceId: string; invoice: InvoiceFacts; today: string }) {
  return (
    <ActionDialog
      label="Record payment"
      icon={<BanknoteIcon aria-hidden data-icon="inline-start" />}
      title="Record a payment"
      description={`A payment received another way: cash, a check, a transfer. At most its balance, ${formatAmount({ amount: invoice.balance, currency: invoice.currency })}.`}
      submitLabel="Record payment"
      failedTitle="The payment wasn't recorded"
      fields={["amount", "method", "reference", "received_on"]}
      submit={async (data, key) => {
        const amount = parseMinor(String(data.get("amount") ?? ""), invoice.currency);
        if (!amount.ok) return { ok: false, message: amount.message, errors: { amount: amount.message } };
        if (amount.value <= 0)
          return { ok: false, message: "More than nothing.", errors: { amount: "More than nothing." } };
        const reference = String(data.get("reference") ?? "").trim();
        const received = String(data.get("received_on") ?? "");
        const res = await recordPayment(
          workspaceId,
          invoice.id,
          {
            amount: amount.value,
            method: String(data.get("method")) as PaymentMethodKind,
            ...(reference ? { reference } : {}),
            ...(received ? { received_on: received } : {}),
          },
          key,
        );
        if (res.ok) toast.add({ title: "The payment is recorded", type: "success" });
        return res;
      }}
    >
      {(errors) => (
        <>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField id="payment-amount" label={`Amount (${invoice.currency})`} error={errorFor(errors, "amount")}>
              {(control) => (
                <Input
                  {...control}
                  name="amount"
                  inputMode="decimal"
                  required
                  autoComplete="off"
                  defaultValue={minorInput(invoice.balance, invoice.currency)}
                  // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog just opened: focus goes to its first field
                  autoFocus
                />
              )}
            </FormField>
            <FormField id="payment-method" label="Paid by" error={errorFor(errors, "method")}>
              {(control) => (
                <NativeSelect {...control} name="method" defaultValue="check">
                  {PAYMENT_METHODS.map((m) => (
                    <NativeSelectOption key={m} value={m}>
                      {paymentMethodLabel(m)}
                    </NativeSelectOption>
                  ))}
                </NativeSelect>
              )}
            </FormField>
          </div>
          <FormField
            id="payment-reference"
            label="Reference"
            description="Optional: a check's number, a transfer's reference."
            error={errorFor(errors, "reference")}
          >
            {(control) => <Input {...control} name="reference" maxLength={200} autoComplete="off" />}
          </FormField>
          <FormField id="payment-received" label="Received" error={errorFor(errors, "received_on")}>
            {(control) => (
              <Input {...control} name="received_on" type="date" defaultValue={today} className="sm:max-w-48" />
            )}
          </FormField>
        </>
      )}
    </ActionDialog>
  );
}

// Charging the balance to a method on file, the default first: through the workspace's payment provider. A card's
// answer comes back at once; a bank debit takes days, and is applied once it settles.
function ChargeOnFile({
  workspaceId,
  invoice,
  methods,
}: {
  workspaceId: string;
  invoice: InvoiceFacts;
  methods: MethodChoice[];
}) {
  const first = methods.find((m) => m.is_default) ?? methods[0];
  return (
    <ActionDialog
      label="Charge card on file"
      icon={<CreditCardIcon aria-hidden data-icon="inline-start" />}
      title="Charge a payment method on file"
      description={`Charges its balance, ${formatAmount({ amount: invoice.balance, currency: invoice.currency })}, through the workspace's payment provider. The customer should expect it.`}
      submitLabel="Charge"
      failedTitle="Nothing was charged"
      fields={["payment_method_id"]}
      submit={async (data, key) => {
        const res = await chargeInvoice(workspaceId, invoice.id, String(data.get("payment_method_id") ?? ""), key);
        if (res.ok) toast.add({ title: "The charge was sent: its outcome is under Charges", type: "success" });
        return res;
      }}
    >
      {(errors) => (
        <FormField id="charge-method" label="Payment method" error={errorFor(errors, "payment_method_id")}>
          {(control) => (
            <NativeSelect {...control} name="payment_method_id" defaultValue={first.id}>
              {methods.map((m) => (
                <NativeSelectOption key={m.id} value={m.id}>
                  {m.label}
                  {m.is_default ? " (default)" : ""}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
      )}
    </ActionDialog>
  );
}

// Crediting an issued invoice: each line chosen, all of what's left of it or part, with its tax at the invoice's own
// rate, and why. Never more than its balance; the API says so when the lines chosen add up to more.
function CreditDialog({ workspaceId, invoice }: { workspaceId: string; invoice: InvoiceFacts }) {
  const lines = invoice.lines.filter((l) => l.creditable > 0);
  const [choices, setChoices] = useState<CreditChoice[]>([]);
  const reset = () =>
    setChoices(
      lines.map((l) => ({
        invoice_line_id: l.id,
        chosen: false,
        amount: minorInput(l.creditable, invoice.currency),
        max: l.creditable,
      })),
    );
  const set = (id: string, change: Partial<CreditChoice>) =>
    setChoices((all) => all.map((c) => (c.invoice_line_id === id ? { ...c, ...change } : c)));
  if (lines.length === 0) return null;
  return (
    <ActionDialog
      label="Credit"
      icon={<ReceiptIcon aria-hidden data-icon="inline-start" />}
      title="Credit this invoice"
      description="A credit note takes the lines chosen off it, with their tax at its own rates. Each is numbered in its own series."
      submitLabel="Make credit note"
      failedTitle="No credit note was made"
      fields={["lines", "reason", ...lines.map((l) => l.id)]}
      onOpen={reset}
      submit={async (data, key) => {
        const built = creditBody(choices, invoice.currency);
        if (!built.ok) return { ok: false, message: "Check the lines chosen.", errors: built.errors };
        const reason = String(data.get("reason") ?? "").trim();
        const res = await creditInvoice(
          workspaceId,
          invoice.id,
          { lines: built.lines, ...(reason ? { reason } : {}) },
          key,
        );
        if (res.ok) toast.add({ title: "The credit note is made", type: "success" });
        return res;
      }}
    >
      {(errors) => (
        <>
          <FieldSet className="gap-3">
            <FieldLegend variant="label">Lines to credit</FieldLegend>
            <ul className="flex flex-col gap-3">
              {lines.map((l) => {
                const choice = choices.find((c) => c.invoice_line_id === l.id);
                const id = `credit-${l.id}`;
                return (
                  <li key={l.id} className="flex flex-col gap-2 rounded-lg border p-3">
                    <div className="flex items-center gap-2">
                      <Checkbox
                        id={id}
                        checked={choice?.chosen ?? false}
                        onCheckedChange={(on) => set(l.id, { chosen: on })}
                      />
                      <Label htmlFor={id} className="font-normal wrap-break-word">
                        {l.description}
                      </Label>
                    </div>
                    {choice?.chosen && (
                      <FormField
                        id={`${id}-amount`}
                        label={`Amount (${invoice.currency})`}
                        description={`Up to ${formatAmount({ amount: l.creditable, currency: invoice.currency })}, before tax.`}
                        error={errorFor(errors, l.id)}
                      >
                        {(control) => (
                          <Input
                            {...control}
                            inputMode="decimal"
                            autoComplete="off"
                            value={choice.amount}
                            onChange={(e) => set(l.id, { amount: e.target.value })}
                            className="sm:max-w-40"
                          />
                        )}
                      </FormField>
                    )}
                  </li>
                );
              })}
            </ul>
            <FieldError>{errors?.lines}</FieldError>
          </FieldSet>
          <FormField
            id="credit-reason"
            label="Reason"
            description="Optional: why it's credited."
            error={errorFor(errors, "reason")}
          >
            {(control) => <Input {...control} name="reason" maxLength={500} autoComplete="off" />}
          </FormField>
        </>
      )}
    </ActionDialog>
  );
}
