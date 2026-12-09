import { ImageResponse } from "next/og";

import { mark, markColors } from "@harbinger/ui/lib/brand";

// The mark as a PNG at size by size, for where an SVG won't do, in the light theme's colors, since these are shown on
// whatever a home screen or launcher puts behind them:
//
// - rounded: the tile with its corners, as the SVG icon draws it (the manifest's ordinary icons).
// - square: opaque to the edges, for iOS, which rounds the corners itself and fills transparent ones with black.
// - maskable: opaque too, for platforms that crop the icon to their own shape, with the letter kept inside the middle
//   80% the crop never reaches.
export function brandIcon(size: number, shape: "rounded" | "square" | "maskable" = "rounded") {
  const { tile, letter } = markColors.light;
  const drawn = shape === "maskable" ? size * 0.8 : size;
  return new ImageResponse(
    <div
      style={{
        display: "flex",
        width: "100%",
        height: "100%",
        alignItems: "center",
        justifyContent: "center",
        background: shape === "rounded" ? "transparent" : tile,
      }}
    >
      <svg width={drawn} height={drawn} viewBox={mark.viewBox}>
        {shape === "rounded" && <rect {...mark.tile} fill={tile} />}
        <path d={mark.letter} fill={letter} />
      </svg>
    </div>,
    { width: size, height: size },
  );
}
