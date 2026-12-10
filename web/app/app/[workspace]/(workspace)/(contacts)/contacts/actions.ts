"use server";

import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { type Contact, channelRows, isKind, normalizePhone, normalizeWebsite } from "@/lib/contacts";
import type { Customer } from "@/lib/customers";
import { IDEMPOTENCY_FIELD } from "@/lib/forms";

import { recordPath, writeKey } from "@/app/[workspace]/(workspace)/_crm/data";

// A workspace's contacts' changes: making one, changing it, deleting it, and making one a customer. Every member may;
// the page is drawn again from the API once something changes.

/**
 * What a contact's form sends: its name and how to reach it, a person's title and organization or an organization's
 * site, and its owner. A change sends every field the form shows, a cleared one as null, so what's on the form is
 * what's kept. A phone the browser let through but the API wouldn't take is sent as typed, for the API to name.
 */
function contactBody(form: FormData, kind: string) {
  const text = (name: string) => String(form.get(name) ?? "").trim();
  const emails = channelRows(form.getAll("email"), form.getAll("email_label")).map((r) => ({
    address: r.value,
    label: r.label,
  }));
  const phones = channelRows(form.getAll("phone"), form.getAll("phone_label")).map((r) => {
    const n = normalizePhone(r.value);
    return { number: n.ok ? n.value : r.value, label: r.label };
  });
  return {
    name: text("name"),
    ...(kind === "person"
      ? { title: text("title") || null, organization_id: text("organization_id") || null }
      : { website: normalizeWebsite(text("website")) || null }),
    emails,
    phones,
    owner_id: text("owner_id") || null,
  };
}

/** Makes a contact, with the browser's Idempotency-Key, so a retry is the same contact, then goes to its page. */
export async function createContact(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const kind = String(form.get("kind") ?? "");
  const res = await api<Contact>(
    "POST",
    recordPath(workspaceId, "contacts"),
    { kind: isKind(kind) ? kind : kind || "person", ...contactBody(form, kind) },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/contacts/${res.data.id}`);
}

/** Changes a contact (never its kind), then goes back to its page. */
export async function updateContact(
  slug: string,
  workspaceId: string,
  contact: Pick<Contact, "id" | "kind">,
  form: FormData,
): Promise<ActionResult> {
  const res = await api<Contact>(
    "PATCH",
    recordPath(workspaceId, "contacts", contact.id),
    contactBody(form, contact.kind),
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/contacts/${contact.id}`);
}

/** Deletes a contact; back to the list. */
export async function deleteContact(slug: string, workspaceId: string, contactId: string): Promise<ActionResult> {
  const res = await api("DELETE", recordPath(workspaceId, "contacts", contactId), undefined, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/contacts`);
}

/**
 * Makes a customer held by this contact, named as it is, then goes to the customer's page. The Idempotency-Key is the
 * browser's, as for any create.
 */
export async function makeCustomer(
  slug: string,
  workspaceId: string,
  contactId: string,
  key: string,
): Promise<ActionResult> {
  const res = await api<Customer>(
    "POST",
    recordPath(workspaceId, "customers"),
    { contact_id: contactId },
    writeKey(key),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/customers/${res.data.id}`);
}
