import type { ComponentProps } from "react";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { lockup, mark } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

type WordmarkProps = Omit<ComponentProps<"span">, "children"> & {
  /** Its font size: pixels, or any CSS length. By default the text's, so a text-* class sizes it. */
  size?: number | string;
  /** Hidden from assistive technology, where a label beside it says the name already. */
  decorative?: boolean;
};

// The mark's height and the gap after it, in cap heights of the wordmark's face (CSS's cap unit), so they follow
// whatever face --font-wordmark names.
const markHeight = `${lockup.markHeight}cap`;
const gap = `${(lockup.markHeight * lockup.gap * mark.width) / mark.height}cap`;

/**
 * Harbinger's lockup: the mark beside the name, on one baseline. The name is real text, set in the wordmark's face
 * (the --font-wordmark token, one place to change it); the mark stands on the text's baseline, sized and spaced in the
 * face's own cap heights, in the text's color. As an inline flex row aligned to baselines, it sits on the baseline of
 * whatever is beside it.
 */
export function Wordmark({ size, decorative = false, className, style, ...props }: WordmarkProps) {
  return (
    <span
      className={cn("font-wordmark inline-flex items-baseline leading-none font-semibold whitespace-nowrap", className)}
      style={{ fontSize: typeof size === "number" ? `${size}px` : size, ...style }}
      aria-hidden={decorative || undefined}
      {...props}
    >
      <LogoMark size={markHeight} title="" style={{ marginInlineEnd: gap }} />
      Harbinger
    </span>
  );
}
