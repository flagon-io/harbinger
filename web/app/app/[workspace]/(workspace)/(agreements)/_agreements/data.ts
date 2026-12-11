import { cache } from "react";

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

import { api, type Member, type Result } from "@/lib/api";
import type { Agreement } from "@/lib/agreements";
import { catalogPath, type Item } from "@/lib/catalog";
import type { Customer, Place } from "@/lib/customers";
import { noSuch } from "@/lib/result";

// What the Agreements app's pages ask the API for: an agreement's paths and its occurrences', the agreement a page's
// address names, the workspace's people, whose names its history shows, and what an agreement's form chooses from:
// Customers' customers and a customer's places, and the catalog's services.

const workspacePath = (workspaceId: string) => `/workspaces/${encodeURIComponent(workspaceId)}`;

/** The API's path for agreements in the workspace: their list, or one of them and what's under it. */
export function agreementsPath(workspaceId: string, ...segments: string[]): string {
  return [`${workspacePath(workspaceId)}/agreements`, ...segments.map(encodeURIComponent)].join("/");
}

/** The API's path for the workspace's occurrences, every agreement's: their list, or one of them. */
export function occurrencesPath(workspaceId: string, ...segments: string[]): string {
  return [`${workspacePath(workspaceId)}/occurrences`, ...segments.map(encodeURIComponent)].join("/");
}

/** The workspace's first 100 customers, for an agreement's form to choose who it's for. */
export function customersOf(workspaceId: string): Promise<Result<Customer[]>> {
  return api<Customer[]>("GET", `${workspacePath(workspaceId)}/customers?limit=100`);
}

/** A customer's first 100 places, for an agreement's form to choose where its visits are. */
export function placesOf(workspaceId: string, customerId: string): Promise<Result<Place[]>> {
  return isTypeId(idPrefixes.customer, customerId)
    ? api<Place[]>("GET", `${workspacePath(workspaceId)}/customers/${encodeURIComponent(customerId)}/places?limit=100`)
    : Promise.resolve(noSuch<Place[]>());
}

/** The catalog's first 100 active services, for an agreement's form to choose what's done at each visit. */
export function servicesOf(workspaceId: string): Promise<Result<Item[]>> {
  return api<Item[]>("GET", `${catalogPath(workspaceId)}?kind=service&active=true&limit=100`);
}

/** A query string from the values given, those left empty left out: "" when none is. */
export function query(values: Record<string, string | number | boolean | undefined>): string {
  const kept = Object.entries(values).filter(
    (e): e is [string, string | number | boolean] => e[1] !== undefined && e[1] !== "",
  );
  return kept.length === 0 ? "" : `?${new URLSearchParams(kept.map(([k, v]) => [k, String(v)]))}`;
}

/**
 * The agreement a page's address names (GET /workspaces/{id}/agreements/{agreementId}), once a request. An ID that
 * isn't an agreement's is a 404 without asking, as one that doesn't exist, where the API would refuse it with 422.
 */
export const agreementAt = cache((workspaceId: string, agreementId: string): Promise<Result<Agreement>> =>
  isTypeId(idPrefixes.agreement, agreementId)
    ? api<Agreement>("GET", agreementsPath(workspaceId, agreementId))
    : Promise.resolve(noSuch<Agreement>()),
);

/** The workspace's first 100 members: who can be given a visit, and whose names the pages show. */
export const membersOf = cache((workspaceId: string) =>
  api<Member[]>("GET", `${workspacePath(workspaceId)}/members?limit=100`),
);

/** The workspace's members by ID: none when they can't be loaded, so a name reads as unknown, never fails. */
export async function memberMap(workspaceId: string): Promise<Map<string, Member>> {
  const res = await membersOf(workspaceId);
  return new Map(res.ok ? res.data.map((m) => [m.id, m]) : []);
}

/** A member's name as a page shows it: their name, or their address, or that they've left. */
export function memberName(members: Map<string, Member>, id: string | null): string {
  if (!id) return "Nobody yet";
  const m = members.get(id);
  return m ? (m.name ?? m.email) : "A former member";
}
