import type { ComponentProps } from "react";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { lockup, mark } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

type WordmarkProps = Omit<ComponentProps<"span">, "children"> & {
  /** Its font size: pixels, or any CSS length. By default the text's, so a text-* class sizes it. */
  size?: number | string;
  /** Hidden from assistive technology, where a label beside it says the name already. */
  decorative?: boolean;
  /** The mark's color, where it differs from the name's: Acid on void, as the brand's lockup may be. */
  markColor?: string;
};

// The mark's height and the gap after it, in cap heights of the wordmark's face (CSS's cap unit), so they follow
// whatever face --font-wordmark names.
const markHeight = `${lockup.markHeight}cap`;
const gap = `${(lockup.markHeight * lockup.gap * mark.width) / mark.height}cap`;

/**
 * Harbinger's lockup: the mark beside the name, on one baseline. The name is real text, "Harbinger", shown in the
 * wordmark's capitals (the --font-wordmark token, Big Shoulders ExtraBold, one place to change it), so it's read and
 * copied as a word; the mark stands on the text's baseline, sized and spaced in the face's own cap heights, in the
 * text's color unless markColor says otherwise. As an inline flex row aligned to baselines, it sits on the baseline of
 * whatever is beside it. The name is always written out in full: the mark never stands in for one of its letters.
 */
export function Wordmark({ size, decorative = false, markColor, className, style, ...props }: WordmarkProps) {
  return (
    <span
      className={cn(
        "font-wordmark inline-flex items-baseline leading-none font-extrabold tracking-wide whitespace-nowrap uppercase",
        className,
      )}
      style={{ fontSize: typeof size === "number" ? `${size}px` : size, ...style }}
      aria-hidden={decorative || undefined}
      {...props}
    >
      <LogoMark size={markHeight} title="" style={{ marginInlineEnd: gap, color: markColor }} />
      Harbinger
    </span>
  );
}
