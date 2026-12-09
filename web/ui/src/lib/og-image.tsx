import { readFile } from "node:fs/promises";

import { ImageResponse } from "next/og";

import { leadLayout, mark, palette } from "@harbinger/ui/lib/brand";
import { clip, ogContentType, ogSize, titleSize } from "@harbinger/ui/lib/og";

export { ogContentType, ogSize };

// A page's Open Graph image: the card a link to it unfurls into. Void ground; the lead lockup, the mark in acid, the one
// accent, standing in for the name's H; the page's section; its title in Big Shoulders capitals; a line on it in
// Schibsted Grotesk; and the site, with the mark again, large and in char, cut off at the right edge. 1200 by 630,
// what every network crops from.
//
// The faces are files in the repository (src/fonts, under the SIL Open Font License), read once per server, never
// fetched as the image renders. ImageResponse runs on the server and ships nothing to the browser.

export interface OgCard {
  /** what the page is called: set in capitals, shrunk to fit as it grows longer */
  title: string;
  /** one line on it: the page's description, cut at a word if it runs past three lines */
  description?: string;
  /** where it sits: the section, set small above the title */
  eyebrow?: string;
  /** the site, at the foot: useharbinger.com, docs.useharbinger.com */
  site: string;
}

let fonts: ReturnType<typeof loadFonts> | undefined;
function loadFonts() {
  // Each file named in full, as new URL(..., import.meta.url), so the build copies exactly these beside the server.
  return Promise.all([
    readFile(new URL("../fonts/big-shoulders-latin-800-normal.woff", import.meta.url)),
    readFile(new URL("../fonts/schibsted-grotesk-latin-400-normal.woff", import.meta.url)),
    readFile(new URL("../fonts/schibsted-grotesk-latin-500-normal.woff", import.meta.url)),
  ]).then(([display, text, textMedium]) => [
    { name: "Big Shoulders", data: display, weight: 800 as const, style: "normal" as const },
    { name: "Schibsted Grotesk", data: text, weight: 400 as const, style: "normal" as const },
    { name: "Schibsted Grotesk", data: textMedium, weight: 500 as const, style: "normal" as const },
  ]);
}

function Mark({ size, fill }: { size: number; fill: string }) {
  return (
    <svg width={size} height={(size * mark.height) / mark.width} viewBox={`0 0 ${mark.width} ${mark.height}`}>
      <path d={mark.d} fill={fill} />
    </svg>
  );
}

const wordmarkSize = 46;
// The lead lockup, as Wordmark's lead sets it, in pixels: the face's cap height is 0.8 of its em. The mark's box runs
// out to the blade's point, so the name starts back under it, where the hidden H's margin puts the A in the page.
const cap = 0.8 * wordmarkSize;
const lead = leadLayout();
const markWidth = lead.markWidth * cap;
const wordGap = (lead.aOrigin - lead.markWidth) * cap;
// How far the name's line box (at a line height of 1) reaches below its baseline, in ems of Big Shoulders: the mark
// stands on the box's bottom, so it's raised by this much to stand on the baseline, as Wordmark sets it. Measured from
// the rendered card (og-image.test.ts checks the two bottoms meet).
const belowBaseline = 0.11;

export async function ogImage({ title, description, eyebrow, site }: OgCard): Promise<ImageResponse> {
  fonts ??= loadFonts();
  const text = "Schibsted Grotesk";
  return new ImageResponse(
    <div
      style={{
        position: "relative",
        display: "flex",
        flexDirection: "column",
        width: "100%",
        height: "100%",
        padding: "64px 72px",
        background: palette.void,
        color: palette.bone,
        fontFamily: text,
      }}
    >
      <div style={{ position: "absolute", right: -150, bottom: -70, display: "flex" }}>
        <Mark size={640} fill={palette.char} />
      </div>
      {/* The lead lockup, as Wordmark's lead sets it: the mark 1.3 cap heights tall, standing in for the name's H on its
          baseline, and the name's A, tucked under the blade, where the face would set it after an H. The card is an
          image, its name said by its alt text, so the H is simply not drawn. */}
      <div style={{ display: "flex", alignItems: "flex-end" }}>
        <div style={{ display: "flex", marginRight: wordGap, marginBottom: belowBaseline * wordmarkSize }}>
          <Mark size={markWidth} fill={palette.acid} />
        </div>
        <div
          style={{
            fontFamily: "Big Shoulders",
            fontWeight: 800,
            fontSize: wordmarkSize,
            lineHeight: 1,
            letterSpacing: wordmarkSize * 0.025,
          }}
        >
          ARBINGER
        </div>
      </div>
      <div style={{ display: "flex", flexDirection: "column", flexGrow: 1, justifyContent: "center", maxWidth: 940 }}>
        {eyebrow && (
          <div
            style={{
              fontSize: 26,
              fontWeight: 500,
              letterSpacing: 4,
              textTransform: "uppercase",
              color: palette.ash,
              marginBottom: 14,
            }}
          >
            {eyebrow}
          </div>
        )}
        <div
          style={{
            fontFamily: "Big Shoulders",
            fontWeight: 800,
            fontSize: titleSize(title),
            lineHeight: 0.92,
            textTransform: "uppercase",
          }}
        >
          {clip(title, 90)}
        </div>
        {description && (
          <div style={{ marginTop: 26, fontSize: 30, lineHeight: 1.4, color: palette.ash, maxWidth: 880 }}>
            {clip(description, 170)}
          </div>
        )}
      </div>
      <div style={{ display: "flex", fontSize: 26, fontWeight: 500, color: palette.ash }}>{site}</div>
    </div>,
    { ...ogSize, fonts: await fonts },
  );
}
