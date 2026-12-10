"use client";

import Link from "next/link";
import { type FormEvent, useCallback, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { FieldGroup } from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { NativeSelect, NativeSelectOption } from "@harbinger/ui/components/ui/native-select";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import type { Customer } from "@/lib/customers";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { type Owner, OwnerSelect } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { RecordPicker } from "@/app/[workspace]/(workspace)/_crm/record-picker";
import type { Choice } from "@/app/[workspace]/(workspace)/_crm/choices";
import { findContacts } from "@/app/[workspace]/(workspace)/_crm/search-actions";
import { createCustomer, updateCustomer } from "./actions";

const FIELDS = ["contact_id", "name", "currency", "owner_id"];

// A customer's form, to make one or change one. Making one, it's held by a contact chosen from the workspace's,
// searched by name, which names it until someone gives it another name; once made, who holds it stays. Then what it's
// billed in, and who owns it. A new customer is made with an Idempotency-Key, so a retry never makes two. Saved, it's
// on to the customer's page.
export function CustomerForm({
  slug,
  workspaceId,
  customer,
  holder,
  currencies,
  owners,
  defaultOwner,
}: {
  slug: string;
  workspaceId: string;
  /** the customer being changed; none to make one */
  customer?: Customer;
  /** who holds it: the contact a new one starts with, or the one an existing one has */
  holder?: Choice;
  currencies: readonly { code: string; name: string }[];
  owners: readonly Owner[];
  defaultOwner?: string;
}) {
  const [stamp] = useIdempotencyKey();
  const [name, setName] = useState(customer?.name ?? holder?.name ?? "");
  // Whether the name is still the holder's, so choosing another holder renames it; typing one makes it the person's.
  const [named, setNamed] = useState(Boolean(customer));
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed);
  const errors = failed?.errors;
  const find = useCallback((q: string) => findContacts(workspaceId, q), [workspaceId]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    stamp(data);
    setPending(true);
    let res: ActionResult;
    if (customer) {
      res = await updateCustomer(slug, workspaceId, customer.id, data);
    } else {
      res = await createCustomer(slug, workspaceId, data);
    }
    // On success the action goes on to the customer's page; only what went wrong comes back.
    setPending(false);
    setResult(res);
  }

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title={customer ? "The customer wasn't saved" : "The customer wasn't added"}
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        {!customer && (
          <FormField
            id="customer-contact"
            label="Held by"
            description="The person or organization the account belongs to, from your contacts."
            error={errorFor(errors, "contact_id")}
          >
            {(control) => (
              <RecordPicker
                control={control}
                name="contact_id"
                find={find}
                initial={holder}
                placeholder="Find a contact"
                empty="No contact by that name. Add them as a contact first."
                onChange={(choice) => {
                  if (!named) setName(choice?.name ?? "");
                }}
              />
            )}
          </FormField>
        )}
        <FormField
          id="customer-name"
          label="Name"
          description={customer ? undefined : "The holder's name unless you give it another, such as a branch's."}
          error={errorFor(errors, "name")}
        >
          {(control) => (
            <Input
              {...control}
              name="name"
              required={Boolean(customer)}
              maxLength={200}
              autoComplete="off"
              value={name}
              onChange={(e) => {
                setName(e.target.value);
                setNamed(true);
              }}
              className="sm:max-w-md"
            />
          )}
        </FormField>
        <FormField
          id="customer-currency"
          label="Currency"
          description="Optional: what it's billed in."
          error={errorFor(errors, "currency")}
        >
          {(control) => (
            <NativeSelect {...control} name="currency" defaultValue={customer?.currency ?? ""} className="sm:max-w-md">
              <NativeSelectOption value="">Not set</NativeSelectOption>
              {currencies.map((c) => (
                <NativeSelectOption key={c.code} value={c.code}>
                  {c.code} · {c.name}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          )}
        </FormField>
        <FormField
          id="customer-owner"
          label="Owner"
          description="The member who looks after this customer."
          error={errorFor(errors, "owner_id")}
        >
          {(control) => (
            <OwnerSelect
              control={control}
              owners={owners}
              value={customer ? customer.owner_id : (defaultOwner ?? null)}
            />
          )}
        </FormField>
      </FieldGroup>
      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Link
          href={customer ? `/${slug}/customers/${customer.id}` : `/${slug}/customers`}
          className={buttonVariants({ variant: "outline" })}
        >
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {customer ? "Save" : "Add customer"}
        </Button>
      </div>
    </form>
  );
}
