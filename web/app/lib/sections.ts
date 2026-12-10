// An area's sections, down its left (your settings): which is the page you're on. Kept free of Next.js and React so
// node --test runs it as it is.

import type { Audience } from "./workspaces.ts";

/** One section. Icon is whatever the nav draws: a component, for the app's. */
export type Section<Icon = unknown> = {
  label: string;
  icon: Icon;
  /** absent while it's still to be built: listed dimmed, with Soon, so the area's shape is plain before its pages */
  href?: string;
  /**
   * In a workspace's settings, whom the page has something for (everyone, when absent): the sidebar lists it for
   * everyone, the command palette only for them.
   */
  who?: Audience;
};

/** Sections under a heading; the first group, the area's own, has none. */
export type SectionGroup<Icon = unknown> = { title?: string; sections: readonly Section<Icon>[] };

/**
 * The section of the page at pathname: the one whose address it is, or is under, whole segments only (a session's
 * page is in Sessions). The area's root (/settings) is only itself, never everything under it.
 * None when the page isn't in any built section.
 */
export function currentSection<Icon>(
  groups: readonly SectionGroup<Icon>[],
  root: string,
  pathname: string,
): Section<Icon> | undefined {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, "") : pathname;
  return groups
    .flatMap((group) => group.sections)
    .find(({ href }) => href !== undefined && (path === href || (href !== root && path.startsWith(`${href}/`))));
}
