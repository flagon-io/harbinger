// The app serves the emails' wordmark (internal/mail), so an install without a site still shows it: the same files
// www serves, byte for byte, so an email looks the same whichever sends it.
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

const web = join(import.meta.dirname, "..", "..");
const app = join(web, "app", "public", "brand", "email");
const www = join(web, "www", "public", "brand", "email");

test("the app's email wordmarks are www's, byte for byte, and the two the emails name", () => {
  const files = readdirSync(app).sort();
  assert.deepEqual(files, ["wordmark-bone-on-void@2x.png", "wordmark-void-on-bone@2x.png"]);
  for (const file of files) {
    assert.ok(readFileSync(join(app, file)).equals(readFileSync(join(www, file))), `${file} differs from www's`);
  }
  // internal/mail names these paths.
  const compose = readFileSync(join(web, "..", "internal", "mail", "compose.go"), "utf8");
  for (const file of files) {
    assert.ok(compose.includes(`"/brand/email/${file}"`), `internal/mail names ${file}`);
  }
});
