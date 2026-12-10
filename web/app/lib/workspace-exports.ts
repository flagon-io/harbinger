// A workspace's exports and imports, as the API answers them (/workspaces/{id}/exports and /imports, for its owners),
// and what the Import and export page works out from them: their states in words, sizes, progress, a dry run's
// totals, and whether the page should keep refreshing. Kept free of Next.js so node --test runs it as it is.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

/** An export of everything a workspace holds, built as one archive to download. */
export type WorkspaceExport = {
  id: string;
  state: "queued" | "building" | "ready" | "failed" | "expired";
  requested_by: string;
  /** while it's built: the kinds of record written so far of all of them, and the rows written */
  progress: { kinds: number; total: number; rows: number };
  size_bytes: number | null;
  format: string;
  error: string | null;
  created_at: string;
  started_at: string | null;
  completed_at: string | null;
  /** until when a ready export can be downloaded */
  expires_at: string | null;
};

/** A link to download a ready export: it works for a few minutes, so each click asks for a fresh one. */
export type ExportDownload = { url: string; filename: string; expires_at: string };

/** One kind of record in an import's archive, with what its dry run (or its application) found for it. */
export type ImportKind = {
  part: string;
  kind: string;
  description: string;
  /** whether this kind is imported at all; when it isn't, note says why */
  imported: boolean;
  note: string;
  rows: number;
  create: number;
  update: number;
  unchanged: number;
  skip: number;
  invalid: number;
};

export type ImportState =
  "uploading" | "checking" | "checked" | "applying" | "applied" | "undoing" | "undone" | "failed" | "discarded";

/** An archive brought into a workspace: uploaded, checked (a dry run, writing nothing), then applied, or discarded. */
export type WorkspaceImport = {
  id: string;
  state: ImportState;
  requested_by: string;
  size_bytes: number;
  /** where the archive came from, as its manifest says, once it's been read */
  source: { workspace_id: string; workspace_name: string; export_id: string; exported_at: string } | null;
  /** what it was doing when it failed */
  phase: "check" | "apply" | null;
  error: string | null;
  /** empty in a list of imports: only one import's own answer has them */
  kinds: ImportKind[];
  created_at: string;
  checked_at: string | null;
  applied_at: string | null;
  undone_at: string | null;
  expires_at: string | null;
};

/** Where the browser uploads an import's archive to, straight to storage, with exactly these headers. */
export type ImportUpload = { url: string; headers: Record<string, string>; expires_at: string };

/** An import just started: the import, and where to upload its archive (absent from a replay). */
export type NewImport = WorkspaceImport & { upload?: ImportUpload };

export type ImportOutcome = "create" | "update" | "skip" | "invalid";

/** One row of an archive that changes something, or would: the dry run's diff, field by field. */
export type ImportResult = {
  part: string;
  kind: string;
  line: number;
  source_id: string;
  outcome: ImportOutcome;
  target_id: string | null;
  diff: Record<string, { from: unknown; to: unknown }>;
  message: string | null;
};

/** The largest archive an import takes: 1 GiB. */
export const IMPORT_MAX_BYTES = 1024 * 1024 * 1024;

/** What the file chooser offers: zip archives. */
export const IMPORT_ACCEPT = ".zip,application/zip,application/x-zip-compressed";

/** How many of an import's results a page of them holds. */
export const RESULTS_PAGE_SIZE = 25;

/** How often the page asks again while something is being made, checked, applied or undone. */
export const REFRESH_EVERY_MS = 3000;

/** The API's path for a workspace's exports, or one of them. */
export function exportsPath(workspaceId: string, exportId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/exports`;
  return exportId ? `${base}/${encodeURIComponent(exportId)}` : base;
}

/** The API's path for a workspace's imports, or one of them. */
export function importsPath(workspaceId: string, importId?: string): string {
  const base = `/workspaces/${encodeURIComponent(workspaceId)}/imports`;
  return importId ? `${base}/${encodeURIComponent(importId)}` : base;
}

/** The page's own address, at a workspace's slug: emails link here. */
export function exportPageHref(slug: string): string {
  return `/${slug}/settings/export`;
}

/** Where a ready export is downloaded from: the app's route, which asks the API for a fresh link each time. */
export function downloadHref(slug: string, exportId: string): string {
  return `${exportPageHref(slug)}/${exportId}/download`;
}

/** Whether id is an export's ID as the API writes them (export_…), and nothing that could be a path. */
export function isExportId(id: string): boolean {
  return isTypeId(idPrefixes.export, id);
}

/** Whether id is an import's ID as the API writes them (import_…), and nothing that could be a path. */
export function isImportId(id: string): boolean {
  return isTypeId(idPrefixes.import, id);
}

const UNITS = ["KB", "MB", "GB", "TB"] as const;

/**
 * A size in bytes, in the units people read them in, binary as the limits are (1 GB is 1,073,741,824 bytes): a
 * whole number of bytes under a kilobyte, else one decimal under ten of a unit and none above.
 */
export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) {
    return "—";
  }
  if (bytes < 1024) {
    return bytes === 1 ? "1 byte" : `${Math.round(bytes)} bytes`;
  }
  let value = bytes;
  let unit = -1;
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit++;
  }
  const shown = value < 10 ? Math.round(value * 10) / 10 : Math.round(value);
  // 1023.6 KB rounds to 1024 KB: say 1 MB instead.
  if (shown >= 1024 && unit < UNITS.length - 1) {
    return `1 ${UNITS[unit + 1]}`;
  }
  return `${shown} ${UNITS[unit]}`;
}

/** A count, with its thousands grouped as people read them: 12,345. */
export function formatCount(n: number): string {
  return n.toLocaleString("en-US");
}

/** A count and its noun, singular for one: "1 row", "12,345 rows". */
export function plural(n: number, one: string, many = `${one}s`): string {
  return `${formatCount(n)} ${n === 1 ? one : many}`;
}

/** Whether an export is still being made: queued, or being built. */
export function exportBusy(e: Pick<WorkspaceExport, "state">): boolean {
  return e.state === "queued" || e.state === "building";
}

/** Whether a ready export can still be downloaded at `now`: its link stops at expires_at, even before the state says. */
export function downloadable(e: Pick<WorkspaceExport, "state" | "expires_at">, now: number): boolean {
  return e.state === "ready" && (e.expires_at === null || Date.parse(e.expires_at) > now);
}

/** An export's state, in a word or two, as its badge says it: a ready one past its time is Expired. */
export function exportStateLabel(e: Pick<WorkspaceExport, "state" | "expires_at">, now: number): string {
  switch (e.state) {
    case "queued":
      return "Queued";
    case "building":
      return "Building";
    case "ready":
      return downloadable(e, now) ? "Ready" : "Expired";
    case "failed":
      return "Failed";
    case "expired":
      return "Expired";
  }
}

/** How far an export being built has got, in words: "3 of 12 kinds · 1,204 rows", or that it's waiting its turn. */
export function exportProgress(e: Pick<WorkspaceExport, "state" | "progress">): string {
  if (e.state === "queued") {
    return "Waiting to start";
  }
  const { kinds, total, rows } = e.progress;
  const of = total > 0 ? `${formatCount(kinds)} of ${plural(total, "kind")}` : "Starting";
  return `${of} · ${plural(rows, "row")} written`;
}

/** An export's progress as a percentage, for its bar: null while there's nothing to measure yet. */
export function exportPercent(e: Pick<WorkspaceExport, "state" | "progress">): number | null {
  if (e.state !== "building" || e.progress.total <= 0) {
    return null;
  }
  return Math.min(100, Math.round((e.progress.kinds / e.progress.total) * 100));
}

/** The export being made, if one is: only one is at a time, and the API refuses another until it's done. */
export function exportUnderWay<T extends Pick<WorkspaceExport, "state">>(exports: readonly T[]): T | undefined {
  return exports.find(exportBusy);
}

/** Whether an import is working on its own: checking, applying or undoing, which the page waits on. */
export function importWorking(i: Pick<WorkspaceImport, "state">): boolean {
  return i.state === "checking" || i.state === "applying" || i.state === "undoing";
}

/**
 * Whether an import is under way: not yet applied or discarded, or busy undoing. While one is, the API refuses
 * another, so the page offers no new one.
 */
export function importUnderWay(i: Pick<WorkspaceImport, "state">): boolean {
  return i.state === "uploading" || i.state === "checked" || importWorking(i);
}

/** An import's state, in a word or two, as its badge says it. */
export function importStateLabel(i: Pick<WorkspaceImport, "state">): string {
  switch (i.state) {
    case "uploading":
      return "Uploading";
    case "checking":
      return "Checking";
    case "checked":
      return "Ready to import";
    case "applying":
      return "Importing";
    case "applied":
      return "Imported";
    case "undoing":
      return "Undoing";
    case "undone":
      return "Undone";
    case "failed":
      return "Failed";
    case "discarded":
      return "Discarded";
  }
}

/** How a badge is drawn for a state: done well, under way, gone wrong, or over and done with. */
export type Tone = "success" | "working" | "failed" | "quiet";

export function exportTone(e: Pick<WorkspaceExport, "state" | "expires_at">, now: number): Tone {
  if (e.state === "failed") return "failed";
  if (exportBusy(e)) return "working";
  return downloadable(e, now) ? "success" : "quiet";
}

export function importTone(i: Pick<WorkspaceImport, "state">): Tone {
  switch (i.state) {
    case "failed":
      return "failed";
    case "applied":
    case "checked":
      return "success";
    case "undone":
    case "discarded":
      return "quiet";
    default:
      return "working";
  }
}

/** What an import's rows come to: every imported kind's counts, added up. */
export type ImportTotals = {
  rows: number;
  create: number;
  update: number;
  unchanged: number;
  skip: number;
  invalid: number;
};

export function importTotals(kinds: readonly ImportKind[]): ImportTotals {
  const totals: ImportTotals = { rows: 0, create: 0, update: 0, unchanged: 0, skip: 0, invalid: 0 };
  for (const k of kinds) {
    if (!k.imported) continue;
    totals.rows += k.rows;
    totals.create += k.create;
    totals.update += k.update;
    totals.unchanged += k.unchanged;
    totals.skip += k.skip;
    totals.invalid += k.invalid;
  }
  return totals;
}

/** An archive's kinds by the part of the platform they belong to, in the archive's order, for the dry run's table. */
export function kindsByPart(kinds: readonly ImportKind[]): { part: string; kinds: ImportKind[] }[] {
  const parts: { part: string; kinds: ImportKind[] }[] = [];
  for (const k of kinds) {
    const group = parts.find((p) => p.part === k.part);
    if (group) {
      group.kinds.push(k);
    } else {
      parts.push({ part: k.part, kinds: [k] });
    }
  }
  return parts;
}

/** A part's name as a heading: "tenants" is "Tenants", "webhooks" is "Webhooks". */
export function partLabel(part: string): string {
  const words = part.replace(/[_-]+/g, " ").trim();
  return words.charAt(0).toUpperCase() + words.slice(1);
}

/**
 * What applying an import will do, as its confirmation says it: what's created and updated, and that the rest is left
 * as it is. Undefined when it would change nothing.
 */
export function applySummary(t: ImportTotals): string | undefined {
  const changes = [
    t.create > 0 ? `creates ${plural(t.create, "record")}` : "",
    t.update > 0 ? `updates ${plural(t.update, "record")}` : "",
  ].filter(Boolean);
  if (changes.length === 0) {
    return undefined;
  }
  const left = t.unchanged + t.skip + t.invalid;
  const rest =
    left > 0
      ? ` ${plural(left, "other row")} ${left === 1 ? "is" : "are"} left as ${left === 1 ? "it is" : "they are"}.`
      : "";
  return `This ${changes.join(" and ")} in the workspace.${rest}`;
}

/** A dry run's outcome, as its badge says it. */
export function outcomeLabel(outcome: ImportOutcome): string {
  switch (outcome) {
    case "create":
      return "Create";
    case "update":
      return "Update";
    case "skip":
      return "Skip";
    case "invalid":
      return "Invalid";
  }
}

/** A field's value in a diff, as text: nothing is "(none)", text is itself, anything else is its JSON. */
export function diffValue(value: unknown): string {
  if (value === null || value === undefined) {
    return "(none)";
  }
  if (typeof value === "string") {
    return value === "" ? "(empty)" : value;
  }
  return JSON.stringify(value);
}

/** Whether a page showing these should ask again shortly: something on it is still being made or worked on. */
export function keepsRefreshing(
  exports: readonly Pick<WorkspaceExport, "state">[],
  imports: readonly Pick<WorkspaceImport, "state">[],
): boolean {
  return exports.some(exportBusy) || imports.some(importWorking);
}

/** Why an archive can't be imported, before it's uploaded, or undefined when it can. */
export function unusableArchive(file: { name: string; size: number }): string | undefined {
  if (!/\.zip$/i.test(file.name)) {
    return "Choose a .zip archive exported from Harbinger.";
  }
  if (file.size === 0) {
    return "That file is empty. Choose the archive Harbinger made.";
  }
  if (file.size > IMPORT_MAX_BYTES) {
    return "That archive is larger than 1 GB, the most an import takes.";
  }
  return undefined;
}

/** The import a page shows in full: the one its address names, else the newest unless it was discarded. */
export function shownImport<T extends Pick<WorkspaceImport, "id" | "state">>(
  imports: readonly T[],
  asked: string | undefined,
): string | undefined {
  if (asked && isImportId(asked)) {
    return asked;
  }
  const newest = imports[0];
  return newest && newest.state !== "discarded" ? newest.id : undefined;
}

/** Whether an import has results to show: it's been checked, and wasn't discarded since. */
export function importHasResults(i: Pick<WorkspaceImport, "state" | "checked_at">): boolean {
  return i.checked_at !== null && i.state !== "checking" && i.state !== "discarded";
}

/** Whether an import's counts are what it did rather than what it would do: it's been applied, at least in part. */
export function importApplied(i: Pick<WorkspaceImport, "state" | "phase">): boolean {
  return (
    i.state === "applying" ||
    i.state === "applied" ||
    i.state === "undoing" ||
    i.state === "undone" ||
    (i.state === "failed" && i.phase === "apply")
  );
}
