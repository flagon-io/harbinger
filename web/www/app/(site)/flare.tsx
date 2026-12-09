import { CheckIcon } from "lucide-react";

import { cn } from "@harbinger/ui/lib/utils";

// The brand's loud pieces for the pages about Harbinger, beside marketing.tsx's: the streak, the band, a
// product's mock and a card with a drawing. Each reads the brand's tokens (web/ui's themes/), never a color or a face
// of its own (the buttons are web/ui's cta). Server components only, so they ship no JavaScript.

/**
 * The streak: the brand's stroke (its --streak), stretched to its box in the signal, sweeping in once from the
 * screen's edge. Decoration, once a page at most, never under text, and hidden from assistive technology.
 */
export function Streak({ className }: { className?: string }) {
  return <div aria-hidden className={cn("pointer-events-none animate-sweep streak", className)} />;
}

/** The brand's display type at each of the site's sizes: a page's headline, a section's, and a card's. */
export const display = {
  hero: "type-display text-6xl leading-display text-balance sm:text-8xl xl:text-9xl",
  section: "type-display text-5xl leading-display text-balance md:text-7xl xl:text-8xl",
  card: "type-display text-3xl leading-none",
} as const;

/** Short statements, each after a check: in the signal on the page, in the band's text color on it. */
export function Checks({ items, onBand = false }: { items: readonly React.ReactNode[]; onBand?: boolean }) {
  return (
    <ul className="flex flex-col gap-4">
      {items.map((item, i) => (
        <li key={i} className="grid grid-cols-[--spacing(5.5)_minmax(0,1fr)] gap-3 text-pretty">
          <CheckIcon aria-hidden strokeWidth={3} className={cn("mt-0.5 size-5.5", !onBand && "text-brand")} />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

/**
 * The band: the one solid field of the brand's band color on a page, full width, with its text in both themes: a
 * headline, what it means, and beside it, usually, a product's mock on a dark panel.
 */
export function Band({
  id,
  title,
  lede,
  children,
  aside,
}: {
  id: string;
  title: string;
  lede?: React.ReactNode;
  children?: React.ReactNode;
  aside?: React.ReactNode;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-8 band-field">
      <div
        className={cn(
          "mx-auto grid max-w-page gap-12 px-4 py-20 md:px-6 md:py-24",
          aside && "lg:grid-cols-2 lg:items-center lg:gap-20",
        )}
      >
        <div className="flex flex-col gap-6 text-lg">
          <h2 id={`${id}-title`} className={display.section}>
            {title}
          </h2>
          {lede && <p className="max-w-measure text-xl font-medium text-pretty">{lede}</p>}
          {children}
        </div>
        {aside}
      </div>
    </section>
  );
}

/**
 * A product's mock: a drawing of a screen, on a panel that's dark whatever the theme (marked dark, so it reads the
 * dark theme's tokens). It's a picture, so assistive technology hears its label, never the sample names inside it.
 */
export function Mock({ label, className, children }: { label: string; className?: string; children: React.ReactNode }) {
  return (
    <div
      role="img"
      aria-label={label}
      className={cn("dark rounded-xl bg-card p-4 text-card-foreground scheme-dark sm:p-6", className)}
    >
      {children}
    </div>
  );
}

/** A card with a small drawing over its heading: the drawing on a dark well, the words on the card. */
export function FeatureCard({
  title,
  body,
  drawing,
}: {
  title: string;
  body: React.ReactNode;
  drawing: React.ReactNode;
}) {
  return (
    <li className="flex flex-col gap-5 rounded-2xl bg-card p-2.5 pb-7">
      <div
        aria-hidden
        className="dark flex h-56 flex-col justify-center overflow-hidden rounded-xl bg-background p-5 text-foreground scheme-dark"
      >
        {drawing}
      </div>
      <div className="flex flex-col gap-3 px-3">
        <h3 className={display.card}>{title}</h3>
        <p className="text-pretty text-muted-foreground">{body}</p>
      </div>
    </li>
  );
}
