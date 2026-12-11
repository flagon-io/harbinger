// Writes every icon file Harbinger serves from the shapes in src/lib/icons.ts, so none is ever exported by hand:
//
//   node web/ui/scripts/icons.ts           write them (make icons, part of make generate)
//   node web/ui/scripts/icons.ts --check   fail if any isn't what the shapes draw now (make generate-check)
//
// Each site gets the favicon as an SVG that follows the system's theme (app/icon.svg) and as favicon.ico for what
// reads no SVG; the home screen's icon for iOS (app/apple-icon.png); and the manifest's icons (public/icons/). The API
// serves the same three, and its MCP page embeds the same favicon, from internal/brand; brand/ keeps the app icon and the
// favicon as files to download. The emails'
// wordmark (www's and the app's public/brand/email) is brand/'s lockup on the email's card, drawn the same way.
//
// PNGs are rendered by next/og, the renderer the sites already ship (Satori and resvg, in WebAssembly), so the same
// shapes come out byte for byte the same on every machine.
import { readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

import { ImageResponse } from "next/og.js";

import { pageColors, palette } from "../src/lib/brand.ts";
import { appIcon, favicon, svgDataUrl, type IconShape } from "../src/lib/icons.ts";

const repo = new URL("../../../", import.meta.url);

/** A PNG of an SVG document, width by height pixels: square unless a height is given. */
async function png(document: string, width: number, height = width): Promise<Buffer> {
  const element = { type: "img", props: { src: svgDataUrl(document), width, height } };
  // ImageResponse's types want a React element; the plain object is what JSX would have made.
  const image = new ImageResponse(element as unknown as React.ReactElement, { width, height });
  return Buffer.from(await image.arrayBuffer());
}

/**
 * The emails' wordmark in each scheme, as the product's header sets it: the mark in the brand's green (--mark: Acid's
 * deep shade in light, Acid in dark), the name in the text's color, on the email's card (internal/mail's email.tmpl,
 * whose test checks the ground is the card's color there).
 */
const emailWordmarkColors = {
  light: { ground: pageColors.light, name: "#0a0a0a", mark: palette.acidDeep },
  dark: { ground: "#171717", name: "#fafafa", mark: palette.acid },
} as const;

/**
 * The emails' wordmark (internal/mail, wordmark, which shows it at 226 by 40): brand/'s lockup, as wide as the image
 * less a margin of four pixels either side and centered on its height, on a ground of its own so it reads whatever a
 * client does to the colors around it: the light card's or the dark one's. Drawn at scale times that size.
 */
function emailWordmark(scheme: keyof typeof emailWordmarkColors, scale: number): Promise<Buffer> {
  const lockup = readFileSync(new URL("brand/harbinger-lockup-void.svg", repo), "utf8");
  const [, box, drawn] = /viewBox="([^"]+)".*?<\/title>(.*)<\/svg>/s.exec(lockup)!;
  const { ground, name, mark } = emailWordmarkColors[scheme];
  // The lockup's first path is the mark, the second the name.
  let path = 0;
  const body = drawn.replace(/fill="[^"]+"/g, () => `fill="${path++ === 0 ? mark : name}"`);
  const [minX, minY, w, h] = box.split(" ").map(Number);
  const [width, height, margin] = [226 * scale, 40 * scale, 4 * scale];
  const fit = (width - 2 * margin) / w;
  const top = (height - h * fit) / 2;
  const document =
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${width} ${height}">` +
    `<rect width="${width}" height="${height}" fill="${ground}"/>` +
    `<g transform="translate(${margin} ${top}) scale(${fit}) translate(${-minX} ${-minY})">${body}</g></svg>`;
  return png(document, width, height);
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
  "internal/brand/favicon.svg": () => favicon(),
  "internal/brand/favicon.ico": faviconIco,
  "internal/brand/apple-touch-icon.png": appPng(180, "square"),
  "web/www/public/brand/email/wordmark-light.png": () => emailWordmark("light", 1),
  "web/www/public/brand/email/wordmark-dark.png": () => emailWordmark("dark", 1),
};
// The ones the emails name, which www and the app both serve, so an install without a site still shows them.
for (const app of ["www", "app"]) {
  Object.assign(files, {
    [`web/${app}/public/brand/email/wordmark-light@2x.png`]: () => emailWordmark("light", 2),
    [`web/${app}/public/brand/email/wordmark-dark@2x.png`]: () => emailWordmark("dark", 2),
  });
}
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
// The operators' console: a tab's and a bookmark's icons, and no manifest's, since it's nothing to install.
Object.assign(files, {
  "web/sudo/app/icon.svg": () => favicon(),
  "web/sudo/app/favicon.ico": faviconIco,
  "web/sudo/app/apple-icon.png": appPng(180, "square"),
});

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
