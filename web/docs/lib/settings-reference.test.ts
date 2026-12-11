import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join, relative } from "node:path";
import { test } from "node:test";

// The settings reference (content/docs/get-started/self-hosting/settings.mdx) is the one place every setting is
// described: this keeps it and the code in step. It finds every setting the code reads, the API's (Go) and the web
// apps' (TypeScript), and fails on one the table leaves out, or a row for a setting nothing reads.

const repo = join(import.meta.dirname, "..", "..", "..");
const reference = join(repo, "web", "docs", "content", "docs", "get-started", "self-hosting", "settings.mdx");

// What the code names but nobody running Harbinger sets, each with why.
const notSettings: Record<string, string> = {
  NODE_ENV: "Node's own: the web images set it",
  NEXT_RUNTIME: "Next.js's own",
  SOURCE_MAPS: "a build's, read by next.config as an image is built (web/config/build.sh)",
  HARBINGER_TOKEN: "the reader's own token, in the API reference's examples",
  WWW_URL: "web/config/theme-flash.mjs's, a development script's",
  APP_URL: "web/config/theme-flash.mjs's, a development script's",
  DOCS_URL: "web/config/theme-flash.mjs's, a development script's",
  THEME_FLASH_OUT: "web/config/theme-flash.mjs's, a development script's",
};

// The packages tests alone import, which read the test run's own settings (HARBINGER_TEST_*, CI).
const testOnly = new Set(["internal/databasetest", "internal/storagetest", "services/documents/typeset/typesettest"]);

const skip = new Set(["node_modules", ".next", "generated", "testdata"]);

function* files(dir: string, extensions: RegExp): Generator<string> {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const path = join(dir, entry.name);
    if (entry.isDirectory()) {
      if (!skip.has(entry.name) && !testOnly.has(relative(repo, path).replaceAll("\\", "/"))) {
        yield* files(path, extensions);
      }
    } else if (extensions.test(entry.name) && !/(_test\.go|\.test\.tsx?|\.fixture\.ts)$/.test(entry.name)) {
      yield path;
    }
  }
}

// A setting's name: capitals, digits and underscores, at least one underscore, as a string literal.
const named = /"([A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+)"/g;

/** Every setting the code reads, with where each was found. */
function settingsInCode(): Map<string, string> {
  const found = new Map<string, string>();
  const add = (name: string, path: string) => {
    if (!found.has(name)) found.set(name, relative(repo, path).replaceAll("\\", "/"));
  };
  for (const dir of ["cmd", "internal", "services"]) {
    for (const path of files(join(repo, dir), /\.go$/)) {
      const src = readFileSync(path, "utf8");
      for (const m of src.matchAll(/[Gg]etenv\("([A-Z][A-Z0-9_]*)"\)/g)) add(m[1]!, path);
      for (const m of src.matchAll(named)) add(m[1]!, path);
    }
  }
  // Every service, reached at <NAME>_URL when another process runs it (config.LoadInternal): each directory under
  // services/ but the example, which no environment runs.
  for (const entry of readdirSync(join(repo, "services"), { withFileTypes: true })) {
    if (entry.isDirectory() && entry.name !== "example") {
      add(`${entry.name.toUpperCase()}_URL`, `services/${entry.name}`);
    }
  }
  for (const app of ["www", "app", "docs", "sudo", "config"]) {
    for (const path of files(join(repo, "web", app), /\.(ts|tsx|mjs)$/)) {
      const src = readFileSync(path, "utf8");
      for (const m of src.matchAll(/\benv\.([A-Z][A-Z0-9_]*)\b/g)) add(m[1]!, path);
      for (const m of src.matchAll(/\benv\[\s*"([A-Z][A-Z0-9_]*)"\s*\]/g)) add(m[1]!, path);
      for (const m of src.matchAll(named)) add(m[1]!, path);
    }
  }
  for (const name of Object.keys(notSettings)) found.delete(name);
  return found;
}

/** The settings the reference's table has a row for, in its order. */
function settingsInTable(): string[] {
  return [...readFileSync(reference, "utf8").matchAll(/^\| `([A-Z][A-Z0-9_]*)` +\|/gm)].map((m) => m[1]!);
}

test("the settings reference has a row for every setting the code reads", () => {
  const table = new Set(settingsInTable());
  const missing = [...settingsInCode()]
    .filter(([name]) => !table.has(name))
    .map(([name, where]) => `${name} (${where})`);
  assert.deepEqual(missing, [], "read by the code, but not in the settings reference");
});

test("the settings reference has no row for a setting nothing reads", () => {
  const code = settingsInCode();
  const stale = settingsInTable().filter((name) => !code.has(name));
  assert.deepEqual(stale, [], "in the settings reference, but read by nothing");
});

test("the settings reference names each setting once", () => {
  const rows = settingsInTable();
  assert.ok(rows.length > 20, `found ${rows.length} rows: has the table's shape changed?`);
  assert.deepEqual(
    rows.filter((name, i) => rows.indexOf(name) !== i),
    [],
  );
});

test("a setting the code only names in passing is still found", () => {
  // The finder itself: what it must catch, so a pattern it misses fails here rather than passing silently.
  const code = settingsInCode();
  for (const name of ["APP_ENV", "PORT", "APPS_URL", "API_ORIGIN", "SITE_PUBLIC_URL", "TERMS_OF_SERVICE_URL"]) {
    assert.ok(code.has(name), `${name} wasn't found in the code`);
  }
  for (const name of ["HARBINGER_TEST_DATABASE_URL", "NODE_ENV"]) {
    assert.ok(!code.has(name), `${name} is a test's or a tool's, not a setting`);
  }
});
