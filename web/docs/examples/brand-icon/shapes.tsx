import { iconLayout, mark, markColors } from "@harbinger/ui/lib/brand";

// The three shapes brandIcon makes, on a checkerboard so what's transparent shows: rounded (the tile with its corners,
// transparent around them), square (opaque to the edges, for launchers that round the corners themselves) and
// maskable (opaque, the mark kept well inside the middle 80% a launcher's crop never reaches).
export default function BrandIconShapes() {
  return (
    <div className="flex flex-wrap items-end justify-center gap-8">
      {(["rounded", "square", "maskable"] as const).map((shape) => {
        const { scale, x, y, radius } = iconLayout(96, shape === "maskable" ? 0.27 : 0.2);
        return (
          <figure key={shape} className="flex flex-col items-center gap-2">
            <div className="bg-[repeating-conic-gradient(var(--muted)_0_25%,transparent_0_50%)] bg-size-[16px_16px]">
              <svg width={96} height={96} viewBox="0 0 96 96" aria-hidden>
                <rect width={96} height={96} rx={shape === "rounded" ? radius : 0} fill={markColors.tile} />
                <path transform={`translate(${x} ${y}) scale(${scale})`} d={mark.d} fill={markColors.mark} />
              </svg>
            </div>
            <figcaption className="font-mono text-xs text-muted-foreground">{shape}</figcaption>
          </figure>
        );
      })}
    </div>
  );
}
