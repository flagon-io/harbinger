"use client";

import type { LucideIcon } from "lucide-react";
import { useMemo } from "react";

import { settingsIcons } from "@/app/_shell/settings-groups";
import { type PalettePage, palettePages } from "@/lib/palette";

import { workspaceGroups } from "../nav";

/** Who's looking, as the palette's pages are chosen for them: their role, and whether the workspace has a plan. */
export type Viewer = { role: "owner" | "admin" | "member"; plan: boolean };

/**
 * The workspace's pages this person may open, with the icons the sidebars draw them with: the palette's Pages, and
 * what its Recents and the overview's are named from.
 */
export function useWorkspacePages(slug: string, { role, plan }: Viewer): PalettePage<LucideIcon>[] {
  return useMemo(
    () => palettePages(slug, { role, plan }, workspaceGroups, (name) => settingsIcons[name]),
    [slug, role, plan],
  );
}
