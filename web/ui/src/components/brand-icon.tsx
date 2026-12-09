import { ImageResponse } from "next/og";

import { iconLayout, mark, markColors } from "@harbinger/ui/lib/brand";

// The app icon as a PNG at size by size, for where an SVG won't do: the bone mark on a void tile, in every theme, since
// these are shown on whatever a home screen or launcher puts behind them.
//
// - rounded: the tile with its corners (the manifest's ordinary icons).
// - square: opaque to the edges, for iOS, which rounds the corners itself and fills transparent ones with black.
// - maskable: opaque too, for platforms that crop the icon to their own shape, with the mark kept well inside the
//   middle 80% the crop never reaches.
export function brandIcon(size: number, shape: "rounded" | "square" | "maskable" = "rounded") {
  const { tile, mark: fill } = markColors;
  const { scale, x, y, radius } = iconLayout(size, shape === "maskable" ? 0.27 : 0.2);
  return new ImageResponse(
    <div style={{ display: "flex", width: "100%", height: "100%", background: "transparent" }}>
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
        <rect width={size} height={size} rx={shape === "rounded" ? radius : 0} fill={tile} />
        <path transform={`translate(${x} ${y}) scale(${scale})`} d={mark.d} fill={fill} />
      </svg>
    </div>,
    { width: size, height: size },
  );
}
