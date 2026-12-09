// Which docs pages have gone stale today: reviewed longer ago than their kind allows (lib/freshness.ts). A stale page
// never fails a change; the weekly docs-freshness workflow runs this with --json and opens an issue for each page's
// owner. Without --json it lists them for people (make stale-docs). It always exits 0 unless it can't read the pages.
import { readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative } from "node:path";
import { fileURLToPath } from "node:url";

import { staleness } from "../lib/freshness.ts";
import { frontmatter, pageUrl } from "../lib/links.ts";
import { contentRoots } from "../lib/repo-docs.ts";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..", "..");

function walk(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

const today = new Date();
const stale = contentRoots
  .flatMap((root) => walk(join(repo, root)).map((file) => ({ root, file })))
  .filter(({ file }) => /\.mdx?$/.test(file))
  .sort((a, b) => a.file.localeCompare(b.file))
  .flatMap(({ root, file }) => {
    const rel = relative(join(repo, root), file).replaceAll("\\", "/");
    const { data } = frontmatter(readFileSync(file, "utf8"));
    const result = staleness(data, today);
    if (!result.stale) return [];
    return [
      {
        file: `${root}/${rel}`,
        url: pageUrl(rel),
        title: data.title ?? rel,
        kind: data.kind,
        owner: data.owner,
        reviewed: data.reviewed,
        due: result.due,
        months: result.months,
      },
    ];
  });

if (process.argv.includes("--json")) {
  console.log(JSON.stringify(stale));
} else if (stale.length === 0) {
  console.log("No docs page is past its review window.");
} else {
  for (const p of stale) {
    console.log(`${p.file}: ${p.kind}, last reviewed ${p.reviewed}, stale since ${p.due} (owner ${p.owner})`);
  }
}
