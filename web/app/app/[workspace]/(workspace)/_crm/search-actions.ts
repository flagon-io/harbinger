"use server";

import { api } from "@/lib/api";
import type { Contact, ContactKind } from "@/lib/contacts";
import type { Customer } from "@/lib/customers";

import { type Choice, contactChoice, customerChoice } from "./choices";
import { recordPath } from "./data";

/**
 * The workspace's contacts matching what someone typed in a picker (name, or an email's start), the first 25 by name;
 * only one kind when kind says. Nothing when the API can't answer: the picker says it found none.
 */
export async function findContacts(workspaceId: string, q: string, kind?: ContactKind): Promise<Choice[]> {
  const params = new URLSearchParams({ limit: "25" });
  if (q.trim()) {
    params.set("q", q.trim().slice(0, 100));
  }
  if (kind) {
    params.set("kind", kind);
  }
  const res = await api<Contact[]>("GET", `${recordPath(workspaceId, "contacts")}?${params}`);
  return res.ok ? res.data.map(contactChoice) : [];
}

/** The workspace's customers matching what someone typed, the first 25 by name, as findContacts. */
export async function findCustomers(workspaceId: string, q: string): Promise<Choice[]> {
  const params = new URLSearchParams({ limit: "25" });
  if (q.trim()) {
    params.set("q", q.trim().slice(0, 100));
  }
  const res = await api<Customer[]>("GET", `${recordPath(workspaceId, "customers")}?${params}`);
  return res.ok ? res.data.map(customerChoice) : [];
}
