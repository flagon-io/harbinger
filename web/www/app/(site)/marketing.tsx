import { ChevronDownIcon } from "lucide-react";
import Link from "next/link";
import { connection } from "next/server";
import { Suspense } from "react";

import { LoadingRegion, SkeletonText } from "@harbinger/ui/components/loading";
import { Card, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";
import { cn } from "@harbinger/ui/lib/utils";

import { docsUrl } from "@/lib/site";

import { buttonLink, Checks, heading, lead } from "./flare";

// The pieces the pages about Harbinger are made of: a page's opening, its sections, cards of points, questions, the
// closing call to action. shadcn's components and typography throughout; the mocks and the feature cards are in
// flare.tsx. Server components only, so a page about Harbinger ships no JavaScript of its own.

export { buttonLink };

/** A page about Harbinger: its main landmark, the skip link's target. */
export function MarketingPage({ children }: { children: React.ReactNode }) {
  return (
    <main id="content" className="flex flex-1 flex-col">
      {children}
    </main>
  );
}

// A page's opening: the words, and beside them from lg what the page shows (a product's mock, a price); on a phone,
// the words first, then the rest.
const heroGrid = "mx-auto grid w-full max-w-page gap-10 px-4 pt-10 pb-16 md:px-6 md:pt-16 md:pb-24 lg:gap-12";
const heroBeside = "lg:grid-cols-2 lg:items-center";
const heroWords = "flex max-w-3xl flex-col gap-6";

/**
 * A page's opening: its one heading, the line under it, what to do next, and beside it what the page shows. A `foot`
 * runs under both, the page's full width: what belongs to the whole opening rather than to the aside.
 */
export function PageHero({
  eyebrow,
  title,
  lede,
  children,
  note,
  aside,
  foot,
}: {
  eyebrow?: string;
  title: React.ReactNode;
  lede: React.ReactNode;
  children?: React.ReactNode;
  note?: React.ReactNode;
  aside?: React.ReactNode;
  foot?: React.ReactNode;
}) {
  return (
    <section>
      <div className={cn(heroGrid, aside && heroBeside)}>
        <div className={heroWords}>
          {eyebrow && <Eyebrow>{eyebrow}</Eyebrow>}
          <h1 className={heading.hero}>{title}</h1>
          <p className={lead}>{lede}</p>
          {(children || note) && (
            <div className="flex flex-wrap items-center gap-3">
              {children}
              {note && <div className="text-sm text-muted-foreground sm:ms-2">{note}</div>}
            </div>
          )}
        </div>
        {aside && <div>{aside}</div>}
        {foot && <div className="lg:col-span-2">{foot}</div>}
      </div>
    </section>
  );
}

/**
 * A page's opening while what it says is decided (home: the landing, or coming soon): PageHero's grid, each line a
 * skeleton in its type (a two-line headline, a lede of two lines, four on a phone), its two buttons, and the mock's
 * box beside it. Shapes only: nothing of the page is in the HTML before it's decided.
 */
export function PageHeroSkeleton() {
  return (
    <LoadingRegion>
      <div className={cn(heroGrid, heroBeside)}>
        <div className={heroWords}>
          <div className={heading.hero}>
            <SkeletonText className="w-full" />
            <SkeletonText className="w-2/3" />
          </div>
          <div className={lead}>
            <SkeletonText className="w-full" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-full sm:hidden" />
            <SkeletonText className="w-1/2" />
          </div>
          <div className="flex flex-wrap gap-3">
            <Skeleton className="h-11 w-36 md:h-10" />
            <Skeleton className="h-11 w-32 md:h-10" />
          </div>
        </div>
        <Skeleton className="h-93 rounded-xl" />
      </div>
    </LoadingRegion>
  );
}

/** The small label above a heading. */
export function Eyebrow({ children }: { children: React.ReactNode }) {
  return <p className="text-sm text-muted-foreground">{children}</p>;
}

/** A section of a page, under its own heading, with what it means under it. */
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
      <div className="mx-auto flex max-w-page flex-col gap-8 px-4 py-12 md:gap-10 md:px-6 md:py-16">
        <div className="flex max-w-3xl flex-col gap-2">
          {eyebrow && <Eyebrow>{eyebrow}</Eyebrow>}
          <h2 id={`${id}-title`} className={heading.section}>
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

/** Points side by side, each a card under its own heading: one column on a phone, up to three on a wide screen. */
export function Points({ items, columns = 3 }: { items: readonly Point[]; columns?: 2 | 3 }) {
  return (
    <ul className={cn("grid gap-4 md:grid-cols-2", columns === 3 && "lg:grid-cols-3")}>
      {items.map((item) => (
        <li key={item.title}>
          <Card className="h-full">
            <CardHeader className="gap-2">
              {item.label && <p className="font-mono text-xs text-muted-foreground">{item.label}</p>}
              <CardTitle>
                <h3 className={heading.card}>{item.title}</h3>
              </CardTitle>
              <CardDescription className="flex flex-col gap-3 text-base text-pretty">{item.body}</CardDescription>
            </CardHeader>
          </Card>
        </li>
      ))}
    </ul>
  );
}

/** A list of short statements, each after a check. */
export function Checklist({ items }: { items: readonly React.ReactNode[] }) {
  return <Checks items={items} />;
}

/**
 * Questions and their answers, each opening in place, drawn as shadcn's accordion. Native details and summary:
 * keyboard and screen reader ready, and no JavaScript.
 */
export function Faq({ items }: { items: readonly { q: string; a: React.ReactNode }[] }) {
  return (
    <div className="max-w-4xl divide-y border-y">
      {items.map((item) => (
        <details key={item.q} className="group">
          <summary className="flex list-none items-center justify-between gap-4 py-4 font-medium hover:underline [&::-webkit-details-marker]:hidden">
            <h3>{item.q}</h3>
            <ChevronDownIcon
              aria-hidden
              className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-180"
            />
          </summary>
          <div className="max-w-measure pb-4 text-pretty text-muted-foreground">{item.a}</div>
        </details>
      ))}
    </div>
  );
}

/** The closing call to action: one heading, one line, and what to do. */
export function Closer({ title, body, children }: { title: string; body: React.ReactNode; children: React.ReactNode }) {
  return (
    <section aria-labelledby="closer-title" className="border-t">
      <div className="mx-auto flex max-w-page flex-col gap-6 px-4 py-16 md:px-6 md:py-20 lg:flex-row lg:items-end lg:justify-between lg:gap-12">
        <div className="flex max-w-3xl flex-col gap-2">
          <h2 id="closer-title" className={heading.section}>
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
            <Link href={link.href} className="group block h-full rounded-xl">
              <Card className="h-full transition-colors group-hover:bg-muted/50">
                <CardHeader>
                  <CardTitle className="text-lg font-semibold tracking-tight">
                    {link.title} <span aria-hidden>&rarr;</span>
                  </CardTitle>
                  <CardDescription className="text-pretty">{link.line}</CardDescription>
                </CardHeader>
              </Card>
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
export const textLink = "font-medium text-primary underline underline-offset-4";

/**
 * The suite's shape: a workspace's apps, some switched on, some off, one of your own, on the core and beside the
 * tools you already have. Drawn, not interactive: a figure, with a caption saying what it shows.
 */
export function Switchboard({ className }: { className?: string }) {
  const rows: { name: string; on: boolean; yours?: boolean }[] = [
    { name: "CRM", on: true },
    { name: "Support desk", on: true },
    { name: "Inventory", on: false },
    { name: "Projects", on: true },
    { name: "Invoicing and payments", on: false },
    { name: "Your own app", on: true, yours: true },
  ];
  return (
    <figure className={cn("flex flex-col gap-3", className)}>
      <div className="flex flex-col gap-2 rounded-xl border bg-muted/40 p-3 text-sm sm:p-4">
        <p className="px-1 pb-1 font-mono text-xs text-muted-foreground">workspace · apps</p>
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
                    row.on ? "justify-end bg-primary" : "justify-start bg-muted",
                  )}
                >
                  <span className="size-4 rounded-full bg-background shadow-sm" />
                </span>
              </span>
            </li>
          ))}
        </ul>
        <div className="mt-1 flex h-14 flex-col items-center justify-center gap-0.5 rounded-lg border border-primary bg-background font-mono text-foreground">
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
