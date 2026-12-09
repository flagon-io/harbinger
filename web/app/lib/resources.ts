// What the app's sidebars link to beside a workspace's or a person's own pages: the install's docs, its status page
// and where to ask for help. Each is the install's to offer, and left out where it has none, so a self-hosted install
// with none shows none and never a dead link. They're the product's, never one workspace's or one person's: the same
// rows in every sidebar. Kept free of Next.js and React so node --test runs it as it is, and free of the settings, so
// the browser can draw it (resource-links.ts reads them on the server).

/** The install's resources, each null where it has none (DOCS_PUBLIC_URL=none, STATUS_PAGE_URL or SUPPORT_URL unset). */
export type ResourceLinks = { docs: string | null; status: string | null; support: string | null };

/** How the install is, as its status page would say: unknown where nothing has told us. */
export const statusLevels = ["operational", "degraded", "outage", "unknown"] as const;
export type StatusLevel = (typeof statusLevels)[number];

/** One row of the resources: what it says, where it goes, and what a screen reader hears, saying where it leaves for. */
export type ResourceRow = { id: "docs" | "status" | "support"; label: string; href: string; description: string };

/** What a status other than unknown says, after the row's name, to a screen reader and in its tooltip. */
const levelWords: Record<Exclude<StatusLevel, "unknown">, string> = {
  operational: "all systems operational",
  degraded: "degraded performance",
  outage: "an outage",
};

/**
 * The rows the install has, in order: the docs, its status page and help. level is the status page's, for its row's
 * description; unknown says nothing of the install's health. Help by email says so, as it opens the mail app.
 */
export function resourceRows(links: ResourceLinks, level: StatusLevel = "unknown"): ResourceRow[] {
  const rows: ResourceRow[] = [];
  if (links.docs) {
    rows.push({ id: "docs", label: "Docs", href: links.docs, description: "Docs, on the docs site" });
  }
  if (links.status) {
    const said = level === "unknown" ? "" : `: ${levelWords[level]}`;
    rows.push({ id: "status", label: "Status", href: links.status, description: `Status${said}, on the status page` });
  }
  if (links.support) {
    const email = links.support.startsWith("mailto:");
    rows.push({
      id: "support",
      label: "Help",
      href: links.support,
      description: email ? "Help, by email" : "Help, on the support site",
    });
  }
  return rows;
}
