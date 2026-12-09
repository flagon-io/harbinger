// Writes every icon file Harbinger serves from the shapes in src/lib/icons.ts, so none is ever exported by hand:
//
//   node web/ui/scripts/icons.ts           write them (make icons, part of make generate)
//   node web/ui/scripts/icons.ts --check   fail if any isn't what the shapes draw now (make generate-check)
//
// Each site gets the favicon as an SVG that follows the system's theme (app/icon.svg) and as favicon.ico for what
// reads no SVG; the home screen's icon for iOS (app/apple-icon.png); and the manifest's icons (public/icons/). The MCP
// page embeds the same favicon, and brand/ keeps the app icon and the favicon as files to download.
//
// PNGs are rendered by next/og, the renderer the sites already ship (Satori and resvg, in WebAssembly), so the same
// shapes come out byte for byte the same on every machine.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { ImageResponse } from "next/og.js";

import { appIcon, favicon, svgDataUrl, type IconShape } from "../src/lib/icons.ts";

const repo = new URL("../../../", import.meta.url);

/** A PNG of an SVG document, size pixels square. */
async function png(document: string, size: number): Promise<Buffer> {
  const element = { type: "img", props: { src: svgDataUrl(document), width: size, height: size } };
  // ImageResponse's types want a React element; the plain object is what JSX would have made.
  const image = new ImageResponse(element as unknown as React.ReactElement, { width: size, height: size });
  return Buffer.from(await image.arrayBuffer());
}

/**
 * An ICO of PNGs, each square, largest last. Every browser and Windows since Vista read a PNG inside an ICO, which
 * keeps each size exactly as rendered, its transparency too.
 */
function ico(images: { size: number; data: Buffer }[]): Buffer {
  const header = Buffer.alloc(6 + 16 * images.length);
  header.writeUInt16LE(0, 0);
  header.writeUInt16LE(1, 2); // an icon
  header.writeUInt16LE(images.length, 4);
  let offset = header.length;
  images.forEach(({ size, data }, i) => {
    const entry = 6 + 16 * i;
    header.writeUInt8(size >= 256 ? 0 : size, entry);
    header.writeUInt8(size >= 256 ? 0 : size, entry + 1);
    header.writeUInt8(0, entry + 2); // no palette
    header.writeUInt8(0, entry + 3);
    header.writeUInt16LE(1, entry + 4); // planes
    header.writeUInt16LE(32, entry + 6); // bits per pixel
    header.writeUInt32LE(data.length, entry + 8);
    header.writeUInt32LE(offset, entry + 12);
    offset += data.length;
  });
  return Buffer.concat([header, ...images.map((i) => i.data)]);
}

const appPng = (size: number, shape: IconShape) => () => png(appIcon(size, shape), size);

// favicon.ico: the hinted favicon at 16 and, doubled, at 32 (a tab on a high-density screen), as it is in a light
// theme, since an ICO can't follow one; at 48 (a shortcut, a pinned site), the app icon.
const faviconIco = async () =>
  ico([
    { size: 16, data: await png(favicon("light"), 16) },
    { size: 32, data: await png(favicon("light"), 32) },
    { size: 48, data: await png(appIcon(48), 48) },
  ]);

const files: Record<string, () => string | Promise<Buffer>> = {
  "brand/harbinger-app-icon.svg": () => appIcon(1024, "rounded", "Harbinger"),
  "brand/harbinger-favicon.svg": () => favicon(),
  "internal/mcp/favicon.svg": () => favicon(),
};
for (const app of ["www", "app", "docs"]) {
  Object.assign(files, {
    [`web/${app}/app/icon.svg`]: () => favicon(),
    [`web/${app}/app/favicon.ico`]: faviconIco,
    [`web/${app}/app/apple-icon.png`]: appPng(180, "square"),
    [`web/${app}/public/icons/192.png`]: appPng(192, "rounded"),
    [`web/${app}/public/icons/512.png`]: appPng(512, "rounded"),
    [`web/${app}/public/icons/maskable-512.png`]: appPng(512, "maskable"),
  });
}

const check = process.argv.includes("--check");
const stale: string[] = [];
for (const [path, make] of Object.entries(files)) {
  const made = await make();
  const bytes = typeof made === "string" ? Buffer.from(made) : made;
  const file = fileURLToPath(new URL(path, repo));
  let current: Buffer | undefined;
  try {
    current = readFileSync(file);
  } catch {
    current = undefined;
  }
  if (current?.equals(bytes)) continue;
  if (check) stale.push(path);
  else {
    writeFileSync(file, bytes);
    console.log(`wrote ${path}`);
  }
}
if (stale.length > 0) {
  console.error(`not what web/ui/src/lib/icons.ts draws (run make icons):\n  ${stale.join("\n  ")}`);
  process.exit(1);
}
