// How far along each of Harbinger's own apps is, in the roadmap's words, and what a workspace uses until one is
// finished: the connectors the roadmap names for it, from the connectors' registry, each linked to where it's
// connected. Apart from lib/apps.ts, which client components import, so the roadmap and the registry reach only the
// server's pages. Kept free of Next.js so node --test runs it as it is.

import { appDescription, meanwhileFor, meanwhileLead, stageLabel, stageOf } from "@harbinger/config/roadmap";

import type { InstallableApp } from "./apps.ts";

/** What one of Harbinger's own apps' progress says on its badge, from the roadmap's stages, or null for none. */
export function progressLabel(progress: InstallableApp["progress"]): string | null {
  return progress === "" ? null : stageLabel(progress);
}

/** What one of Harbinger's own apps' progress promises, in a line, or null for anyone else's. */
export function progressNote(progress: InstallableApp["progress"]): string | null {
  return progress === "" ? null : stageOf(progress).note;
}

/** One of Harbinger's own apps' paragraph, from the roadmap, or null for anyone else's or a bundle. */
export function catalogDescription(app: Pick<InstallableApp, "by_harbinger" | "slug">): string | null {
  return (app.by_harbinger && appDescription(app.slug)) || null;
}

/** A connector to use meanwhile, linked to where it's connected. */
export type MeanwhileLink = { slug: string; name: string; planned: boolean; href: string };

/**
 * What to use until one of Harbinger's own apps is finished: its lead in words, and the connectors the roadmap names,
 * each linked to its row where it's connected (a calendar is a member's own, in their connected accounts; the rest are
 * the workspace's integrations). Null for anyone else's app, an available one, or one that names none.
 */
export function meanwhileLinks(
  app: Pick<InstallableApp, "by_harbinger" | "slug" | "progress">,
  workspace: { slug: string; id: string },
): { lead: string; connectors: MeanwhileLink[] } | null {
  if (!app.by_harbinger || app.progress === "" || app.progress === "available") {
    return null;
  }
  const connectors = meanwhileFor(app.slug).map((c) => {
    const base = c.owners.includes("workspace")
      ? `/${encodeURIComponent(workspace.slug)}/settings/integrations`
      : "/settings/connected-accounts";
    return { slug: c.slug, name: c.name, planned: c.planned, href: `${base}#connector-${workspace.id}-${c.slug}` };
  });
  return connectors.length > 0 ? { lead: meanwhileLead(app.progress), connectors } : null;
}

/**
 * The same in a line, for a card that links elsewhere as a whole: "Until then, use: Zendesk (coming), Intercom
 * (coming)". Null where meanwhileLinks has none.
 */
export function meanwhileLine(app: Pick<InstallableApp, "by_harbinger" | "slug" | "progress">): string | null {
  const m = meanwhileLinks(app, { slug: "", id: "" });
  return m && `${m.lead}: ${m.connectors.map((c) => (c.planned ? `${c.name} (coming)` : c.name)).join(", ")}`;
}
