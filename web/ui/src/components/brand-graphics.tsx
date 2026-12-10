import { brandModule, mark } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

// The brand's graphics built from the module, a square as wide as the mark's stem (lib/brand's brandModule): one module,
// four framing a hero, and the signal, which may raise the scythe. Marketing and print only; the signed-in app stays
// plain. Each is decoration, hidden from assistive technology, in the mark's color (--mark: a graphic's 3:1 on every
// surface, so Acid on void and its deep shade on bone, where Acid itself is about 1.2:1), never a color of its own. The
// docs' Brand section says how they're used.

/** One module: a square in the mark's color, 18 pixels by default (`className` sizes it). */
export function Module({ className }: { className?: string }) {
  return <span aria-hidden className={cn("bg-mark block size-4.5 shrink-0", className)} />;
}

const corner = "size-2.5 md:size-3.5 lg:size-4.5";

/**
 * Four modules framing their positioned parent, inset from its edges: 10 pixels square 12 in on a phone, 18 square 40
 * in from lg up. The parent keeps its content clear of them (its padding).
 */
export function ModuleCorners({ className }: { className?: string }) {
  return (
    <div
      aria-hidden
      className={cn(
        "pointer-events-none absolute inset-3 flex flex-col justify-between md:inset-6 lg:inset-10",
        className,
      )}
    >
      <div className="flex justify-between">
        <Module className={corner} />
        <Module className={corner} />
      </div>
      <div className="flex justify-between">
        <Module className={corner} />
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

const round = (n: number) => Math.round(n * 10) / 10;

/**
 * The scythe's measures, in the signal's units (the module is 18, the y axis down), laid on the streak's arc: the snath
 * rises from the module up and to the right, as the streak's tail did, and the blade comes off its top end at an elbow,
 * as a real scythe's is hafted, then curves out along its own crescent to crest and hook down where the streak did.
 *
 * - snath: the handle, one module thick, a curve from its foot, `foot` out from the module's middle at `rise` degrees
 *   above level, to its top end at `top`, arriving at `arrive` degrees, so it bends toward the blade as it rises.
 * - blade: the mark's own blade (its heel, crescent, nick and hook), cut from the mark where it leaves the left stem, at
 *   `scale` times the mark, so the snath is two thirds of the blade's stem: a handle is slighter than the blade's root.
 *   Its heel lies along the snath's blade side, `above` short of the snath's top, as the mark's heel lies along its stem
 *   under the stem's top; and it's turned so it leaves the snath at `elbow` degrees, opened from the mark's own angle
 *   between stem and blade (about 63) toward a real scythe's right angle.
 * - nibs: the two grips, standing off the snath's back, half a module thick and `reach` long, at fractions of its length.
 */
export const scytheMeasures = {
  snath: { foot: 16, rise: 52, top: { x: 115, y: -166 }, arrive: 60 },
  blade: { scale: 2.25, above: m / 2, elbow: 72 },
  nibs: { reach: 20, thick: m / 2, at: [0.3, 0.62] },
} as const;

const { snath, blade, nibs } = scytheMeasures;

type Point = { x: number; y: number };
const radians = (degrees: number) => (degrees * Math.PI) / 180;
/** The unit vector heading `degrees` above level (counterclockwise from the right, with y down). */
const direction = (degrees: number): Point => ({ x: Math.cos(radians(degrees)), y: -Math.sin(radians(degrees)) });

// The snath's middle line, one quadratic curve: from the foot along `rise`, into the top along `arrive`, its control
// point where those two lines meet.
const footDirection = direction(snath.rise);
const topDirection = direction(snath.arrive);
const foot = { x: snath.foot * footDirection.x, y: snath.foot * footDirection.y };
const top = snath.top;
const control = (() => {
  // foot + t footDirection = top - s topDirection, solved for t.
  const det = footDirection.x * -topDirection.y + topDirection.x * footDirection.y;
  const t = ((top.x - foot.x) * -topDirection.y + topDirection.x * (top.y - foot.y)) / det;
  return { x: foot.x + t * footDirection.x, y: foot.y + t * footDirection.y };
})();

/** The point on the snath's middle line a fraction t along it, and the unit direction it's heading there. */
function alongSnath(t: number) {
  const point = {
    x: (1 - t) ** 2 * foot.x + 2 * (1 - t) * t * control.x + t ** 2 * top.x,
    y: (1 - t) ** 2 * foot.y + 2 * (1 - t) * t * control.y + t ** 2 * top.y,
  };
  const dx = 2 * (1 - t) * (control.x - foot.x) + 2 * t * (top.x - control.x);
  const dy = 2 * (1 - t) * (control.y - foot.y) + 2 * t * (top.y - control.y);
  const length = Math.hypot(dx, dy);
  return { point, heading: { x: dx / length, y: dy / length } };
}

const pointsPath = (points: Point[]) => `M${points.map((p) => `${round(p.x)} ${round(p.y)}`).join("L")}Z`;

// The mark's blade: its path's last subpath, from the heel's top, round the crescent and the hook, to the heel's foot.
// The heel is the stem's edge between its first point and its last (the mark's 24 units), and the blade's back leaves it
// toward its first curve's first control point, so the mark's own angle between stem and blade is about 63 degrees.
const bladePath = mark.d.slice(mark.d.lastIndexOf("M"));
const bladeNumbers = bladePath.match(/-?[\d.]+/g)!.map(Number);
const heelTop = { x: bladeNumbers[0], y: bladeNumbers[1] };
const heelDepth = bladeNumbers.at(-1)! - heelTop.y;
const markElbow = 90 - (Math.atan2(heelTop.y - bladeNumbers[3], bladeNumbers[2] - heelTop.x) * 180) / Math.PI;

// The blade's heel on the snath: the snath's heading where it meets the blade, the side the blade's on (clockwise from
// the heading), and the turn that takes the mark's stem (up) onto that heading, opened by the elbow's extra.
const { heading: topHeading } = alongSnath(1);
const bladeSide = { x: -topHeading.y, y: topHeading.x };
const turn = radians(90 - snath.arrive + (blade.elbow - markElbow));
const halfHeel = (heelDepth * blade.scale) / 2;
// Its middle, short of the snath's top by `above` and half the heel, and in from the snath's edge by as far as the
// opened elbow swings the heel's top out, so the whole heel stays on the snath.
const inset = m / 2 - 1 - halfHeel * Math.sin(radians(blade.elbow - markElbow));
const heelMiddle = {
  x: top.x - topHeading.x * (blade.above + halfHeel) + bladeSide.x * inset,
  y: top.y - topHeading.y * (blade.above + halfHeel) + bladeSide.y * inset,
};

/** A point of the mark's blade, placed on the scythe: about the heel's middle, scaled and turned. */
function onScythe(x: number, y: number): Point {
  const [dx, dy] = [(x - heelTop.x) * blade.scale, (y - heelTop.y - heelDepth / 2) * blade.scale];
  return {
    x: heelMiddle.x + dx * Math.cos(turn) - dy * Math.sin(turn),
    y: heelMiddle.y + dx * Math.sin(turn) + dy * Math.cos(turn),
  };
}

const bladePoints: Point[] = [];
for (let i = 0; i < bladeNumbers.length; i += 2) bladePoints.push(onScythe(bladeNumbers[i], bladeNumbers[i + 1]));

/**
 * The scythe drawn, in the signal's units with the module's middle at 0, 0: the snath's middle line (stroked a module
 * wide, its ends cut square), its two nibs and the blade, as paths.
 */
export const scythe = {
  snath: `M${round(foot.x)} ${round(foot.y)}Q${round(control.x)} ${round(control.y)} ${top.x} ${top.y}`,
  width: m,
  nibs: nibs.at.map((at) => {
    const { point, heading } = alongSnath(at);
    // Off the snath's back (up and to the left of its heading), from a unit inside its edge so no sliver shows.
    const out = { x: heading.y, y: -heading.x };
    const [near, far] = [m / 2 - 1, m / 2 + nibs.reach];
    const side = nibs.thick / 2;
    return pointsPath(
      [
        [near, -side],
        [far, -side],
        [far, side],
        [near, side],
      ].map(([o, s]) => ({ x: point.x + o * out.x + s * heading.x, y: point.y + o * out.y + s * heading.y })),
    );
  }),
  blade: (() => {
    let i = 0;
    return bladePath.replace(/-?[\d.]+ -?[\d.]+/g, () => {
      const p = bladePoints[i++];
      return `${round(p.x)} ${round(p.y)}`;
    });
  })(),
} as const;

// The scythe's box at rest, its module included: everything it's drawn through (the blade's points, its curves' control
// points among them, so it's a little generous over the crest; the snath's ends and its control point, a module wide).
const extent = [
  ...bladePoints,
  ...[foot, control, top].flatMap((p) => [
    { x: p.x - m / 2, y: p.y - m / 2 },
    { x: p.x + m / 2, y: p.y + m / 2 },
  ]),
  { x: -m / 2, y: m / 2 },
];
const scytheBox = (() => {
  const [xs, ys] = [extent.map((p) => p.x), extent.map((p) => p.y)];
  const [x, y] = [Math.floor(Math.min(...xs)), Math.floor(Math.min(...ys))];
  return { x, y, width: Math.ceil(Math.max(...xs)) - x, height: Math.ceil(Math.max(...ys)) - y };
})();

/**
 * The scythe itself, and the module it rises from: the snath, the nibs, the blade, and the light on the blade. It
 * swings up into place once as the page opens, about the module's middle, the blade catches the light as it lands,
 * and it dips a little as the page scrolls on; someone who asks for less motion sees it at rest.
 */
function ScytheDrawing() {
  return (
    <>
      <g className="motion-safe:animate-reap">
        <g className="fill-mark motion-safe:animate-swing">
          <path d={scythe.snath} fill="none" strokeWidth={scythe.width} className="stroke-mark" />
          {scythe.nibs.map((d) => (
            <path key={d} d={d} />
          ))}
          <path d={scythe.blade} />
          <path d={scythe.blade} className="glint fill-band motion-safe:animate-glint dark:fill-foreground" />
        </g>
      </g>
      <rect x={-m / 2} y={-m / 2} width={m} height={m} className="fill-mark" />
    </>
  );
}

/**
 * The scythe alone, with its module and no rings: the streak's gesture with a handle, for where the signal has no room
 * (a hero on a narrower screen). Its box is the scythe's at rest, sized by `className`, the drawing kept to its left
 * and its foot, so a wide box leaves its room to the right. Its swing reaches outside the box, which doesn't clip it.
 */
export function Scythe({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden
      focusable="false"
      viewBox={`${scytheBox.x} ${scytheBox.y} ${scytheBox.width} ${scytheBox.height}`}
      preserveAspectRatio="xMinYMax meet"
      fill="none"
      className={cn("pointer-events-none overflow-visible", className)}
    >
      <ScytheDrawing />
    </svg>
  );
}

/**
 * The signal: one module with four square rings spreading out from it, a flare going up. A hero's background graphic,
 * square, sized by `className`. With `scythe`, the scythe rises from the module (ScytheDrawing), along the streak's
 * arc, up and to the right, past the signal's square, which doesn't clip it.
 */
export function Signal({ className, scythe: raised = false }: { className?: string; scythe?: boolean }) {
  return (
    <svg
      aria-hidden
      focusable="false"
      viewBox={`${-reach} ${-reach} ${2 * reach} ${2 * reach}`}
      fill="none"
      className={cn("pointer-events-none", raised && "overflow-visible", className)}
    >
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
      {raised ? <ScytheDrawing /> : <rect x={-m / 2} y={-m / 2} width={m} height={m} className="fill-mark" />}
    </svg>
  );
}
