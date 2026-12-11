// The docs are drawn as shadcn draws them: a page's eyebrow is one quiet component, and nothing in the docs' own code
// reaches for the brand's old loud pieces (the display face, capitals in the brand's color, the band, the streak).
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { test } from "node:test";

import { renderToStaticMarkup } from "react-dom/server";

import "@harbinger/ui/testing/tsx";

const { Eyebrow } = await import("./eyebrow.tsx");

const root = join(import.meta.dirname, "..", "..");

function sources(dir: string): string[] {
  return readdirSync(join(root, dir), { recursive: true, withFileTypes: true })
    .filter((e) => e.isFile() && /\.tsx?$/.test(e.name) && !e.name.endsWith(".test.ts"))
    .map((e) => join(e.parentPath, e.name));
}

test("an eyebrow is plain small text in the muted color", () => {
  assert.equal(renderToStaticMarkup(Eyebrow({ children: "API" })), '<p class="text-sm text-muted-foreground">API</p>');
});

test("no page or component of the docs draws the display face, the band, the streak, or brand-colored capitals", () => {
  const offenders: string[] = [];
  for (const file of [...sources("app"), ...sources("components"), ...sources("examples")]) {
    const text = readFileSync(file, "utf8");
    if (/\b(type-display|font-display|leading-display|band-field|bg-band|text-band|streak)\b/.test(text)) {
      offenders.push(`${file}: a removed utility`);
    }
    if (/components\/cta\b|\bcta\(/.test(text)) offenders.push(`${file}: cta`);
    if (/text-brand[^"]*uppercase|uppercase[^"]*text-brand/.test(text)) offenders.push(`${file}: a brand eyebrow`);
  }
  assert.deepEqual(offenders, []);
});
