// How far along the official catalog's apps are, in words, and what to use until each is finished: what each stage
// promises, each app's paragraph, and the connectors it names meanwhile, from the connectors' registry. roadmap.json is
// go generate's copy of services/apps/roadmap.go; it's apart from catalog.json, which client code on every workspace
// page carries, so only the pages that show the roadmap carry it. Change it there, never here.

import type { AppStatus } from "./catalog.ts";
import { connectorNamed, type ListedConnector } from "./connectors.ts";
import data from "./roadmap.json" with { type: "json" };

/** What a status promises, in the words every page that shows it uses. */
export type Stage = {
  status: AppStatus;
  /** Its badge's words; an available app shows none. */
  label: string;
  /** What it promises, in a line. */
  note: string;
};

/** An app's side of the roadmap. */
export type Roadmapped = {
  /** What it does, in a paragraph. */
  description: string;
  /**
   * The connectors a workspace can use until it's finished, by slug in the connectors' registry: what does its job
   * until it's built, or works beside it while it's in development.
   */
  meanwhile: string[];
};

/** The stages, in order: planned, in development, available. */
export const stages: readonly Stage[] = data.stages as Stage[];

const apps: Readonly<Record<string, Roadmapped>> = data.apps;

/** What a status promises: its badge's words and its line. */
export function stageOf(status: AppStatus): Stage {
  const stage = stages.find((s) => s.status === status);
  if (!stage) {
    throw new Error(`the roadmap has no stage ${status}`);
  }
  return stage;
}

/** The words on a status's badge, or null for an available app, which needs none. */
export function stageLabel(status: AppStatus): string | null {
  return status === "available" ? null : stageOf(status).label;
}

/** The paragraph of the catalog's app with this slug, if the catalog has it. */
export function appDescription(slug: string): string | undefined {
  return Object.hasOwn(apps, slug) ? apps[slug].description : undefined;
}

/** The connectors the catalog's app with this slug names for meanwhile, from the registry, in its order. */
export function meanwhileFor(slug: string): ListedConnector[] {
  const slugs = Object.hasOwn(apps, slug) ? apps[slug].meanwhile : [];
  return slugs.flatMap((s) => connectorNamed(s) ?? []);
}

/** What leads an app's connectors meanwhile: what to use until a planned one's built, or what works beside it. */
export function meanwhileLead(status: AppStatus): string {
  return status === "planned" ? "Until then, use" : "Works with";
}
