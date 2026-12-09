// Who wrote each docs page and who last changed it, from git, into .page-history.json, which lib/page-history.ts
// reads, keyed by each page's file from the repository's root: content/docs's, and the team's docs in docs/. Run where
// git and the whole history are: before `next dev`, `next build` and the typecheck, and in CI on a full clone before
// the image is built. Where git can't say (no repository, as inside the Docker build, or a shallow clone, whose one
// commit would claim every page), it leaves the file as it is, or writes an empty one if there's none, so the build
// never fails for want of history. Each change carries its commit, for a link to it and its subject, and its author's
// GitHub username where GitHub can say (lib/git-history.ts), for a link to their profile.
import { execFileSync } from "node:child_process";
import { existsSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { credited, LOG_FORMAT, loginFinder, parseLog } from "../lib/git-history.ts";
import { contentRoots } from "../lib/repo-docs.ts";

const app = join(dirname(fileURLToPath(import.meta.url)), "..");
const out = join(app, ".page-history.json");

function git(...args) {
  return execFileSync("git", ["-C", app, ...args], { encoding: "utf8", stdio: ["ignore", "pipe", "ignore"] });
}

function keep(reason) {
  if (!existsSync(out)) writeFileSync(out, "{}\n");
  console.log(`page history: ${reason}; kept what was there`);
}

let root;
let files;
try {
  if (git("rev-parse", "--is-shallow-repository").trim() !== "false") {
    keep("a shallow clone");
    process.exit(0);
  }
  root = git("rev-parse", "--show-toplevel").trim();
  files = git("ls-files", "-z", "--full-name", "--", ...contentRoots.map((r) => join(root, r)))
    .split("\0")
    .filter((f) => /\.mdx?$/.test(f));
} catch {
  keep("no git repository");
  process.exit(0);
}

const history = {};
const findLogin = loginFinder();
for (const file of files) {
  // Newest first, followed through renames, so moving a page never makes the mover its writer. An author's email is
  // only how their GitHub account is found: it never reaches the file.
  const log = parseLog(git("log", "--follow", "--no-merges", `--format=${LOG_FORMAT}`, "--", join(root, file)));
  if (log.length === 0) continue; // written but never committed
  history[file] = { created: credited(log.at(-1), findLogin), updated: credited(log[0], findLogin) };
}
writeFileSync(out, `${JSON.stringify(history, null, 2)}\n`);
console.log(`page history: ${Object.keys(history).length} pages`);
