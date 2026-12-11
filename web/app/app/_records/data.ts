import { cache } from "react";

import { api } from "@/lib/api";
import {
  type ApplicationRecord,
  type Jurisdiction,
  type RegulatedProduct,
  jurisdictionsPath,
  recordsPath,
} from "@/lib/application-records";
import { catalogPath, type Item } from "@/lib/catalog";

// What recording products applied needs from the API, for any page that offers it (the technician's day, a job's
// page, a record's own page): the workspace's regulated products, its jurisdictions, and the license a technician last
// recorded, each asked once a request. Each answers nothing when it can't be loaded, so the form says so rather than
// the page failing.

/** The workspace's regulated products on offer (catalog items with a registration number), by name. */
export const regulatedProducts = cache(async (workspaceId: string): Promise<RegulatedProduct[]> => {
  const res = await api<Item[]>("GET", `${catalogPath(workspaceId)}?regulated=true&active=true&limit=100`);
  return res.ok
    ? res.data.map((i) => ({
        id: i.id,
        name: i.name,
        registration_number: i.registration_number ?? "",
        active_ingredient: i.active_ingredient ?? "",
      }))
    : [];
});

/** The workspace's jurisdictions, by code. */
export const jurisdictionsOf = cache(async (workspaceId: string): Promise<Jurisdiction[]> => {
  const res = await api<Jurisdiction[]>("GET", `${jurisdictionsPath(workspaceId)}?limit=100`);
  return res.ok ? res.data : [];
});

/**
 * The license number a member last recorded an application under, to start their next record with: a license is kept
 * on each record as it stood, so the newest one is the license as it stands.
 */
export const lastLicense = cache(async (workspaceId: string, userId: string): Promise<string> => {
  const res = await api<ApplicationRecord[]>(
    "GET",
    `${recordsPath(workspaceId)}?${new URLSearchParams({ applicator_id: userId, limit: "1" })}`,
  );
  return res.ok ? (res.data[0]?.applicator.license_number ?? "") : "";
});

/** Records made between two instants by one member, the latest of each chain: what their day's stops list. */
export async function recordsBy(
  workspaceId: string,
  userId: string,
  from: string,
  until: string,
): Promise<ApplicationRecord[]> {
  const res = await api<ApplicationRecord[]>(
    "GET",
    `${recordsPath(workspaceId)}?${new URLSearchParams({
      applicator_id: userId,
      applied_from: from,
      applied_until: until,
      limit: "100",
    })}`,
  );
  return res.ok ? res.data : [];
}
