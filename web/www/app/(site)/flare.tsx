import { CheckIcon } from "lucide-react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Card, CardDescription, CardHeader, CardTitle } from "@harbinger/ui/components/ui/card";
import { tapHeight } from "@harbinger/ui/lib/tap";
import { cn } from "@harbinger/ui/lib/utils";

// The pieces the pages about Harbinger draw with, beside marketing.tsx's: their headings, their buttons, a product's
// mock and a card with a drawing. Each is shadcn's, in the design system's tokens (web/ui's themes/), never a color or
// a face of its own. Server components only, so they ship no JavaScript.

/** shadcn's typography at each of the site's sizes: a page's headline, a section's, and a card's. */
export const heading = {
  hero: "text-4xl font-semibold tracking-tight text-balance lg:text-5xl",
  section: "text-3xl font-semibold tracking-tight text-balance",
  card: "text-xl font-semibold tracking-tight",
} as const;

/** The line under a page's headline: shadcn's lead. */
export const lead = "text-xl text-pretty text-muted-foreground";

/**
 * A link that looks like a button: shadcn's at its large size, the main action in the primary color and the rest
 * outlined, and a finger's 44 pixels tall on a phone.
 */
export function buttonLink(variant: "default" | "outline" = "default", className?: string): string {
  return cn(buttonVariants({ variant, size: "lg" }), tapHeight, className);
}

/** Short statements, each after a check in the primary color. */
export function Checks({ items }: { items: readonly React.ReactNode[] }) {
  return (
    <ul className="flex flex-col gap-4">
      {items.map((item, i) => (
        <li key={i} className="grid grid-cols-[--spacing(5)_minmax(0,1fr)] gap-3 text-pretty">
          <CheckIcon aria-hidden className="mt-0.5 size-5 text-primary" />
          <span>{item}</span>
        </li>
      ))}
    </ul>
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

/** A card with a small drawing over its heading: the drawing on a dark well, the words under it. */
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
    <li>
      <Card className="h-full pt-0">
        <div
          aria-hidden
          className="dark flex h-56 flex-col justify-center overflow-hidden bg-background p-5 text-foreground scheme-dark"
        >
          {drawing}
        </div>
        <CardHeader>
          <CardTitle>
            <h3 className={heading.card}>{title}</h3>
          </CardTitle>
          <CardDescription className="text-base text-pretty">{body}</CardDescription>
        </CardHeader>
      </Card>
    </li>
  );
}
