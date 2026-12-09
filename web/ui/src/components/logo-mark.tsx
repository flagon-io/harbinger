import { cn } from "cn";

// Harbinger's mark, until it has a drawn one: the initial, in the display face, on the foreground's color.
export function LogoMark({ className }: { className?: string }) {
  return (
    <span
      aria-hidden="true"
      className={cn(
        "bg-foreground font-display text-background flex size-12 items-center justify-center rounded-xl text-3xl",
        className,
      )}
    >
      H
    </span>
  );
}
