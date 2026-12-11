"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { type Customer, type CustomerRole, type Place, addressFrom, optional } from "@/lib/customers";
import { IDEMPOTENCY_FIELD } from "@/lib/forms";
import { pinFrom, pointBody } from "@/lib/places";

import { recordPath, writeKey } from "@/app/[workspace]/(workspace)/_crm/data";

// A workspace's customers' changes: making one, changing and deleting it, its places, and the contacts who act for it
// in roles. Every member may; the page is drawn again from the API once something changes.

/**
 * Makes a customer held by the contact the form chose, with the browser's Idempotency-Key, so a retry is the same
 * customer, then goes to its page. Left without a name, it's named as its contact is.
 */
export async function createCustomer(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const name = optional(form.get("name"));
  const currency = optional(form.get("currency"));
  const res = await api<Customer>(
    "POST",
    recordPath(workspaceId, "customers"),
    {
      contact_id: String(form.get("contact_id") ?? ""),
      ...(name ? { name } : {}),
      ...(currency ? { currency } : {}),
      owner_id: optional(form.get("owner_id")),
    },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/customers/${res.data.id}`);
}

/** Changes a customer's name, currency and owner, then goes back to its page. */
export async function updateCustomer(
  slug: string,
  workspaceId: string,
  customerId: string,
  form: FormData,
): Promise<ActionResult> {
  const res = await api<Customer>(
    "PATCH",
    recordPath(workspaceId, "customers", customerId),
    {
      name: String(form.get("name") ?? "").trim(),
      currency: optional(form.get("currency")),
      owner_id: optional(form.get("owner_id")),
    },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/customers/${customerId}`);
}

/** Deletes a customer; back to the list. */
export async function deleteCustomer(slug: string, workspaceId: string, customerId: string): Promise<ActionResult> {
  const res = await api("DELETE", recordPath(workspaceId, "customers", customerId), undefined, writeKey());
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/customers`);
}

/** Adds a place to a customer (with the browser's Idempotency-Key), or changes one it has. */
export async function savePlace(
  workspaceId: string,
  customerId: string,
  placeId: string | undefined,
  form: FormData,
): Promise<ActionResult> {
  const pin = pinFrom(form);
  if (pin === "invalid") {
    return {
      ok: false,
      message: "The entrance pin needs a latitude and a longitude.",
      errors: { point: "Give both: a latitude from -90 to 90, a longitude from -180 to 180." },
    };
  }
  const body = {
    label: String(form.get("label") ?? "").trim(),
    address: addressFrom(form),
    notes: optional(form.get("notes")),
    ...pointBody(pin, form.get("had_pin") === "1"),
  };
  const res = placeId
    ? await api<Place>(
        "PATCH",
        recordPath(workspaceId, "customers", customerId, "places", placeId),
        body,
        writeKey(form.get(IDEMPOTENCY_FIELD)),
      )
    : await api<Place>(
        "POST",
        recordPath(workspaceId, "customers", customerId, "places"),
        body,
        writeKey(form.get(IDEMPOTENCY_FIELD)),
      );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Takes a place off a customer. */
export async function removePlace(workspaceId: string, customerId: string, placeId: string): Promise<ActionResult> {
  const res = await api(
    "DELETE",
    recordPath(workspaceId, "customers", customerId, "places", placeId),
    undefined,
    writeKey(),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Gives a contact a role on a customer, with the browser's Idempotency-Key. */
export async function addRole(workspaceId: string, customerId: string, form: FormData): Promise<ActionResult> {
  const res = await api<CustomerRole>(
    "POST",
    recordPath(workspaceId, "customers", customerId, "roles"),
    { contact_id: String(form.get("contact_id") ?? ""), role: String(form.get("role") ?? "") },
    writeKey(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Takes a contact's role on a customer away. */
export async function removeRole(workspaceId: string, customerId: string, roleId: string): Promise<ActionResult> {
  const res = await api(
    "DELETE",
    recordPath(workspaceId, "customers", customerId, "roles", roleId),
    undefined,
    writeKey(),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
