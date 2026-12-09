// JavaScript budgets: what each route of a web app ships to the browser on its first load, compressed, against the
// budget its app checks in (budgets.json beside its package.json). Run after `next build`, as `make budgets` does:
//
//   node web/config/budgets.mjs web/www web/docs
//
// Next.js 16 no longer prints sizes after a build. Turbopack writes each route's first-load chunks to
// .next/diagnostics/route-bundle-stats.json instead; this reads that, gzips each chunk as the server sends it, and
// adds them up. A route over its budget fails, and so does a route without one, or a budget for a route that's gone,
// so the file always says what every route may ship. Dependency-free, so it runs wherever Node does.
import { existsSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { gzipSync } from "node:zlib";

/** Where Turbopack records each route's first-load chunks, relative to an app. */
export const STATS = join(".next", "diagnostics", "route-bundle-stats.json");

/** Where an app keeps its budgets, relative to the app. */
export const BUDGETS = "budgets.json";

/**
 * Each route's first-load JavaScript, gzipped, in bytes, from a build's route-bundle-stats.json. readChunk returns a
 * chunk's bytes, given its path as the stats name it (relative to the app). A chunk shared by several routes is
 * read and compressed once.
 */
export function measure(stats, readChunk) {
  if (!Array.isArray(stats) || stats.length === 0) {
    throw new Error("route-bundle-stats.json lists no routes: has Next.js changed what it writes?");
  }
  const sizes = new Map();
  const gzipped = (path) => {
    if (!sizes.has(path)) sizes.set(path, gzipSync(readChunk(path)).length);
    return sizes.get(path);
  };
  const routes = {};
  for (const entry of stats) {
    if (typeof entry?.route !== "string" || !Array.isArray(entry.firstLoadChunkPaths)) {
      throw new Error("route-bundle-stats.json isn't the shape expected: has Next.js changed what it writes?");
    }
    routes[entry.route] = entry.firstLoadChunkPaths.reduce((sum, path) => sum + gzipped(path), 0);
  }
  return routes;
}

/**
 * Each route's size against its budget, in kB (1,000 bytes). Returns a row for every route, and the problems: a route
 * over its budget, a route with no budget, and a budget for no route.
 */
export function check(measured, budgets) {
  const rows = [];
  const problems = [];
  for (const [route, bytes] of Object.entries(measured).sort(([a], [b]) => a.localeCompare(b))) {
    const kb = bytes / 1000;
    const budget = budgets[route];
    rows.push({ route, kb, budget });
    if (budget === undefined) {
      problems.push(`${route} has no budget: add one to ${BUDGETS} (it ships ${kb.toFixed(1)} kB today)`);
    } else if (kb > budget) {
      problems.push(`${route} ships ${kb.toFixed(1)} kB, over its budget of ${budget} kB`);
    }
  }
  for (const route of Object.keys(budgets)) {
    if (!(route in measured)) problems.push(`${route} has a budget but no longer exists: remove it from ${BUDGETS}`);
  }
  return { rows, problems };
}

/** Reads an app's budgets file: { "firstLoadJsGzipKb": { "<route>": <kB> } }. */
export function readBudgets(app) {
  const file = join(app, BUDGETS);
  const parsed = JSON.parse(readFileSync(file, "utf8"));
  const budgets = parsed?.firstLoadJsGzipKb;
  if (!budgets || typeof budgets !== "object") throw new Error(`${file} has no firstLoadJsGzipKb`);
  for (const [route, kb] of Object.entries(budgets)) {
    if (typeof kb !== "number" || !(kb > 0)) throw new Error(`${file}: ${route}'s budget isn't a positive number`);
  }
  return budgets;
}

/** Checks one built app, printing its routes; returns its problems. */
export function checkApp(app) {
  const stats = join(app, STATS);
  if (!existsSync(stats)) return [`${stats} is missing: build the app first (make build-web)`];
  const measured = measure(JSON.parse(readFileSync(stats, "utf8")), (path) => readFileSync(join(app, path)));
  const { rows, problems } = check(measured, readBudgets(app));
  console.log(`${app}: first-load JavaScript per route, gzipped`);
  for (const { route, kb, budget } of rows) {
    console.log(`  ${route.padEnd(28)} ${kb.toFixed(1).padStart(7)} kB  budget ${budget ?? "none"}`);
  }
  return problems.map((p) => `${app}: ${p}`);
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const apps = process.argv.slice(2);
  if (apps.length === 0) {
    console.error("usage: node web/config/budgets.mjs <app directory>...");
    process.exit(2);
  }
  const problems = apps.flatMap(checkApp);
  if (problems.length > 0) {
    console.error(`\nOver budget, or a budget missing:\n${problems.map((p) => `  ${p}`).join("\n")}`);
    process.exit(1);
  }
}
