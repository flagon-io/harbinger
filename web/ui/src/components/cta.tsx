import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { cn } from "@harbinger/ui/lib/utils";

/** Which call to action: the signal, outlined in the text's color, or either drawn on the band. */
export type CtaVariant = "primary" | "secondary" | "band" | "band-secondary";

const variants: Record<CtaVariant, string> = {
  primary: cn(buttonVariants({ variant: "default" }), "bg-clip-border"),
  secondary: cn(
    buttonVariants({ variant: "ghost" }),
    "border-foreground hover:bg-foreground hover:text-background dark:hover:bg-foreground [--cta-edge:var(--foreground)]",
  ),
  band: cn(
    buttonVariants({ variant: "default" }),
    "bg-band-foreground text-band hover:bg-band-foreground/85 [--cta-edge:var(--band-foreground)]",
  ),
  "band-secondary": cn(
    buttonVariants({ variant: "ghost" }),
    "border-band-foreground text-band-foreground hover:bg-band-foreground hover:text-band dark:hover:bg-band-foreground [--cta-edge:var(--band-foreground)]",
  ),
};

/**
 * How big a call to action is: a page's, or a header's. A header's stands beside its other links at their height from
 * lg up, so it leads by its color, cut and edge rather than its size; below lg it's the header's one button, a
 * finger's 44 pixels tall. Its label is in the header's type, like the links beside it: sentence case, untracked and
 * semibold; the capitals are a page's. Among its neighbors its edge counts as part of it: a margin below as deep as
 * the edge lifts the button by half of it, so the button and its edge together sit on the row's midline, and one as
 * wide on its left keeps the edge as far from the link before it as the button would be without one.
 */
export type CtaSize = "page" | "header";

const sizes: Record<CtaSize, string> = {
  page: "h-11 border-2 px-6",
  header:
    "ms-[round(var(--cta-offset),1px)] mb-[round(var(--cta-offset),1px)] h-11 border-2 px-6 font-semibold [--cta-case:none] [--cta-tracking:normal] lg:h-9 lg:border lg:px-4",
};

/**
 * A call to action, for a link on the pages about Harbinger: shadcn's button at the brand's louder intensity (the cta
 * utility: its deeper cut corners, and its label's case and tracking), a finger's 44 pixels tall, bold, with a heavy
 * border. The primary is the signal; the secondary is outlined in the text's color, and on the band, in the band's
 * text color. shadcn's sizes stop at 40 pixels and its outline is a hairline, so these are ours; the app keeps
 * shadcn's sizes.
 *
 * shadcn override: marketing-cta
 */
export function cta(variant: CtaVariant = "primary", className?: string, size: CtaSize = "page"): string {
  return cn(variants[variant], "cta gap-2 text-sm font-bold", sizes[size], className);
}
