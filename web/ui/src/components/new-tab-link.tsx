import { ArrowUpRightIcon } from "lucide-react";
import type { ComponentProps } from "react";

/**
 * A link that opens in a new tab, and says so: the arrow the site uses for another site, for the eye, and "(opens in a
 * new tab)" for a screen reader, which would otherwise announce a plain link and leave its listener in a tab without
 * a way back. The new page gets neither a handle on this one nor its address (noopener noreferrer). It takes the
 * link's look from its className, as a plain anchor would; the arrow is the text's size and color.
 */
export function NewTabLink({ children, ...props }: Omit<ComponentProps<"a">, "target" | "rel">) {
  return (
    <a {...props} target="_blank" rel="noopener noreferrer">
      {children}
      <ArrowUpRightIcon aria-hidden="true" className="ms-0.5 inline size-[0.9em] align-[-0.05em]" />
      <span className="sr-only"> (opens in a new tab)</span>
    </a>
  );
}
