"use server";

import { refresh } from "next/cache";
import { redirect } from "next/navigation";

import { type ActionResult, failure } from "@/app/(account)/settings/_settings/action-result";
import { api } from "@/lib/api";
import { IDEMPOTENCY_FIELD, idempotencyHeader } from "@/lib/forms";
import {
  type ObjectDef,
  type ObjectField,
  type ObjectRecord,
  fieldBody,
  liveFields,
  objectBody,
  recordValues,
} from "@/lib/objects";

// A workspace's objects' changes: making one, adding and archiving its fields, and making and trashing its records.
// The API decides who may (owners and admins for objects and fields) and what's valid; the page is drawn again from it
// once something changes.

const objects = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}/objects`;
const object = (workspaceId: string, key: string) => `${objects(workspaceId)}/${encodeURIComponent(key)}`;

/** Makes an object, with the browser's Idempotency-Key, so a retry is the same object, then goes to its page. */
export async function createObject(slug: string, workspaceId: string, form: FormData): Promise<ActionResult> {
  const res = await api<ObjectDef>(
    "POST",
    objects(workspaceId),
    objectBody(form),
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  redirect(`/${slug}/objects/${encodeURIComponent(res.data.key)}`);
}

/** Adds a field to an object, with the browser's Idempotency-Key. */
export async function addField(workspaceId: string, key: string, form: FormData): Promise<ActionResult> {
  const res = await api<ObjectField>(
    "POST",
    `${object(workspaceId, key)}/fields`,
    fieldBody(form),
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Archives one of the workspace's fields of an object: its values are kept, and it's no longer offered. */
export async function archiveField(workspaceId: string, key: string, fieldKey: string): Promise<ActionResult> {
  const res = await api("DELETE", `${object(workspaceId, key)}/fields/${encodeURIComponent(fieldKey)}`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/**
 * Makes a record of an object from its form, with the browser's Idempotency-Key. The object's fields are asked for
 * again, so what's sent is built from the definition as the API has it now, not as the page was drawn.
 */
export async function createRecord(workspaceId: string, key: string, form: FormData): Promise<ActionResult> {
  const def = await api<ObjectDef>("GET", object(workspaceId, key));
  if (!def.ok) {
    return failure(def);
  }
  const res = await api<ObjectRecord>(
    "POST",
    `${object(workspaceId, key)}/records`,
    { fields: recordValues(liveFields(def.data), form) },
    idempotencyHeader(form.get(IDEMPOTENCY_FIELD)),
  );
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}

/** Moves a record to the trash. */
export async function deleteRecord(workspaceId: string, key: string, recordId: string): Promise<ActionResult> {
  const res = await api("DELETE", `${object(workspaceId, key)}/records/${encodeURIComponent(recordId)}`);
  if (!res.ok) {
    return failure(res);
  }
  refresh();
  return { ok: true };
}
