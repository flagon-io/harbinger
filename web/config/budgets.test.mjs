import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { gzipSync } from "node:zlib";

import { check, checkApp, measure, readBudgets } from "./budgets.mjs";

const chunk = (seed) => Buffer.from(`console.log(${JSON.stringify(seed.repeat(200))});`);

test("a route's size is its first-load chunks gzipped and added up, each shared chunk read once", () => {
  const files = { "a.js": chunk("a"), "b.js": chunk("b"), "c.js": chunk("c") };
  const reads = [];
  const routes = measure(
    [
      { route: "/", firstLoadChunkPaths: ["a.js", "b.js"] },
      { route: "/x", firstLoadChunkPaths: ["a.js", "c.js"] },
    ],
    (path) => {
      reads.push(path);
      return files[path];
    },
  );
  const gz = (path) => gzipSync(files[path]).length;
  assert.deepEqual(routes, { "/": gz("a.js") + gz("b.js"), "/x": gz("a.js") + gz("c.js") });
  assert.deepEqual(reads, ["a.js", "b.js", "c.js"]);
});

test("stats Next.js no longer writes, or writes differently, fail rather than pass with nothing measured", () => {
  assert.throws(() => measure([], () => Buffer.alloc(0)), /lists no routes/);
  assert.throws(() => measure({}, () => Buffer.alloc(0)), /lists no routes/);
  assert.throws(() => measure([{ route: "/", chunks: [] }], () => Buffer.alloc(0)), /isn't the shape expected/);
});

test("a route within its budget passes, and one over it fails, by its size in kB", () => {
  const { rows, problems } = check({ "/": 200_000, "/big": 300_001 }, { "/": 200, "/big": 300 });
  assert.deepEqual(rows, [
    { route: "/", kb: 200, budget: 200 },
    { route: "/big", kb: 300.001, budget: 300 },
  ]);
  assert.deepEqual(problems, ["/big ships 300.0 kB, over its budget of 300 kB"]);
});

test("a route without a budget fails, and so does a budget for a route that's gone", () => {
  const { problems } = check({ "/": 1000, "/new": 2000 }, { "/": 5, "/old": 5 });
  assert.deepEqual(problems, [
    "/new has no budget: add one to budgets.json (it ships 2.0 kB today)",
    "/old has a budget but no longer exists: remove it from budgets.json",
  ]);
});

test("a budgets file must give every route a positive number of kB", (t) => {
  const app = mkdtempSync(join(tmpdir(), "budgets-"));
  t.after(() => rmSync(app, { recursive: true, force: true }));
  writeFileSync(join(app, "budgets.json"), JSON.stringify({ firstLoadJsGzipKb: { "/": 250 } }));
  assert.deepEqual(readBudgets(app), { "/": 250 });
  writeFileSync(join(app, "budgets.json"), JSON.stringify({ firstLoadJsGzipKb: { "/": "250" } }));
  assert.throws(() => readBudgets(app), /isn't a positive number/);
  writeFileSync(join(app, "budgets.json"), JSON.stringify({ "/": 250 }));
  assert.throws(() => readBudgets(app), /has no firstLoadJsGzipKb/);
});

test("an app checks its build against its budgets, and an unbuilt app fails", (t) => {
  const app = mkdtempSync(join(tmpdir(), "budgets-"));
  t.after(() => rmSync(app, { recursive: true, force: true }));
  assert.match(checkApp(app)[0], /route-bundle-stats\.json is missing: build the app first/);

  mkdirSync(join(app, ".next", "diagnostics"), { recursive: true });
  mkdirSync(join(app, ".next", "static"), { recursive: true });
  writeFileSync(join(app, ".next", "static", "a.js"), chunk("a"));
  writeFileSync(
    join(app, ".next", "diagnostics", "route-bundle-stats.json"),
    JSON.stringify([{ route: "/", firstLoadChunkPaths: [".next/static/a.js"] }]),
  );
  writeFileSync(join(app, "budgets.json"), JSON.stringify({ firstLoadJsGzipKb: { "/": 1 } }));
  t.mock.method(console, "log", () => {});
  assert.deepEqual(checkApp(app), []);
  writeFileSync(join(app, "budgets.json"), JSON.stringify({ firstLoadJsGzipKb: { "/": 0.001 } }));
  assert.match(checkApp(app)[0], /: \/ ships .* kB, over its budget of 0\.001 kB$/);
});
