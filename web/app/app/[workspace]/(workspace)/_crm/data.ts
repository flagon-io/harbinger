import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { api, type Member, type Result } from "@/lib/api";
import type { Contact } from "@/lib/contacts";
import { byId, idsQuery } from "@/lib/contacts";
import { idempotencyHeader } from "@/lib/forms";
import { noSuch } from "@/lib/result";
import type { Customer } from "@/lib/customers";

// What the CRM's pages ask the API for besides their own records: the workspace's people, who own records, and the
// names of the contacts and customers a record points at, each asked once a request.

const workspacePath = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/** The workspace's first 100 members: who can own a record, and whose names the pages show. */
export const membersOf = cache((workspaceId: string) =>
  api<Member[]>("GET", `${workspacePath(workspaceId)}/members?limit=100`),
);

/** The workspace's members by their ID: none when they can't be loaded, so an owner reads as unknown, never fails. */
export async function memberMap(workspaceId: string): Promise<Map<string, Member>> {
  const res = await membersOf(workspaceId);
  return res.ok ? byId(res.data) : new Map();
}

/** The contacts with these IDs, by ID: a page's names for what it points at. Empty when there are none, or on a miss. */
export async function contactsById(
  workspaceId: string,
  ids: readonly (string | null | undefined)[],
): Promise<Map<string, Contact>> {
  const query = idsQuery(ids);
  if (query === "") {
    return new Map();
  }
  const res = await api<Contact[]>("GET", `${workspacePath(workspaceId)}/contacts${query}`);
  return res.ok ? byId(res.data) : new Map();
}

/** The customers with these IDs, by ID, as contactsById. */
export async function customersById(
  workspaceId: string,
  ids: readonly (string | null | undefined)[],
): Promise<Map<string, Customer>> {
  const query = idsQuery(ids);
  if (query === "") {
    return new Map();
  }
  const res = await api<Customer[]>("GET", `${workspacePath(workspaceId)}/customers${query}`);
  return res.ok ? byId(res.data) : new Map();
}

const prefixOf = { contacts: idPrefixes.contact, customers: idPrefixes.customer, deals: idPrefixes.deal } as const;

/**
 * The record a page's address names (GET /workspaces/{id}/<kind>/{recordId}). An ID that isn't of the kind's type is
 * a 404 without asking, as one that doesn't exist, where the API would refuse it with 422.
 */
export function recordAt<T>(workspaceId: string, kind: keyof typeof prefixOf, id: string): Promise<Result<T>> {
  return isTypeId(prefixOf[kind], id) ? api<T>("GET", recordPath(workspaceId, kind, id)) : Promise.resolve(noSuch<T>());
}

/**
 * The Idempotency-Key every write to a record sends: the browser's, from a form, kept for its retries; or, for a
 * one-step action (a move, a delete), one made here, as each press is its own operation.
 */
export function writeKey(key?: FormDataEntryValue | null): Record<string, string> {
  const header = idempotencyHeader(key ?? null);
  return "Idempotency-Key" in header ? header : { "Idempotency-Key": crypto.randomUUID() };
}

/** The API's path for something in the workspace: its kind (contacts) and, for one of them, its ID. */
export function recordPath(workspaceId: string, ...segments: string[]): string {
  return [workspacePath(workspaceId), ...segments.map(encodeURIComponent)].join("/");
}
