// sourcemaps.sh runs only in the image's build, and only with a key does it read past its first lines, so a mistake
// there showed only on main, where the key is. These read all of it, here, without building anything.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("./sourcemaps.sh", import.meta.url));

function run(args: string[], env: Record<string, string>) {
  return spawnSync("bash", args, { env: { PATH: process.env.PATH ?? "", ...env }, encoding: "utf8" });
}

test("the whole script parses, the part that runs with a key included", () => {
  const { status, stderr } = run(["-n", script], {});
  assert.equal(status, 0, stderr);
});

test("with a key, a missing setting stops it before it builds, naming the setting", () => {
  const project = run([script, "www"], { POSTHOG_CLI_API_KEY: "test-key" });
  assert.equal(project.status, 1);
  assert.match(project.stderr, /POSTHOG_CLI_PROJECT_ID is not set/);
  assert.doesNotMatch(project.stderr, /test-key/);

  const host = run([script, "www"], { POSTHOG_CLI_API_KEY: "test-key", POSTHOG_CLI_PROJECT_ID: "1" });
  assert.equal(host.status, 1);
  assert.match(host.stderr, /POSTHOG_CLI_HOST is not set/);
});
