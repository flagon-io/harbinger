// Harbinger's official catalog: its apps by area of a business, the bundles that put them together for a kind of
// business, and the onboarding interview's questions. catalog.json is go generate's copy of services/apps/catalog.go,
// the one place it's written, so the public site, the onboarding form, the assistant and the recommendation tests all
// read the same. Change it there, never here.

import data from "./catalog.json" with { type: "json" };

/** How far along an app is: planned (not built, never installed), in development (works, more to come), or available. */
export type AppStatus = "planned" | "in-development" | "available";

export type Area = {
  /** Unique and stable: its anchor on the product page, and what its icon is keyed by. */
  slug: string;
  name: string;
  /** What it covers, in one line. */
  summary: string;
};

export type App = {
  /** Unique and stable among every app. */
  slug: string;
  name: string;
  /** The area it belongs to. */
  area: string;
  /** What it does, in one line. */
  summary: string;
  status: AppStatus;
  tier: Tier;
};

/**
 * Where an app sits: core, part of the platform; foundation, an app every workspace has, never installed or removed;
 * or app, installed when a workspace wants it.
 */
export type Tier = "core" | "foundation" | "app";

export type Bundle = {
  slug: string;
  name: string;
  /** Who it's for, in a line. */
  for: string;
  apps: string[];
  /** What a business does that points to it, by activity, each with the reason it's recommended for that. */
  activities: Record<string, string>;
  /** The smallest business it's for, by size, when there is one. */
  min_size?: string;
};

/** One answer an interview question offers. */
export type Choice = { slug: string; label: string };

/** A kind of tool a business may keep, and the apps it does the work of. */
export type Kept = { slug: string; label: string; apps: string[] };

export type Questions = {
  activities: Choice[];
  sizes: Choice[];
  today: Choice[];
  keeps: Kept[];
};

export type Catalog = {
  areas: Area[];
  apps: App[];
  bundles: Bundle[];
  questions: Questions;
  /** The ways a business sells, which an app's listing is tagged with. */
  sells: Choice[];
};

/**
 * The official catalog. JSON's inferred type is narrower than Catalog where its records differ, so it's cast;
 * catalog.test.ts holds the data to the type.
 */
export const catalog: Catalog = data.catalog as unknown as Catalog;

/** The app with this slug, if the catalog has it. */
export function appNamed(slug: string): App | undefined {
  return catalog.apps.find((a) => a.slug === slug);
}

/** The bundle with this slug, if the catalog has it. */
export function bundleNamed(slug: string): Bundle | undefined {
  return catalog.bundles.find((b) => b.slug === slug);
}
