"use client";

import Link from "next/link";
import { type FormEvent, useCallback, useRef, useState } from "react";

import { FormField, useFocusFirstInvalid } from "@harbinger/ui/components/form-field";
import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
  FieldLegend,
  FieldSet,
} from "@harbinger/ui/components/ui/field";
import { Input } from "@harbinger/ui/components/ui/input";
import { RadioGroup, RadioGroupItem } from "@harbinger/ui/components/ui/radio-group";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";
import { type Contact, type ContactKind, normalizePhone } from "@/lib/contacts";
import { errorFor, formMessage } from "@/lib/forms";
import { useIdempotencyKey } from "@/lib/use-idempotency-key";

import { type Owner, OwnerSelect } from "@/app/[workspace]/(workspace)/_crm/owner-select";
import { RecordPicker } from "@/app/[workspace]/(workspace)/_crm/record-picker";
import type { Choice } from "@/app/[workspace]/(workspace)/_crm/choices";
import { findContacts } from "@/app/[workspace]/(workspace)/_crm/search-actions";
import { createContact, updateContact } from "./actions";
import { ChannelList } from "./channel-list";

const EMAIL_LABELS = [
  { value: "work", label: "Work" },
  { value: "personal", label: "Personal" },
  { value: "other", label: "Other" },
];

const PHONE_LABELS = [
  { value: "mobile", label: "Mobile" },
  { value: "work", label: "Work" },
  { value: "home", label: "Home" },
  { value: "other", label: "Other" },
];

const FIELDS = ["kind", "name", "title", "organization_id", "website", "emails", "phones", "owner_id"];

// A contact's form, to make one or change one: a person or an organization (chosen as it's made, and kept), its name,
// a person's title and organization or an organization's site, how to reach it, and who owns it. Phones are checked as
// they're sent, so a number without its country code is caught before the API is asked; what the API refuses is shown
// on its field. A new contact is made with an Idempotency-Key, so a retry never makes two. Saved, it's on to the
// contact's page.
export function ContactForm({
  slug,
  workspaceId,
  contact,
  organization,
  owners,
  defaultOwner,
}: {
  slug: string;
  workspaceId: string;
  /** the contact being changed; none to make one */
  contact?: Contact;
  /** a person's organization, as the picker starts with it */
  organization?: Choice;
  owners: readonly Owner[];
  /** who owns a new contact unless the form says otherwise: whoever's making it */
  defaultOwner?: string;
}) {
  const [stamp] = useIdempotencyKey();
  const [kind, setKind] = useState<ContactKind>(contact?.kind ?? "person");
  const [pending, setPending] = useState(false);
  const [result, setResult] = useState<ActionResult>();
  const [phoneErrors, setPhoneErrors] = useState<Record<number, string>>({});
  const form = useRef<HTMLFormElement>(null);
  const failed = result && !result.ok ? result : undefined;
  useFocusFirstInvalid(form, failed ?? phoneErrors);
  const errors = failed?.errors;
  const findOrganizations = useCallback((q: string) => findContacts(workspaceId, q, "organization"), [workspaceId]);

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    // Every phone in E.164 before it's sent; the rows' indexes are those of the rows sent, empty ones left out.
    const local: Record<number, string> = {};
    let sent = 0;
    for (const value of data.getAll("phone")) {
      if (String(value).trim() === "") continue;
      const n = normalizePhone(String(value));
      if (!n.ok) local[sent] = n.message;
      sent++;
    }
    setPhoneErrors(local);
    if (Object.keys(local).length > 0) {
      setResult(undefined);
      return;
    }
    stamp(data);
    setPending(true);
    let res: ActionResult;
    if (contact) {
      res = await updateContact(slug, workspaceId, contact, data);
    } else {
      res = await createContact(slug, workspaceId, data);
    }
    // On success the action goes on to the contact's page; only what went wrong comes back.
    setPending(false);
    setResult(res);
  }

  // The rows' errors, by the row's place among those with something in them, as the API counts them.
  const rowError = (field: "emails" | "phones", part: string, index: number) =>
    errors?.[`${field}.${index}.${part}`] ?? errors?.[`${field}.${index}`];
  const emailRows = contact ? contact.emails.map((e) => ({ value: e.address, label: e.label })) : [];
  const phoneRows = contact ? contact.phones.map((p) => ({ value: p.number, label: p.label })) : [];

  return (
    <form ref={form} onSubmit={submit} className="flex flex-col gap-6">
      <FailedAlert
        title={contact ? "The contact wasn't saved" : "The contact wasn't added"}
        message={failed && formMessage(failed, FIELDS)}
        requestId={failed?.requestId}
      />
      <FieldGroup>
        {contact ? (
          <input type="hidden" name="kind" value={contact.kind} />
        ) : (
          <FieldSet>
            <FieldLegend variant="label">Who is it?</FieldLegend>
            <RadioGroup name="kind" value={kind} onValueChange={(value) => setKind(value as ContactKind)}>
              <Field orientation="horizontal">
                <RadioGroupItem id="kind-person" value="person" />
                <FieldContent>
                  <FieldLabel htmlFor="kind-person">A person</FieldLabel>
                  <FieldDescription>Someone you talk to, on their own or at an organization.</FieldDescription>
                </FieldContent>
              </Field>
              <Field orientation="horizontal">
                <RadioGroupItem id="kind-organization" value="organization" />
                <FieldContent>
                  <FieldLabel htmlFor="kind-organization">An organization</FieldLabel>
                  <FieldDescription>A company, a household or any group with people in it.</FieldDescription>
                </FieldContent>
              </Field>
            </RadioGroup>
          </FieldSet>
        )}
        <FormField id="contact-name" label="Name" error={errorFor(errors, "name")}>
          {(control) => (
            <Input
              {...control}
              name="name"
              required
              maxLength={200}
              autoComplete="off"
              defaultValue={contact?.name}
              placeholder={kind === "person" ? "Maya Okafor" : "Brightwater Dental"}
              className="sm:max-w-md"
            />
          )}
        </FormField>
        {kind === "person" ? (
          <>
            <FormField id="contact-title" label="Job title" description="Optional." error={errorFor(errors, "title")}>
              {(control) => (
                <Input
                  {...control}
                  name="title"
                  maxLength={200}
                  autoComplete="off"
                  defaultValue={contact?.title ?? ""}
                  className="sm:max-w-md"
                />
              )}
            </FormField>
            <FormField
              id="contact-organization"
              label="Organization"
              description="Optional: where they work, from the workspace's organizations."
              error={errorFor(errors, "organization_id")}
            >
              {(control) => (
                <RecordPicker
                  control={control}
                  name="organization_id"
                  find={findOrganizations}
                  initial={organization}
                  placeholder="Find an organization"
                  empty="No organization by that name. Add it as a contact first."
                />
              )}
            </FormField>
          </>
        ) : (
          <FormField
            id="contact-website"
            label="Website"
            description="Optional: its address, such as example.com."
            error={errorFor(errors, "website")}
          >
            {(control) => (
              <Input
                {...control}
                name="website"
                inputMode="url"
                maxLength={2048}
                autoComplete="off"
                spellCheck={false}
                defaultValue={contact?.website ?? ""}
                className="sm:max-w-md"
              />
            )}
          </FormField>
        )}
        <ChannelList
          name="email"
          legend="Emails"
          description="The first is the one used first."
          type="email"
          noun="email"
          one="an email"
          labels={EMAIL_LABELS}
          initial={emailRows}
          errors={(i) => rowError("emails", "address", i)}
          placeholder="name@example.com"
        />
        <ChannelList
          name="phone"
          legend="Phone numbers"
          description="With the country code, starting with +. The first is the one used first."
          type="tel"
          noun="phone number"
          one="a phone number"
          labels={PHONE_LABELS}
          initial={phoneRows}
          errors={(i) => phoneErrors[i] ?? rowError("phones", "number", i)}
          placeholder="+1 415 555 0123"
        />
        <FormField
          id="contact-owner"
          label="Owner"
          description="The member who looks after this contact."
          error={errorFor(errors, "owner_id")}
        >
          {(control) => (
            <OwnerSelect
              control={control}
              owners={owners}
              value={contact ? contact.owner_id : (defaultOwner ?? null)}
            />
          )}
        </FormField>
      </FieldGroup>
      <div className="flex flex-wrap justify-end gap-2 border-t pt-4">
        <Link
          href={contact ? `/${slug}/contacts/${contact.id}` : `/${slug}/contacts`}
          className={buttonVariants({ variant: "outline" })}
          aria-disabled={pending || undefined}
        >
          Cancel
        </Link>
        <Button type="submit" disabled={pending}>
          {pending && <Spinner aria-hidden />}
          {contact ? "Save" : "Add contact"}
        </Button>
      </div>
    </form>
  );
}
