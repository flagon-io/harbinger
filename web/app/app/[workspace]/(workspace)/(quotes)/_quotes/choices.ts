import { api } from "@/lib/api";
import { catalogPath, type Item } from "@/lib/catalog";
import type { Contact } from "@/lib/contacts";
import type { Customer, Place } from "@/lib/jobs";

// What a quote's form offers, asked for as its page is drawn: the workspace's customers, its contacts and its
// catalog's active items, the first 100 of each, and a draft's customer's places.

export type Choices = {
  customers: Customer[];
  contacts: { id: string; name: string }[];
  items: Item[];
  places?: Place[];
};

/** The form's choices, or the request ID of the first that couldn't be read. */
export async function formChoices(
  workspaceId: string,
  customerId?: string | null,
): Promise<{ ok: true; data: Choices } | { ok: false; requestId?: string }> {
  const ws = `/workspaces/${encodeURIComponent(workspaceId)}`;
  const [customers, contacts, items, places] = await Promise.all([
    api<Customer[]>("GET", `${ws}/customers?limit=100`),
    api<Contact[]>("GET", `${ws}/contacts?limit=100`),
    api<Item[]>("GET", `${catalogPath(workspaceId)}?active=true&limit=100`),
    customerId
      ? api<Place[]>("GET", `${ws}/customers/${encodeURIComponent(customerId)}/places?limit=100`)
      : Promise.resolve(undefined),
  ]);
  for (const res of [customers, contacts, items, places]) {
    if (res && !res.ok) {
      return { ok: false, requestId: res.requestId };
    }
  }
  if (!customers.ok || !contacts.ok || !items.ok) {
    return { ok: false };
  }
  return {
    ok: true,
    data: {
      customers: customers.data,
      contacts: contacts.data.map((c) => ({ id: c.id, name: c.name })),
      items: items.data,
      ...(places?.ok ? { places: places.data } : {}),
    },
  };
}
