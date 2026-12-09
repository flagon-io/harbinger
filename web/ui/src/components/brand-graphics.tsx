import type { ReactNode } from "react";

import { brandModule } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

// The brand's graphics built from the module, a square as wide as the mark's stem (lib/brand's brandModule): one module,
// four framing a hero, and the signal. Marketing and print only; the signed-in app stays plain. Each is decoration,
// hidden from assistive technology, in the mark's color (--mark: a graphic's 3:1 on every surface, so Acid on void and
// its deep shade on bone, where Acid itself is about 1.2:1), never a color of its own. The docs' Brand section says how
// they're used.

/** One module: a square in the mark's color, 18 pixels by default (`className` sizes it). */
export function Module({ className }: { className?: string }) {
  return <span aria-hidden className={cn("bg-mark block size-4.5 shrink-0", className)} />;
}

const corner = "size-2.5 md:size-3.5 lg:size-4.5";

/**
 * Four modules framing their positioned parent, inset from its edges: 10 pixels square 12 in on a phone, 18 square 40
 * in from lg up. Between the bottom two, the corner's metadata, `start` and `end`: short lines of fact in the mono
 * face's small capitals, muted. The parent keeps its content clear of them (its padding).
 */
export function ModuleCorners({ start, end, className }: { start?: ReactNode; end?: ReactNode; className?: string }) {
  return (
    <div
      className={cn(
        "pointer-events-none absolute inset-3 flex flex-col justify-between md:inset-6 lg:inset-10",
        className,
      )}
    >
      <div className="flex justify-between">
        <Module className={corner} />
        <Module className={corner} />
      </div>
      <div className="flex items-end justify-between gap-3 md:gap-4">
        <Module className={corner} />
        {(start || end) && (
          <div className="text-muted-foreground pointer-events-auto flex min-w-0 flex-1 flex-wrap justify-between gap-x-6 gap-y-1 font-mono text-xs/none tracking-wider uppercase">
            <p>{start}</p>
            <p>{end}</p>
          </div>
        )}
        <Module className={corner} />
      </div>
    </div>
  );
}

const m = brandModule.side;

/**
 * The signal's rings, in the module's units around the one at its middle: spreading out, each thinner and fainter than
 * the last, the innermost in the mark's color. Their widths are pixels, whatever size the signal's drawn at.
 */
export const signalRings = [
  { half: 1.5 * m, width: 2.5, className: "stroke-mark" },
  { half: 3 * m, width: 2, className: "stroke-muted-foreground/50" },
  { half: 5 * m, width: 1.5, className: "stroke-muted-foreground/30" },
  { half: 8 * m, width: 1, className: "stroke-muted-foreground/15" },
] as const;

const reach = signalRings.at(-1)!.half + 1;

/**
 * The signal: one module with four square rings spreading out from it, a flare going up. A hero's background graphic,
 * square, sized by `className`; static.
 */
export function Signal({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden
      focusable="false"
      viewBox={`${-reach} ${-reach} ${2 * reach} ${2 * reach}`}
      fill="none"
      className={cn("pointer-events-none", className)}
    >
      <rect x={-m / 2} y={-m / 2} width={m} height={m} className="fill-mark" />
      {signalRings.map((ring) => (
        <rect
          key={ring.half}
          x={-ring.half}
          y={-ring.half}
          width={2 * ring.half}
          height={2 * ring.half}
          strokeWidth={ring.width}
          vectorEffect="non-scaling-stroke"
          className={ring.className}
        />
      ))}
    </svg>
  );
}
