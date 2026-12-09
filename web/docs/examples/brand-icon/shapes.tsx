import { mark, markColors } from "@harbinger/ui/lib/brand";

const { tile, letter } = markColors.light;

// The three shapes brandIcon makes, on a checkerboard so what's transparent shows: rounded (the tile with its corners,
// transparent around them), square (opaque to the edges, for launchers that round the corners themselves) and
// maskable (opaque, the letter kept inside the middle 80% a launcher's crop never reaches).
export default function BrandIconShapes() {
  return (
    <div className="flex flex-wrap items-end justify-center gap-8">
      {(["rounded", "square", "maskable"] as const).map((shape) => (
        <figure key={shape} className="flex flex-col items-center gap-2">
          <div className="bg-[repeating-conic-gradient(var(--muted)_0_25%,transparent_0_50%)] bg-size-[16px_16px]">
            <svg width={96} height={96} viewBox="0 0 32 32" aria-hidden>
              {shape === "rounded" ? <rect {...mark.tile} fill={tile} /> : <rect width={32} height={32} fill={tile} />}
              <g transform={shape === "maskable" ? "translate(3.2 3.2) scale(0.8)" : undefined}>
                <path d={mark.letter} fill={letter} />
              </g>
            </svg>
          </div>
          <figcaption className="font-mono text-xs text-muted-foreground">{shape}</figcaption>
        </figure>
      ))}
    </div>
  );
}
