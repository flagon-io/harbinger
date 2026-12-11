// A workspace's tags, as the app shows them and builds what it sends: one set for the workspace, each with a name and
// a color, applied to any record (a customer's "Gate code", a job's "Needs a ladder"). Kept free of Next.js so node
// --test runs it as it is.

import { workspacePath } from "./record-life.ts";

/** The colors a tag can be, in the order a picker offers them. */
export const TAG_COLORS = [
  "gray",
  "red",
  "orange",
  "amber",
  "yellow",
  "green",
  "teal",
  "blue",
  "indigo",
  "violet",
  "pink",
] as const;

export type TagColor = (typeof TAG_COLORS)[number];

/** A tag as the API answers it. */
export type Tag = {
  id: string;
  name: string;
  color: TagColor;
  description: string;
  archived: boolean;
  version: number;
  created_at: string;
  updated_at: string;
};

/** A record's tags, as a list's page asks for them: the record's ID and its tags' IDs. */
export type RecordTags = { record_id: string; tag_ids: string[] };

/** The longest name a tag may have. */
export const MAX_TAG_NAME = 50;

/** Whether s is a color a tag can be. */
export function isTagColor(s: string): s is TagColor {
  return (TAG_COLORS as readonly string[]).includes(s);
}

// Each color's swatch, from the design system's palette: whole class names, so Tailwind finds them in the source.
const SWATCH: Readonly<Record<TagColor, string>> = {
  gray: "bg-zinc-500",
  red: "bg-red-500",
  orange: "bg-orange-500",
  amber: "bg-amber-500",
  yellow: "bg-yellow-400",
  green: "bg-green-600",
  teal: "bg-teal-500",
  blue: "bg-blue-500",
  indigo: "bg-indigo-500",
  violet: "bg-violet-500",
  pink: "bg-pink-500",
};

/**
 * A tag's color as a swatch's classes: the dot beside its name. The name carries the meaning, in the foreground's
 * color on the chip, so any color reads in either theme; the dot only tells tags apart at a glance.
 */
export function tagSwatch(color: string): string {
  return isTagColor(color) ? SWATCH[color] : SWATCH.gray;
}

/** A color's name as people read it: "Violet". */
export function colorLabel(color: TagColor): string {
  return color.charAt(0).toUpperCase() + color.slice(1);
}

/** Tags by name, as a strip and a picker list them. */
export function byName<T extends { name: string }>(tags: readonly T[]): T[] {
  return [...tags].sort((a, b) => a.name.localeCompare(b.name, "en", { sensitivity: "base" }));
}

/** A name as two tags are compared: trimmed, its spaces folded, case aside. */
export function tagKey(name: string): string {
  return name.trim().replace(/\s+/g, " ").toLocaleLowerCase("en");
}

/** The tags a picker lists for what's typed: those whose name holds it, those starting with it first, by name. */
export function matchTags<T extends { name: string }>(tags: readonly T[], q: string): T[] {
  const key = tagKey(q);
  if (key === "") {
    return byName(tags);
  }
  const found = byName(tags.filter((t) => tagKey(t.name).includes(key)));
  return [
    ...found.filter((t) => tagKey(t.name).startsWith(key)),
    ...found.filter((t) => !tagKey(t.name).startsWith(key)),
  ];
}

/**
 * The name a picker offers to make a tag with, from what's typed: trimmed and its spaces folded, or undefined when
 * there's nothing, it's too long, or a tag already has it (case aside), as the API would refuse it.
 */
export function newTagName(tags: readonly { name: string }[], q: string): string | undefined {
  const name = q.trim().replace(/\s+/g, " ");
  if (name === "" || name.length > MAX_TAG_NAME) {
    return undefined;
  }
  return tags.some((t) => tagKey(t.name) === tagKey(name)) ? undefined : name;
}

/**
 * A color for a new tag, picked from its name so the same name always gets the same one, and gray never: a tag made
 * from a picker is told apart from the others without being asked.
 */
export function colorFor(name: string): TagColor {
  let h = 0;
  for (const ch of tagKey(name)) {
    h = (h * 31 + (ch.codePointAt(0) ?? 0)) >>> 0;
  }
  return TAG_COLORS[1 + (h % (TAG_COLORS.length - 1))];
}

/** Records' tags by record ID, from a list page's answer and the workspace's tags; a tag not found is left out. */
export function tagsByRecord(rows: readonly RecordTags[], tags: readonly Tag[]): Map<string, Tag[]> {
  const known = new Map(tags.map((t) => [t.id, t]));
  return new Map(
    rows.map((r) => [
      r.record_id,
      byName(r.tag_ids.map((id) => known.get(id)).filter((t): t is Tag => t !== undefined)),
    ]),
  );
}

/** The API's path for the workspace's tags, or one of them. */
export function tagsPath(workspaceId: string, tagId?: string): string {
  const base = `${workspacePath(workspaceId)}/tags`;
  return tagId === undefined ? base : `${base}/${encodeURIComponent(tagId)}`;
}
