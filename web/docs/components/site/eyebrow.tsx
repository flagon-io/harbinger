import { cn } from "@harbinger/ui/lib/utils";

/** The small line above a page's title: the section it's in, quiet, in the muted text color. */
export function Eyebrow({ className, children }: { className?: string; children: React.ReactNode }) {
  return <p className={cn("text-sm text-muted-foreground", className)}>{children}</p>;
}
