import { iconLayout, mark, markColors } from "@harbinger/ui/lib/brand";

// The app icon as brandIcon draws it: the bone mark on a void tile. brandIcon itself renders a PNG on the server; this
// draws the same shapes from the same numbers.
export default function BrandIconDemo() {
  const { scale, x, y, radius } = iconLayout(96);
  return (
    <svg width={96} height={96} viewBox="0 0 96 96" role="img" aria-label="Harbinger">
      <rect width={96} height={96} rx={radius} fill={markColors.tile} />
      <path transform={`translate(${x} ${y}) scale(${scale})`} d={mark.d} fill={markColors.mark} />
    </svg>
  );
}
