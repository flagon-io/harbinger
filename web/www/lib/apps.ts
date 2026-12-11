// What Harbinger ships, as the site describes it: areas of a business, and the apps in each, built by us and
// switched on per workspace. The home page shows the areas; the product page lists every app under its area. Each
// app says honestly how far along it is. Read from the official catalog (@harbinger/config/catalog, which go
// generate copies from services/apps/catalog.go), the same one the onboarding and the assistant read. Kept free of
// Next.js and React so node --test runs it as it is.

import { type App, type AppStatus, type Area, catalog } from "@harbinger/config/catalog";

export type { App, AppStatus, Area };

/** The areas, by slug: each has its icon on the site, so a new one is added here too (apps.test.ts holds them). */
export const areaSlugs = [
  "sales",
  "service",
  "marketing",
  "commerce",
  "work",
  "people",
  "finance",
  "insight",
  "integrations",
  "platform",
] as const;

export type AreaSlug = (typeof areaSlugs)[number];

/** The areas, in the catalog's order. */
export const areas = catalog.areas as readonly (Area & { slug: AreaSlug })[];

/** Every app, under its area, in the catalog's order. */
export const apps = catalog.apps as readonly (App & { area: AreaSlug })[];

/** What a status says on its badge: an available app needs none. */
export const statusLabels: Record<AppStatus, string | null> = {
  "in-development": "In development",
  planned: "Planned",
  available: null,
};

/** An area's apps, in the order they're listed. */
export function appsIn(area: string): (typeof apps)[number][] {
  return apps.filter((m) => m.area === area);
}
