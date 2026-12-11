"use client";

import { ArrowUpRightIcon, BookOpenIcon, LifeBuoyIcon } from "lucide-react";
import { Suspense, use } from "react";

import { SidebarMenu, SidebarMenuButton, SidebarMenuItem } from "@harbinger/ui/components/ui/sidebar";
import { tapHeight } from "@harbinger/ui/lib/tap";

import { type ResourceLinks, type ResourceRow, resourceRows, type StatusLevel } from "@/lib/resources";

// The product's resources in a sidebar's foot, above the collapse button, the same in a workspace's,
// your settings' and a workspace's settings': the docs, the install's status page with a dot for how it is, and where
// to ask for help (lib/resources.ts). In the foot, so they're always in reach however long the pages above scroll.
// Only those the install has; nothing at all where it has none. Each leaves the app, so each is marked as leaving, as
// the docs' entries are, and says where it goes to a screen reader. Collapsed to their icons, their tooltips name
// them; on a phone's sheet, rows tall enough for a thumb. status is the install's status (lib/resource-links.ts's
// installStatus), read behind its own Suspense so the sidebar never waits on it.
export function SidebarResources({ links, status }: { links: ResourceLinks; status: Promise<StatusLevel> }) {
  const rows = resourceRows(links);
  if (rows.length === 0) {
    return null;
  }
  return (
    <nav aria-label="Resources">
      <SidebarMenu>
        {rows.map((row) =>
          row.id === "status" ? (
            <Suspense key={row.id} fallback={<ResourceItem row={row} level="unknown" />}>
              <StatusItem links={links} status={status} />
            </Suspense>
          ) : (
            <ResourceItem key={row.id} row={row} />
          ),
        )}
      </SidebarMenu>
    </nav>
  );
}

// The status page's row, once the install's status is known: its dot, and its description saying it.
function StatusItem({ links, status }: { links: ResourceLinks; status: Promise<StatusLevel> }) {
  const level = use(status);
  const row = resourceRows(links, level).find((r) => r.id === "status");
  return row ? <ResourceItem row={row} level={level} /> : null;
}

// Thumb-sized rows on a phone's sheet, as the sidebars' links are.
const thumb = tapHeight;

function ResourceItem({ row: { id, label, href, description }, level }: { row: ResourceRow; level?: StatusLevel }) {
  return (
    <SidebarMenuItem>
      <SidebarMenuButton tooltip={label} className={thumb} render={<a href={href} aria-label={description} />}>
        {id === "docs" && <BookOpenIcon />}
        {id === "status" && <StatusDot level={level ?? "unknown"} />}
        {id === "support" && <LifeBuoyIcon />}
        <span className="min-w-0 flex-1 truncate">{label}</span>
        <ArrowUpRightIcon aria-hidden className="text-muted-foreground" />
      </SidebarMenuButton>
    </SidebarMenuItem>
  );
}

// The dot, in the icon's place, so it shows collapsed too: green, amber or red as the status page draws them (solid
// success, warning or danger), and a quiet hollow ring while unknown, which claims nothing. Each is 3:1 on the sidebar
// (globals.test.ts); the row's description and tooltip say the status in words, so the color is never the only signal.
const dots: Record<StatusLevel, string> = {
  operational: "bg-success",
  degraded: "bg-warning",
  outage: "bg-destructive",
  unknown: "border-2 border-muted-foreground",
};

export function StatusDot({ level }: { level: StatusLevel }) {
  return (
    <span aria-hidden data-status={level} className="flex size-4 shrink-0 items-center justify-center">
      <span className={`size-2.5 rounded-full ${dots[level]}`} />
    </span>
  );
}
