import Link from "next/link";
import { connection } from "next/server";
import { Suspense } from "react";

import { ModuleCorners, Scythe, Signal } from "@harbinger/ui/components/brand-graphics";
import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { cn } from "@harbinger/ui/lib/utils";

import { docsUrl } from "@/lib/site";

import { Checks, display, Streak } from "./flare";

// The pieces the pages about Harbinger are made of: a page's opening, its sections, cards of points, questions, the
// closing call to action. The brand's loud pieces (the streak, the band, a mock) are in flare.tsx, its buttons in web/ui's
// cta. Server components only, so a page about Harbinger ships no JavaScript of its own.

export { Streak };

/** A page about Harbinger: its main landmark, the skip link's target. */
export function MarketingPage({ children }: { children: React.ReactNode }) {
  return (
    <main id="content" className="flex flex-1 flex-col">
      {children}
    </main>
  );
}

// A page's opening, as a grid: the words on the left; on the right, the streak sweeping in from the screen's edge,
// and under it what the page shows (a product's mock, a price). On a phone, the streak first, then the words, then the
// rest. Framed (the home page), the brand's module in each corner and, in the streak's place, the scythe on the streak's
// arc: from xl, rising from the signal behind the right side; at lg, alone in the streak's cell; narrower, a backdrop
// across the opening's upper right, out of the flow and behind the headline, quiet enough for the words over it, so the
// headline starts at the top. The top's padding clears the corners, and the words' column is narrower, so the signal
// has room.
const heroGrid =
  "mx-auto grid max-w-page gap-x-12 gap-y-10 px-4 pb-20 md:px-6 md:pb-28 lg:grid-rows-[auto_1fr] lg:gap-y-4";
const heroPlain = "pt-6 md:pt-10 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]";
const heroFramed = "pt-10 md:pt-14 lg:grid-cols-[minmax(0,1.2fr)_minmax(0,1fr)] lg:pt-20";
const heroWords = "flex flex-col gap-7 lg:col-start-1 lg:row-span-2 lg:row-start-1 lg:self-end";
const heroCell = "lg:col-start-2 lg:row-start-1 lg:-ms-10 lg:h-52 lg:self-end";
const heroStreak = cn("ms-16 bleed-end h-28 sm:h-36", heroCell);
// Below lg, the scythe's cell is a backdrop: placed against the opening (its section), not the grid, behind the words,
// at a quarter of the mark's color (a little more on void), where the words over it keep well past AA.
const heroScythe = cn(
  "max-lg:absolute max-lg:top-6 max-lg:right-3 max-lg:-z-10 max-lg:w-md max-lg:opacity-25 sm:max-lg:w-160 md:max-lg:top-10 md:max-lg:right-6 lg:bleed-end dark:max-lg:opacity-30",
  heroCell,
);

/**
 * A page's opening: its one heading, huge, the line under it, what to do next, and beside it what the page shows.
 * With `corners`, framed by the brand's modules, with the signal behind. A `foot` runs under both, the page's full
 * width: what belongs to the whole opening rather than to the aside, so the aside stays about as tall as the words.
 */
export function PageHero({
  eyebrow,
  title,
  lede,
  children,
  note,
  aside,
  corners,
  foot,
}: {
  eyebrow?: string;
  title: React.ReactNode;
  lede: React.ReactNode;
  children?: React.ReactNode;
  note?: React.ReactNode;
  aside?: React.ReactNode;
  corners?: boolean;
  foot?: React.ReactNode;
}) {
  return (
    <section className={cn("relative isolate", corners ? "overflow-clip" : "overflow-x-clip")}>
      {corners && <ModuleCorners />}
      <div className={cn(heroGrid, corners ? heroFramed : heroPlain)}>
        {corners && (
          // In the streak's cell, behind everything: the scythe rises from the signal's middle, on the streak's arc.
          <div className="relative -z-10 max-xl:hidden lg:col-start-2 lg:row-start-1 lg:-ms-10">
            <Signal scythe className="absolute bottom-0 left-0 w-96 -translate-x-1/2 translate-y-1/2 2xl:w-108" />
          </div>
        )}
        {corners ? (
          // Narrower, where the signal has no room: the scythe alone, in the streak's cell at lg, a backdrop below it.
          <div className={heroScythe}>
            <Scythe className="w-full lg:h-full xl:hidden" />
          </div>
        ) : (
          <Streak className={heroStreak} />
        )}
        <div className={heroWords}>
          {eyebrow && <Eyebrow>{eyebrow}</Eyebrow>}
          <h1 className={display.hero}>{title}</h1>
          <p className="max-w-xl text-lg text-pretty sm:text-xl">{lede}</p>
          {(children || note) && (
            <div className="flex flex-wrap items-center gap-x-3 gap-y-4">
              {children}
              {note && <div className="text-sm text-muted-foreground sm:ms-2">{note}</div>}
            </div>
          )}
        </div>
        {aside && <div className="lg:col-start-2 lg:row-start-2">{aside}</div>}
        {foot && <div className="lg:col-span-2 lg:row-start-3 lg:pt-8">{foot}</div>}
      </div>
    </section>
  );
}

/**
 * A page's opening while what it says is decided (home: the landing, or coming soon): PageHero's grid, each line a
 * skeleton in its type (a three-line headline, a lede of two lines, four on a phone), its two buttons, and the mock's
 * box beside it. Shapes only: nothing of the page is in the HTML before it's decided. `framed` lays it out as a framed
 * hero is, so nothing moves when the page lands.
 */
export function PageHeroSkeleton({ framed = false }: { framed?: boolean }) {
  return (
    <LoadingRegion className="overflow-x-clip">
      <div className={cn(heroGrid, framed ? heroFramed : heroPlain)}>
        <div className={framed ? heroScythe : heroStreak} />
        <div className={heroWords}>
          <div className={display.hero}>
            <SkeletonText className="w-full" />
            <SkeletonText className="w-4/5" />
            <SkeletonText className="w-2/3" />
          </div>
          <div className="max-w-xl text-lg sm:text-xl">
            <SkeletonText className="w-full" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-1/2" />
          </div>
          <div className="flex flex-wrap gap-3">
            <Skeleton className="h-11 w-40" />
            <Skeleton className="h-11 w-38" />
          </div>
        </div>
        <Skeleton className="h-93 rounded-xl lg:col-start-2 lg:row-start-2" />
      </div>
    </LoadingRegion>
  );
}

/** The small label above a heading, in the brand's signal. */
export function Eyebrow({ children }: { children: React.ReactNode }) {
  return <p className="text-sm font-semibold tracking-widest text-brand uppercase">{children}</p>;
}

/** A section of a page, under its own heading in the brand's capitals, with what it means beside it. */
export function Section({
  id,
  eyebrow,
  title,
  lede,
  children,
}: {
  id: string;
  eyebrow?: string;
  title: string;
  lede?: React.ReactNode;
  children?: React.ReactNode;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="scroll-mt-8">
      <div className="mx-auto flex max-w-page flex-col gap-10 px-4 py-16 md:gap-14 md:px-6 md:py-24">
        <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,28rem)] lg:items-end lg:gap-16">
          <div className="flex flex-col gap-5">
            {eyebrow && <Eyebrow>{eyebrow}</Eyebrow>}
            <h2 id={`${id}-title`} className={display.section}>
              {title}
            </h2>
          </div>
          {lede && <p className="text-lg text-pretty text-muted-foreground">{lede}</p>}
        </div>
        {children}
      </div>
    </section>
  );
}

export type Point = { title: string; body: React.ReactNode; label?: string };

/** Points side by side, each a card under its own heading: one column on a phone, up to three on a wide screen. */
export function Points({ items, columns = 3 }: { items: readonly Point[]; columns?: 2 | 3 }) {
  return (
    <ul className={cn("grid gap-4 md:grid-cols-2 lg:gap-5", columns === 3 && "lg:grid-cols-3")}>
      {items.map((item) => (
        <li key={item.title} className="flex flex-col gap-3 rounded-2xl bg-card p-6 text-card-foreground md:p-8">
          {item.label && <p className="font-mono text-xs text-muted-foreground">{item.label}</p>}
          <h3 className={display.card}>{item.title}</h3>
          <div className="flex flex-col gap-3 text-pretty text-muted-foreground">{item.body}</div>
        </li>
      ))}
    </ul>
  );
}

/** A list of short statements, each after a check in the brand's signal. */
export function Checklist({ items }: { items: readonly React.ReactNode[] }) {
  return <Checks items={items} />;
}

/**
 * Questions and their answers, each opening in place. Native details and summary: keyboard and screen reader ready,
 * and no JavaScript.
 */
export function Faq({ items }: { items: readonly { q: string; a: React.ReactNode }[] }) {
  return (
    <div className="max-w-4xl divide-y-2 border-y-2">
      {items.map((item) => (
        <details key={item.q} className="group">
          <summary className="flex list-none items-center justify-between gap-4 py-5 text-lg font-semibold [&::-webkit-details-marker]:hidden">
            <h3>{item.q}</h3>
            <span aria-hidden className="text-2xl text-brand transition-transform group-open:rotate-45">
              +
            </span>
          </summary>
          <div className="max-w-measure pb-6 text-pretty text-muted-foreground">{item.a}</div>
        </details>
      ))}
    </div>
  );
}

/** The closing call to action: one heading in the brand's capitals, one line, and what to do. */
export function Closer({ title, body, children }: { title: string; body: React.ReactNode; children: React.ReactNode }) {
  return (
    <section aria-labelledby="closer-title">
      <div className="mx-auto flex max-w-page flex-col gap-8 px-4 py-20 md:px-6 md:py-28 lg:flex-row lg:items-end lg:justify-between lg:gap-12">
        <div className="flex max-w-4xl flex-col gap-4">
          <h2 id="closer-title" className={display.section}>
            {title}
          </h2>
          <p className="max-w-measure text-lg text-pretty text-muted-foreground">{body}</p>
        </div>
        <div className="flex shrink-0 flex-wrap gap-3">{children}</div>
      </div>
    </section>
  );
}

/** Pages elsewhere on the site, each a card with a line on why you'd go. */
export function Related({ links }: { links: readonly { href: string; title: string; line: string }[] }) {
  return (
    <nav aria-label="Related pages">
      <ul className="mx-auto grid max-w-page gap-4 px-4 py-12 sm:grid-cols-2 md:px-6 lg:grid-cols-3">
        {links.map((link) => (
          <li key={link.href}>
            <Link
              href={link.href}
              className="group flex h-full flex-col gap-2 rounded-2xl bg-card p-6 text-card-foreground hover:bg-muted"
            >
              <span className={display.card}>
                {link.title}{" "}
                <span aria-hidden className="text-brand">
                  &rarr;
                </span>
              </span>
              <span className="text-pretty text-muted-foreground">{link.line}</span>
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}

/**
 * A link to a page of the docs, on this environment's docs site. Which site that is is read as the page is served,
 * never at build time (one image runs in every environment), so until it's known the link's text shows alone.
 */
export function DocsLink({
  path = "",
  className,
  children,
}: {
  path?: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <Suspense fallback={<span className={className}>{children}</span>}>
      <DocsAnchor path={path} className={className}>
        {children}
      </DocsAnchor>
    </Suspense>
  );
}

async function DocsAnchor({
  path,
  className,
  children,
}: {
  path: string;
  className?: string;
  children: React.ReactNode;
}) {
  await connection();
  const docs = docsUrl();
  return (
    <a href={`${docs}${path}`} className={className}>
      {children}
    </a>
  );
}

/** A link in running text. */
export const textLink = "font-medium text-foreground underline underline-offset-4 hover:text-brand";

/**
 * The suite's shape: a workspace's modules, some switched on, some off, one of your own, on the core and beside the
 * tools you already have. Drawn, not interactive: a figure, with a caption saying what it shows.
 */
export function Switchboard({ className }: { className?: string }) {
  const rows: { name: string; on: boolean; yours?: boolean }[] = [
    { name: "CRM", on: true },
    { name: "Support desk", on: true },
    { name: "Inventory", on: false },
    { name: "Projects", on: true },
    { name: "Invoicing and payments", on: false },
    { name: "Your own module", on: true, yours: true },
  ];
  return (
    <figure className={cn("flex flex-col gap-3", className)}>
      <div className="flex flex-col gap-2 rounded-xl border bg-muted/40 p-3 text-sm sm:p-4">
        <p className="px-1 pb-1 font-mono text-xs text-muted-foreground">workspace · modules</p>
        <ul className="flex flex-col gap-2">
          {rows.map((row) => (
            <li
              key={row.name}
              className={cn(
                "flex h-11 items-center justify-between gap-3 rounded-lg border bg-background px-3",
                row.yours && "border-dashed",
                !row.on && "text-muted-foreground",
              )}
            >
              <span className="truncate">{row.name}</span>
              <span className="flex items-center gap-2 font-mono text-xs">
                <span className="sr-only">{row.on ? "on" : "off"}</span>
                <span
                  aria-hidden
                  className={cn(
                    "flex h-5 w-9 items-center rounded-full p-0.5",
                    row.on ? "justify-end bg-brand" : "justify-start bg-muted",
                  )}
                >
                  <span className="size-4 rounded-full bg-background shadow-sm" />
                </span>
              </span>
            </li>
          ))}
        </ul>
        <div className="mt-1 flex h-14 flex-col items-center justify-center gap-0.5 rounded-lg bg-foreground font-mono text-background">
          <span>Core</span>
          <span className="text-xs opacity-70">workspaces · permissions · API · MCP</span>
        </div>
      </div>
      <figcaption className="text-sm text-muted-foreground">
        Switch on what you need, per workspace. Keep the tools you have for the rest.
      </figcaption>
    </figure>
  );
}
