import { XIcon } from "lucide-react";
import type { CSSProperties, ReactNode } from "react";

import { Module, ModuleCorners, Scythe, Signal } from "@harbinger/ui/components/brand-graphics";
import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { ProductLockup } from "@harbinger/ui/components/product-lockup";
import { Wordmark } from "@harbinger/ui/components/wordmark";
import { iconLayout, mark, markColors, palette } from "@harbinger/ui/lib/brand";

// The Brand section's specimens: the mark and the lockups drawn live from the design system's components, on the
// brand's own grounds (void, bone, Acid), which stay the same in either theme.

type Ground = "void" | "bone" | "acid";

const grounds: Record<Ground, CSSProperties> = {
  void: { background: palette.void, color: palette.bone },
  bone: { background: palette.bone, color: palette.void },
  acid: { background: palette.acid, color: palette.void },
};

/** A panel of the brand's ground, with a caption under it. */
export function Specimen({
  ground = "void",
  caption,
  className = "",
  children,
}: {
  ground?: Ground;
  caption?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <figure className="my-6">
      <div
        className={`flex flex-wrap items-end gap-x-10 gap-y-6 rounded-xl p-8 ring-1 ring-border ${className}`}
        style={grounds[ground]}
      >
        {children}
      </div>
      {caption && <figcaption className="mt-2 text-sm">{caption}</figcaption>}
    </figure>
  );
}

/** A specimen and a short label under it, inside a Specimen. */
export function Labeled({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col items-start gap-2">
      {children}
      <span className="text-xs opacity-70">{label}</span>
    </div>
  );
}

/** The mark at the sizes it's used, from an app icon's to a tab's; under 24 pixels, the hinted drawing. */
export function MarkSizes({ ground = "void" }: { ground?: Ground }) {
  return (
    <Specimen ground={ground}>
      {[128, 64, 32, 24, 16].map((size) => (
        <Labeled key={size} label={size < 24 ? `${size} px, hinted` : `${size} px`}>
          <LogoMark size={size} title="" />
        </Labeled>
      ))}
    </Specimen>
  );
}

/** The app icon: the acid mark on a void tile, its corners 22.5% of its side, placed as the app icon files are (`make icons`). */
export function AppIcon({ size }: { size: number }) {
  const { scale, x, y, radius } = iconLayout(size);
  return (
    <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} aria-hidden="true">
      <rect width={size} height={size} rx={radius} fill={markColors.tile} />
      <path transform={`translate(${x} ${y}) scale(${scale})`} d={mark.d} fill={markColors.mark} />
    </svg>
  );
}

/**
 * The clear space around a lockup: x, the gap between the H's stems (34 of the mark's 82 units, about two fifths of
 * its height), drawn as a dashed frame.
 */
export function ClearSpace({ children, x }: { children: ReactNode; x: string }) {
  return (
    <div className="relative outline-1 outline-dashed" style={{ padding: x, outlineColor: palette.acid }}>
      <span className="absolute top-1 left-2 text-xs" style={{ color: palette.acid }}>
        x
      </span>
      <div className="outline-1 outline-current/30">{children}</div>
    </div>
  );
}

/** The palette: each color's swatch, its hex and oklch values, and what it's for. */
export function Swatches() {
  const colors = [
    { name: "Void", hex: palette.void, oklch: "oklch(0.147 0.005 308)", use: "The dark ground. 15.9:1 with bone." },
    { name: "Bone", hex: palette.bone, oklch: "oklch(0.926 0.017 85)", use: "Type and the mark on void." },
    {
      name: "Acid",
      hex: palette.acid,
      oklch: "oklch(0.929 0.216 125)",
      use: "The signal: the band, buttons and the current item on void, with void text on it, 16.7:1.",
    },
    {
      name: "Acid, deep",
      hex: palette.acidDeep,
      oklch: "oklch(0.508 0.134 128)",
      use: "The signal on a light ground: text, buttons and the mark, white on it. 4.9:1 on bone.",
    },
    { name: "Ice", hex: palette.ice, oklch: "oklch(0.847 0.060 239)", use: "What an agent did. 12.5:1 on void." },
    { name: "Verd", hex: palette.verd, oklch: "oklch(0.809 0.116 155)", use: "Success. 11.4:1 on void." },
    { name: "Amber", hex: palette.amber, oklch: "oklch(0.830 0.145 80)", use: "Warning. 11.5:1 on void." },
    { name: "Char", hex: palette.char, oklch: "oklch(0.199 0.007 315)", use: "Raised surfaces on void." },
    { name: "Smoke", hex: palette.smoke, oklch: "oklch(0.339 0.010 319)", use: "Rules and borders on void." },
    { name: "Ash", hex: palette.ash, oklch: "oklch(0.693 0.017 74)", use: "Quiet type on void, 7.2:1." },
    {
      name: "Parchment",
      hex: palette.parchment,
      oklch: "oklch(0.866 0.018 81)",
      use: "Secondary type on void, panels on bone.",
    },
  ];
  return (
    <div className="my-6 grid grid-cols-2 gap-4 sm:grid-cols-3 lg:grid-cols-4">
      {colors.map((c) => (
        <div key={c.name} className="flex flex-col gap-2">
          <div className="h-20 rounded-lg ring-1 ring-border" style={{ background: c.hex }} />
          <p className="font-medium text-foreground">{c.name}</p>
          <p className="font-mono text-xs/5">
            {c.hex}
            <br />
            {c.oklch}
          </p>
          <p className="text-sm/5">{c.use}</p>
        </div>
      ))}
    </div>
  );
}

/** The ways not to use the mark, each drawn wrong on purpose and crossed out. */
export function Donts() {
  const markPath = <path d={mark.d} />;
  const box = `0 0 ${mark.width} ${mark.height}`;
  const [stems, blade] = [mark.d.split("Z").slice(0, 2).join("Z") + "Z", mark.d.split("Z")[2] + "Z"];
  const items: { label: string; drawing: ReactNode }[] = [
    {
      label: "Don't stretch or squash it.",
      drawing: (
        <svg viewBox={box} width={150} height={56} preserveAspectRatio="none" fill="currentColor" aria-hidden="true">
          {markPath}
        </svg>
      ),
    },
    {
      label: "Don't recolor it outside the palette.",
      drawing: <LogoMark size={72} title="" style={{ color: "#3fb6a8" }} />,
    },
    {
      label: "Don't add shadows, glows or gradients.",
      drawing: (
        <LogoMark
          size={72}
          title=""
          style={{
            color: palette.bone,
            filter: `drop-shadow(0 0 12px ${palette.acid}) drop-shadow(5px 6px 0 ${palette.ash})`,
          }}
        />
      ),
    },
    {
      label: "Don't turn or flip the blade.",
      drawing: (
        <svg
          viewBox={box}
          height={72}
          width={(72 * mark.width) / mark.height}
          overflow="visible"
          fill="currentColor"
          aria-hidden="true"
        >
          <path d={stems} />
          <path d={blade} transform="rotate(34 18 39)" />
        </svg>
      ),
    },
    {
      label: "Don't let the mark replace the name's H: the name is always written out in full.",
      drawing: (
        <span
          className="inline-flex items-baseline font-wordmark text-5xl leading-none font-extrabold tracking-wide uppercase"
          aria-hidden="true"
        >
          <LogoMark size="1.06cap" title="" />
          arbinger
        </span>
      ),
    },
    {
      label: "Don't put the mark after the word.",
      drawing: (
        <span
          className="inline-flex items-baseline font-wordmark text-4xl leading-none font-extrabold tracking-wide uppercase"
          aria-hidden="true"
        >
          Harbinger
          <LogoMark size="1.06cap" title="" style={{ marginInlineStart: "0.29cap" }} />
        </span>
      ),
    },
  ];
  return (
    <div className="my-6 grid gap-4 sm:grid-cols-2">
      {items.map((item) => (
        <figure key={item.label} className="m-0">
          <div
            className="relative flex h-40 items-center justify-center overflow-hidden rounded-xl ring-1 ring-border"
            style={grounds.void}
          >
            {item.drawing}
            <span
              className="absolute top-3 right-3 flex size-6 items-center justify-center rounded-full"
              style={{ background: "#ff6b62", color: palette.void }}
            >
              <XIcon className="size-4" aria-hidden="true" />
            </span>
          </div>
          <figcaption className="mt-2 text-sm text-foreground">{item.label}</figcaption>
        </figure>
      ))}
    </div>
  );
}

/**
 * A panel in the page's own theme, not a fixed ground: for the graphics drawn from the theme's tokens (the module, the
 * corners, the signal), so switching the theme shows the other.
 */
export function Themed({
  caption,
  className = "",
  children,
}: {
  caption?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <figure className="my-6">
      <div
        className={`relative isolate overflow-clip rounded-xl bg-background p-8 text-foreground ring-1 ring-border ${className}`}
      >
        {children}
      </div>
      {caption && <figcaption className="mt-2 text-sm">{caption}</figcaption>}
    </figure>
  );
}

/** The module beside the mark it's measured from: the stem's width, 18 of 82 units, as a square. */
export function ModuleFromMark() {
  return (
    <Themed
      caption="The mark at 164 pixels, and its module: 36 pixels, a stem's width."
      className="flex items-end gap-10"
    >
      <LogoMark size={164} title="" className="text-mark" />
      <Module className="size-9" />
    </Themed>
  );
}

/** The scythe beside the mark its blade is cut from: the same heel, crescent, nick and hook, on a handle. */
export function ScytheFromMark() {
  return (
    <Themed
      caption="The mark at 164 pixels, and the scythe the home page raises from its module: the mark's own blade, hafted to the snath at an elbow."
      className="flex items-end gap-10"
    >
      <LogoMark size={164} title="" className="shrink-0 text-mark" />
      <Scythe className="h-56 max-w-full" />
    </Themed>
  );
}

/** A hero in small: the corners, and the signal behind the line that matters. */
export function FramedHero() {
  return (
    <Themed className="flex h-96 items-center p-14">
      <ModuleCorners />
      <Signal className="absolute top-1/2 right-0 -z-10 w-96 translate-x-1/4 -translate-y-1/2" />
      <p className="max-w-64 type-display text-5xl/display">The line that matters.</p>
    </Themed>
  );
}

export { LogoMark, ProductLockup, Wordmark };

/** The palette, for a specimen that names a color: the lockup's Acid mark on void. */
export { palette };
