import { LayoutDashboardIcon, type LucideIcon } from "lucide-react";

import type { NavItem } from "@/lib/nav";

// What every workspace's sidebar lists, before any module adds to it: the workspace's own page. A module's items go
// here, in its own words, each a NavItem (lib/nav.ts); the platform's are only what every business has.
export const workspaceNav: readonly NavItem<LucideIcon>[] = [
  { id: "overview", label: "Overview", path: "", icon: LayoutDashboardIcon },
];
