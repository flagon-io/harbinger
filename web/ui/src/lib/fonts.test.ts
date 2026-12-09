// The faces and where each may go: Flare's three loaded into the variables its file (themes/flare.css) reads, the
// structure reading each brand's faces through its tokens, and the loud face kept off the reading surfaces (the docs,
// the app), whose titles are calm (type-heading).
import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const repo = fileURLToPath(new URL("../../../../", import.meta.url));
const fonts = readFileSync(new URL("./fonts.ts", import.meta.url), "utf8");
const css = readFileSync(new URL("../styles/globals.css", import.meta.url), "utf8");
const flare = readFileSync(new URL("../themes/flare.css", import.meta.url), "utf8");

test("fonts.ts loads Flare's three faces into the variables flare.css reads", () => {
  for (const [face, variable, token] of [
    ["Schibsted_Grotesk", "--font-flare-sans", "--face-sans"],
    ["Big_Shoulders", "--font-flare-display", "--face-display"],
    ["Azeret_Mono", "--font-flare-mono", "--face-mono"],
  ]) {
    assert.match(fonts, new RegExp(`${face}\\(\\{[^}]*variable: "${variable}"`), `${face} into ${variable}`);
    assert.match(flare, new RegExp(`${token}: var\\(${variable}\\)`), `${token} is ${variable}`);
  }
});

test("the two kinds of title are the heading's calm face and the display's capitals", () => {
  const utility = (name: string) => {
    const m = new RegExp(`@utility ${name} \\{([^}]*)\\}`).exec(css);
    assert.ok(m, `globals.css has no ${name}`);
    return m[1];
  };
  assert.match(utility("type-heading"), /font-family: var\(--font-heading\);/);
  assert.match(utility("type-display"), /font-family: var\(--font-display\);/);
  assert.match(utility("type-display"), /text-transform: var\(--display-case\);/);
  for (const face of ["sans", "display", "heading", "mono", "wordmark"]) {
    assert.match(css, new RegExp(`--font-${face}: var\\(--face-${face}\\);`), `font-${face} is the brand's`);
  }
  assert.match(flare, /--display-case: uppercase;/, "Flare's display is in capitals");
  assert.match(flare, /--face-heading: var\(--font-flare-sans\)/, "Flare's heading is in the text's face");
  assert.match(flare, /--face-wordmark: var\(--font-flare-display\)/, "Flare's wordmark is the display face");
});

// Every source file under dir, but for what's generated or installed.
function files(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    if (["node_modules", ".next", "generated"].includes(name)) return [];
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return files(path);
    return /\.(tsx|ts|css|mdx)$/.test(name) ? [path] : [];
  });
}

test("the display face stays off the reading surfaces: the docs, the app and its settings", () => {
  const reading = [
    "web/docs/app",
    "web/docs/components",
    "web/www/app/[workspace]",
    "web/www/app/settings",
    "web/www/app/(auth)",
    "web/www/app/_shell",
  ];
  for (const dir of reading) {
    for (const file of files(join(repo, dir))) {
      if (file.includes(join("components", "brand"))) continue; // the brand's own pages show the wordmark's face
      const source = readFileSync(file, "utf8");
      assert.doesNotMatch(source, /\b(type|font)-display\b|var\(--font-display\)/, `${file} uses the display face`);
    }
  }
});
