// The faces and where each may go: Flare's three loaded into the variables its file (themes/flare.css) reads, the
// structure reading each brand's faces through its tokens, and the wordmark's face kept to the wordmark, off the
// reading surfaces (the docs, the app, the console), whose titles are the text's face.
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
    ["Big_Shoulders", "--font-flare-wordmark", "--face-wordmark"],
    ["Azeret_Mono", "--font-flare-mono", "--face-mono"],
  ]) {
    assert.match(fonts, new RegExp(`${face}\\(\\{[^}]*variable: "${variable}"`), `${face} into ${variable}`);
    assert.match(flare, new RegExp(`${token}: var\\(${variable}\\)`), `${token} is ${variable}`);
  }
});

test("the structure reads each face from the brand, and the wordmark's face is the wordmark's alone", () => {
  for (const face of ["sans", "mono", "wordmark"]) {
    assert.match(css, new RegExp(`--font-${face}: var\\(--face-${face}\\);`), `font-${face} is the brand's`);
  }
  assert.doesNotMatch(css, /--font-(display|heading):/, "no display or heading face of its own");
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

test("the wordmark's face stays off the reading surfaces: the docs, the app and its settings, and the console", () => {
  const reading = ["web/docs/app", "web/docs/components", "web/app/app", "web/sudo/app"];
  for (const dir of reading) {
    for (const file of files(join(repo, dir))) {
      if (file.includes(join("components", "brand"))) continue; // the brand's own pages show the wordmark's face
      const source = readFileSync(file, "utf8");
      assert.doesNotMatch(
        source,
        /\bfont-wordmark\b|var\(--font-(wordmark|display)\)/,
        `${file} sets text in the wordmark's face`,
      );
    }
  }
});
