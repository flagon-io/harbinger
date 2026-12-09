import Link from "next/link";
import { connection } from "next/server";
import { Suspense } from "react";

import { loadEnvironment, siteUrls } from "@harbinger/config";
import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { mark } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

import { GridFiller } from "./grid-filler";

// The pieces the pages about Harbinger are made of: a page's opening, its sections, a grid of points, the switchboard
// and the closing call to action. Server components only, so a page about Harbinger ships no JavaScript of its own.

/** A page about Harbinger: its main landmark, the skip link's target. */
export function MarketingPage({ children }: { children: React.ReactNode }) {
  return (
    <main id="content" className="flex flex-1 flex-col">
      {children}
    </main>
  );
}

/** A page's opening: a small label, its one heading, the line under it, and what to do next. */
export function PageHero({
  eyebrow,
  title,
  lede,
  children,
  aside,
}: {
  eyebrow: string;
  title: React.ReactNode;
  lede: React.ReactNode;
  children?: React.ReactNode;
  aside?: React.ReactNode;
}) {
  return (
    <section className="border-b">
      <div
        className={cn(
          "mx-auto grid max-w-page gap-12 px-4 py-16 md:px-6 md:py-24",
          aside && "lg:grid-cols-[minmax(0,1fr)_minmax(0,26rem)] lg:items-center",
        )}
      >
        <div className="flex flex-col gap-6">
          <Eyebrow>{eyebrow}</Eyebrow>
          <h1 className="max-w-3xl type-display text-5xl leading-none text-balance sm:text-6xl md:text-7xl">{title}</h1>
          <p className="max-w-measure text-lg text-pretty text-muted-foreground">{lede}</p>
          {children && <div className="flex flex-wrap gap-3">{children}</div>}
        </div>
        {aside}
      </div>
    </section>
  );
}

/**
 * A page's opening while what it says is decided (home: the landing, or coming soon): PageHero's grid, each line a
 * skeleton in its type (a two-line heading, a lede of three lines, five on a phone), its two buttons, and the
 * switchboard's box beside it. Shapes only: nothing of the page is in the HTML before it's decided.
 */
export function PageHeroSkeleton() {
  return (
    <LoadingRegion className="border-b">
      <div className="mx-auto grid max-w-page gap-12 px-4 py-16 md:px-6 md:py-24 lg:grid-cols-[minmax(0,1fr)_minmax(0,26rem)] lg:items-center">
        <div className="flex flex-col gap-6">
          <SkeletonText className="w-36 text-sm" />
          <div className="max-w-3xl type-display text-5xl leading-none sm:text-6xl md:text-7xl">
            <SkeletonText className="w-full" />
            <SkeletonText className="w-2/3" />
          </div>
          <div className="max-w-measure text-lg">
            <SkeletonText className="w-full" />
            <SkeletonText className="w-full" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-1/2" />
          </div>
          <div className="flex flex-wrap gap-3">
            <Skeleton className="h-10 w-40" />
            <Skeleton className="h-10 w-38" />
          </div>
        </div>
        <Skeleton className="h-119.5 rounded-xl sm:h-121.5" />
      </div>
    </LoadingRegion>
  );
}

/** The small label above a heading, in the brand's signal. */
export function Eyebrow({ children }: { children: React.ReactNode }) {
  return <p className="text-sm font-medium tracking-widest text-brand uppercase">{children}</p>;
}

/** A section of a page, under its own heading. */
export function Section({
  id,
  eyebrow,
  title,
  lede,
  children,
  muted = false,
}: {
  id: string;
  eyebrow?: string;
  title: string;
  lede?: React.ReactNode;
  children?: React.ReactNode;
  muted?: boolean;
}) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={cn("border-b", muted && "bg-muted/40")}>
      <div className="mx-auto flex max-w-page flex-col gap-10 px-4 py-16 md:px-6 md:py-20">
        <div className="flex max-w-measure flex-col gap-4">
          {eyebrow && <Eyebrow>{eyebrow}</Eyebrow>}
          <h2 id={`${id}-title`} className="type-display text-4xl leading-none text-balance md:text-5xl">
            {title}
          </h2>
          {lede && <p className="text-lg text-pretty text-muted-foreground">{lede}</p>}
        </div>
        {children}
      </div>
    </section>
  );
}

export type Point = { title: string; body: React.ReactNode; label?: string };

/** Points side by side, each under its own heading: one column on a phone, up to three on a wide screen. */
export function Points({ items, columns = 3 }: { items: readonly Point[]; columns?: 2 | 3 }) {
  return (
    <ul
      className={cn(
        "grid gap-px overflow-hidden rounded-xl border bg-border",
        columns === 3 ? "md:grid-cols-2 lg:grid-cols-3" : "md:grid-cols-2",
      )}
    >
      {items.map((item) => (
        <li key={item.title} className="flex flex-col gap-3 bg-background p-6 md:p-8">
          {item.label && <p className="font-mono text-xs text-muted-foreground">{item.label}</p>}
          <h3 className="text-lg font-medium">{item.title}</h3>
          <div className="flex flex-col gap-3 text-pretty text-muted-foreground">{item.body}</div>
        </li>
      ))}
      <GridFiller count={items.length} columns={columns === 3 ? { md: 2, lg: 3 } : { md: 2 }} />
    </ul>
  );
}

/** A list of short statements, each marked with the brand's signal. */
export function Checklist({ items }: { items: readonly React.ReactNode[] }) {
  return (
    <ul className="flex flex-col gap-3">
      {items.map((item, i) => (
        <li key={i} className="flex gap-3 text-pretty">
          <span aria-hidden className="mt-2.5 size-1.5 shrink-0 rounded-full bg-brand" />
          <span>{item}</span>
        </li>
      ))}
    </ul>
  );
}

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

/**
 * Questions and their answers, each opening in place. Native details and summary: keyboard and screen reader ready,
 * and no JavaScript.
 */
export function Faq({ items }: { items: readonly { q: string; a: React.ReactNode }[] }) {
  return (
    <div className="max-w-3xl divide-y border-y">
      {items.map((item) => (
        <details key={item.q} className="group">
          <summary className="flex list-none items-center justify-between gap-4 py-5 font-medium [&::-webkit-details-marker]:hidden">
            <h3>{item.q}</h3>
            <span aria-hidden className="text-xl text-muted-foreground transition-transform group-open:rotate-45">
              +
            </span>
          </summary>
          <div className="pb-5 text-pretty text-muted-foreground">{item.a}</div>
        </details>
      ))}
    </div>
  );
}

/** The closing call to action: one heading, one line, and what to do. */
export function Closer({ title, body, children }: { title: string; body: React.ReactNode; children: React.ReactNode }) {
  return (
    <section aria-labelledby="closer-title">
      <div className="mx-auto flex max-w-page flex-col items-start gap-6 px-4 py-16 md:px-6 md:py-24">
        <h2 id="closer-title" className="max-w-2xl type-display text-4xl leading-none text-balance md:text-5xl">
          {title}
        </h2>
        <p className="max-w-measure text-lg text-pretty text-muted-foreground">{body}</p>
        <div className="flex flex-wrap gap-3">{children}</div>
      </div>
    </section>
  );
}

/** Pages elsewhere on the site, each with a line on why you'd go. */
export function Related({ links }: { links: readonly { href: string; title: string; line: string }[] }) {
  return (
    <nav aria-label="Related pages" className="border-b">
      <ul className="mx-auto grid max-w-page gap-2 px-4 py-12 sm:grid-cols-2 md:px-6 lg:grid-cols-3">
        {links.map((link) => (
          <li key={link.href}>
            <Link href={link.href} className="group flex flex-col gap-1 rounded-lg p-4 hover:bg-muted/60">
              <span className="font-medium">
                {link.title} <span aria-hidden>&rarr;</span>
              </span>
              <span className="text-sm text-pretty text-muted-foreground">{link.line}</span>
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
  const { docs } = siteUrls(loadEnvironment(process.env));
  return (
    <a href={`${docs}${path}`} className={className}>
      {children}
    </a>
  );
}

// The mark's last shape is its blade.
const blade = mark.d.slice(mark.d.lastIndexOf("M"));

/**
 * The streak: the mark's blade drawn out wide, mid-swing, in the brand's color. Decoration, once a page at most, and
 * hidden from assistive technology. It stretches to its box, so the box decides its sweep.
 */
export function Streak({ className }: { className?: string }) {
  return (
    <svg
      aria-hidden
      viewBox="16 0 76 48"
      preserveAspectRatio="none"
      className={cn("block text-brand", className)}
      focusable="false"
    >
      <path fill="currentColor" d={blade} />
    </svg>
  );
}

/** A link in running text. */
export const textLink = "font-medium text-foreground underline underline-offset-4 hover:text-brand";
