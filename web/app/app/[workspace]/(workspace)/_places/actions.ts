"use server";

import { api } from "@/lib/api";
import type { Address } from "@/lib/customers";
import { type PlacedAddress, type Suggestions, enteredFrom, suggestionsQuery } from "@/lib/places";

import { recordPath, writeKey } from "@/app/[workspace]/(workspace)/_crm/data";

// Capturing an address: Places' suggestions while someone types, and the address found or added there, with its
// stored point, for the person to confirm. Any member may.

/**
 * The addresses matching what someone typed, in country, from the workspace's geocoder. None when too little is typed,
 * there's no geocoder, or it doesn't answer: typing the address in full always works.
 */
export async function suggestAddresses(workspaceId: string, q: string, country?: string): Promise<Suggestions> {
  const none = { suggestions: [], attribution: "" };
  const query = suggestionsQuery(q, country);
  if (!query) {
    return none;
  }
  const res = await api<Suggestions>("GET", `${recordPath(workspaceId, "address-suggestions")}?${query}&limit=5`);
  return res.ok ? res.data : none;
}

/**
 * The workspace's address for a, found by its match key or added, with its stored point once there is one: what a
 * person confirms before saving. Null when Places refuses it, or can't be reached: the save says why.
 */
export async function locateAddress(workspaceId: string, a: Address): Promise<PlacedAddress | null> {
  const res = await api<PlacedAddress>("POST", recordPath(workspaceId, "addresses"), enteredFrom(a), writeKey());
  return res.ok ? res.data : null;
}
