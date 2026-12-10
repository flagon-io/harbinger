import { cache } from "react";

import { api, type Member } from "@/lib/api";
import type { Contact } from "@/lib/contacts";
import { byId, idsQuery } from "@/lib/contacts";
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

/** The API's path for something in the workspace: its kind (contacts) and, for one of them, its ID. */
export function recordPath(workspaceId: string, ...segments: string[]): string {
  return [workspacePath(workspaceId), ...segments.map(encodeURIComponent)].join("/");
}
