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
 * A call to action, for a link on the pages about Harbinger: shadcn's button at the brand's louder intensity (the cta
 * utility: its deeper cut corners, and its label's case and tracking), a finger's 44 pixels tall, bold, with a heavy
 * border. The primary is the signal; the secondary is outlined in the text's color, and on the band, in the band's
 * text color. shadcn's sizes stop at 40 pixels and its outline is a hairline, so these are ours; the app keeps
 * shadcn's sizes.
 *
 * shadcn override: marketing-cta
 */
export function cta(variant: CtaVariant = "primary", className?: string): string {
  return cn(variants[variant], "cta h-11 gap-2 border-2 px-6 text-sm font-bold", className);
}
