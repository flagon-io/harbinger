import { ArrowUpRightIcon } from "lucide-react";
import type { ComponentProps } from "react";

type NewTabLinkProps = Omit<ComponentProps<"a">, "target" | "rel"> & {
  /**
   * Whether the arrow shows after the label: true by default. Leave it off only on an icon-only link to another
   * company's site, such as a social link's logo, which is plainly somewhere else; the hidden words stay.
   */
  arrow?: boolean;
};

/**
 * A link that opens in a new tab, and says so: the arrow the site uses for another site, for the eye, and "(opens in a
 * new tab)" for a screen reader, which would otherwise announce a plain link and leave its listener in a tab without
 * a way back. The new page gets neither a handle on this one nor its address (noopener noreferrer). It takes the
 * link's look from its className, as a plain anchor would; the arrow is the text's size and color.
 */
export function NewTabLink({ children, arrow = true, ...props }: NewTabLinkProps) {
  return (
    <a {...props} target="_blank" rel="noopener noreferrer">
      {children}
      {arrow && <ArrowUpRightIcon aria-hidden="true" className="ms-0.5 inline size-[0.9em] align-[-0.05em]" />}
      <span className="sr-only"> (opens in a new tab)</span>
    </a>
  );
}
