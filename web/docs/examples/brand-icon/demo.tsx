import { mark, markColors } from "@harbinger/ui/lib/brand";

// The mark as brandIcon draws it, in the light theme's colors. brandIcon itself renders a PNG on the server; this
// draws the same shapes from the same numbers.
export default function BrandIconDemo() {
  const { tile, letter } = markColors.light;
  return (
    <svg width={96} height={96} viewBox={mark.viewBox} role="img" aria-label="Harbinger">
      <rect {...mark.tile} fill={tile} />
      <path d={mark.letter} fill={letter} />
    </svg>
  );
}
