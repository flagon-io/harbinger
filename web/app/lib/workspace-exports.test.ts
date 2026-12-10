import assert from "node:assert/strict";
import { test } from "node:test";

import {
  applySummary,
  diffValue,
  downloadable,
  downloadHref,
  exportBusy,
  exportPercent,
  exportProgress,
  exportsPath,
  exportStateLabel,
  exportTone,
  exportUnderWay,
  formatBytes,
  IMPORT_MAX_BYTES,
  type ImportKind,
  importApplied,
  importHasResults,
  importsPath,
  importStateLabel,
  importTone,
  importTotals,
  importUnderWay,
  importWorking,
  isExportId,
  isImportId,
  keepsRefreshing,
  kindsByPart,
  partLabel,
  plural,
  shownImport,
  unusableArchive,
  type ImportState,
} from "./workspace-exports.ts";

const now = Date.parse("2026-12-10T12:00:00Z");
const suffix = "01kc54x3swfmn9p7jcbnq7z2mv";

function kind(over: Partial<ImportKind>): ImportKind {
  return {
    part: "tenants",
    kind: "teams",
    description: "",
    imported: true,
    note: "",
    rows: 0,
    create: 0,
    update: 0,
    unchanged: 0,
    skip: 0,
    invalid: 0,
    ...over,
  };
}

test("an export's and an import's IDs are their own TypeIDs, and nothing that could be a path", () => {
  assert.equal(isExportId(`export_${suffix}`), true);
  assert.equal(isImportId(`import_${suffix}`), true);
  assert.equal(isExportId(`import_${suffix}`), false);
  assert.equal(isImportId(`export_${suffix}`), false);
  assert.equal(isExportId(`export_${suffix}/../x`), false);
  assert.equal(isExportId("019b0a4e-8f3c-7d2a-9b1e-4c5d6e7f8a9b"), false);
});

test("the API's paths and the page's own", () => {
  assert.equal(exportsPath("workspace_1"), "/workspaces/workspace_1/exports");
  assert.equal(exportsPath("workspace_1", "export_2"), "/workspaces/workspace_1/exports/export_2");
  assert.equal(importsPath("workspace_1", "import_2"), "/workspaces/workspace_1/imports/import_2");
  assert.equal(downloadHref("acme", "export_2"), "/acme/settings/export/export_2/download");
});

test("sizes are said in binary units, as the limits are", () => {
  assert.equal(formatBytes(0), "0 bytes");
  assert.equal(formatBytes(1), "1 byte");
  assert.equal(formatBytes(1023), "1023 bytes");
  assert.equal(formatBytes(1024), "1 KB");
  assert.equal(formatBytes(1536), "1.5 KB");
  assert.equal(formatBytes(12.34 * 1024 * 1024), "12 MB");
  assert.equal(formatBytes(1024 * 1024 - 1), "1 MB");
  assert.equal(formatBytes(IMPORT_MAX_BYTES), "1 GB");
  assert.equal(formatBytes(-1), "—");
  assert.equal(formatBytes(Number.NaN), "—");
});

test("counts are grouped, and their nouns agree", () => {
  assert.equal(plural(1, "row"), "1 row");
  assert.equal(plural(0, "row"), "0 rows");
  assert.equal(plural(12345, "row"), "12,345 rows");
});

test("an export's state, progress and whether it can be downloaded", () => {
  const later = "2026-12-17T12:00:00Z";
  const ready = { state: "ready" as const, expires_at: later };
  assert.equal(downloadable(ready, now), true);
  assert.equal(exportStateLabel(ready, now), "Ready");
  assert.equal(exportTone(ready, now), "success");
  // Past its time, a ready export is expired, whatever its state says yet.
  const past = { state: "ready" as const, expires_at: "2026-12-01T00:00:00Z" };
  assert.equal(downloadable(past, now), false);
  assert.equal(exportStateLabel(past, now), "Expired");
  assert.equal(exportTone(past, now), "quiet");
  assert.equal(downloadable({ state: "building", expires_at: later }, now), false);
  assert.equal(exportTone({ state: "failed", expires_at: null }, now), "failed");
  assert.equal(exportTone({ state: "queued", expires_at: null }, now), "working");

  assert.equal(exportProgress({ state: "queued", progress: { kinds: 0, total: 0, rows: 0 } }), "Waiting to start");
  assert.equal(
    exportProgress({ state: "building", progress: { kinds: 3, total: 12, rows: 1204 } }),
    "3 of 12 kinds · 1,204 rows written",
  );
  assert.equal(
    exportProgress({ state: "building", progress: { kinds: 0, total: 0, rows: 0 } }),
    "Starting · 0 rows written",
  );
  assert.equal(exportPercent({ state: "building", progress: { kinds: 3, total: 12, rows: 0 } }), 25);
  assert.equal(exportPercent({ state: "building", progress: { kinds: 0, total: 0, rows: 0 } }), null);
  assert.equal(exportPercent({ state: "queued", progress: { kinds: 0, total: 12, rows: 0 } }), null);
});

test("one export is made at a time: the queued or building one", () => {
  assert.equal(exportBusy({ state: "queued" }), true);
  assert.equal(exportBusy({ state: "ready" }), false);
  const list = [
    { id: "a", state: "ready" as const },
    { id: "b", state: "building" as const },
  ];
  assert.equal(exportUnderWay(list)?.id, "b");
  assert.equal(exportUnderWay([{ id: "a", state: "failed" as const }]), undefined);
});

test("an import's states: which it works on alone, which hold others back, and how each is said", () => {
  const all: ImportState[] = [
    "uploading",
    "checking",
    "checked",
    "applying",
    "applied",
    "undoing",
    "undone",
    "failed",
    "discarded",
  ];
  assert.deepEqual(
    all.filter((state) => importWorking({ state })),
    ["checking", "applying", "undoing"],
  );
  assert.deepEqual(
    all.filter((state) => importUnderWay({ state })),
    ["uploading", "checking", "checked", "applying", "undoing"],
  );
  for (const state of all) {
    assert.notEqual(importStateLabel({ state }), state, `${state} is said in words`);
  }
  assert.equal(importTone({ state: "failed" }), "failed");
  assert.equal(importTone({ state: "applied" }), "success");
  assert.equal(importTone({ state: "undone" }), "quiet");
  assert.equal(importTone({ state: "checking" }), "working");
});

test("an import's counts are what it did once it's been applied, even in part", () => {
  assert.equal(importApplied({ state: "checked", phase: null }), false);
  assert.equal(importApplied({ state: "applied", phase: null }), true);
  assert.equal(importApplied({ state: "failed", phase: "apply" }), true);
  assert.equal(importApplied({ state: "failed", phase: "check" }), false);
  assert.equal(importHasResults({ state: "checked", checked_at: "2026-12-10T12:00:00Z" }), true);
  assert.equal(importHasResults({ state: "failed", checked_at: null }), false);
  assert.equal(importHasResults({ state: "discarded", checked_at: "2026-12-10T12:00:00Z" }), false);
});

test("the page keeps refreshing only while something is being made or worked on", () => {
  assert.equal(keepsRefreshing([{ state: "ready" }], [{ state: "checked" }]), false);
  assert.equal(keepsRefreshing([{ state: "building" }], []), true);
  assert.equal(keepsRefreshing([], [{ state: "applying" }]), true);
  // An upload is the browser's own doing: it doesn't need the server asked again.
  assert.equal(keepsRefreshing([], [{ state: "uploading" }]), false);
});

test("a dry run's totals count only the kinds imported, grouped by part in the archive's order", () => {
  const kinds = [
    kind({ part: "tenants", kind: "teams", rows: 4, create: 2, update: 1, unchanged: 1 }),
    kind({ part: "webhooks", kind: "webhooks", rows: 3, create: 1, skip: 1, invalid: 1 }),
    kind({ part: "tenants", kind: "domains", rows: 2, unchanged: 2 }),
    kind({ part: "identity", kind: "sessions", rows: 9, imported: false, note: "Sessions belong to people." }),
  ];
  assert.deepEqual(importTotals(kinds), { rows: 9, create: 3, update: 1, unchanged: 3, skip: 1, invalid: 1 });
  assert.deepEqual(
    kindsByPart(kinds).map((p) => [p.part, p.kinds.map((k) => k.kind)]),
    [
      ["tenants", ["teams", "domains"]],
      ["webhooks", ["webhooks"]],
      ["identity", ["sessions"]],
    ],
  );
  assert.equal(partLabel("installed_apps"), "Installed apps");
});

test("applying is confirmed by what it will create and update, and isn't offered when it changes nothing", () => {
  const zero = { rows: 0, create: 0, update: 0, unchanged: 0, skip: 0, invalid: 0 };
  assert.equal(applySummary({ ...zero, rows: 4, unchanged: 4 }), undefined);
  assert.equal(applySummary({ ...zero, rows: 3, create: 3 }), "This creates 3 records in the workspace.");
  assert.equal(
    applySummary({ ...zero, rows: 5, create: 1, update: 2, invalid: 1, skip: 1 }),
    "This creates 1 record and updates 2 records in the workspace. 2 other rows are left as they are.",
  );
  assert.equal(
    applySummary({ ...zero, rows: 2, update: 1, unchanged: 1 }),
    "This updates 1 record in the workspace. 1 other row is left as it is.",
  );
});

test("a diff's values are said as text", () => {
  assert.equal(diffValue(null), "(none)");
  assert.equal(diffValue(undefined), "(none)");
  assert.equal(diffValue(""), "(empty)");
  assert.equal(diffValue("Sales"), "Sales");
  assert.equal(diffValue(3), "3");
  assert.equal(diffValue(false), "false");
  assert.equal(diffValue(["a", "b"]), '["a","b"]');
});

test("only a .zip of a size an import takes can be chosen", () => {
  assert.equal(unusableArchive({ name: "acme.zip", size: 1024 }), undefined);
  assert.equal(unusableArchive({ name: "ACME.ZIP", size: 1024 }), undefined);
  assert.match(unusableArchive({ name: "acme.tar.gz", size: 1024 }) ?? "", /\.zip/);
  assert.match(unusableArchive({ name: "acme.zip", size: 0 }) ?? "", /empty/);
  assert.match(unusableArchive({ name: "acme.zip", size: IMPORT_MAX_BYTES + 1 }) ?? "", /1 GB/);
  assert.equal(unusableArchive({ name: "acme.zip", size: IMPORT_MAX_BYTES }), undefined);
});

test("the import shown in full is the one asked for, else the newest unless it was discarded", () => {
  const a = `import_${suffix}`;
  const imports = [
    { id: "import_newest", state: "applied" as const },
    { id: "import_older", state: "undone" as const },
  ];
  assert.equal(shownImport(imports, undefined), "import_newest");
  assert.equal(shownImport(imports, a), a);
  assert.equal(shownImport(imports, "../x"), "import_newest");
  assert.equal(shownImport([{ id: "import_gone", state: "discarded" as const }], undefined), undefined);
  assert.equal(shownImport([], undefined), undefined);
});
