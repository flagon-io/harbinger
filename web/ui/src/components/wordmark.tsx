import type { ComponentProps, CSSProperties } from "react";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { leadLayout, leadLockup, lockup, mark } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

type WordmarkProps = Omit<ComponentProps<"span">, "children"> & {
  /** Its font size: pixels, or any CSS length. By default the text's, so a text-* class sizes it. */
  size?: number | string;
  /** Hidden from assistive technology, where a label beside it says the name already. */
  decorative?: boolean;
  /** The mark's color, where it differs from the name's: Acid on void, as the brand's lockup may be. */
  markColor?: string;
  /**
   * The lead lockup, for display sizes only (a cap height of 24 pixels or more, about 30-pixel type): the mark stands
   * in for the name's H as a lead letter, 1.3 cap heights tall, the A set clear past its blade's tip.
   */
  lead?: boolean;
};

// The mark's height and the gap after it, in cap heights of the wordmark's face (CSS's cap unit), so they follow
// whatever face --font-wordmark names.
const markHeight = `${lockup.markHeight}cap`;
const gap = `${(lockup.markHeight * lockup.gap * mark.width) / mark.height}cap`;

// The lead lockup's, in cap heights too (brand.ts, leadLayout, says how they're found). The H's margin is less the
// tracking, which CSS adds after every letter, the H's included.
const lead = leadLayout();
const leadWordStyle = {
  marginInlineStart: `-${lead.markWidth}cap`,
  "--wordmark-h-margin": `calc(${lead.hMargin}cap - var(--tracking-wide))`,
} as CSSProperties;

/**
 * Harbinger's lockup: the mark beside the name, on one baseline. The name is real text, "Harbinger", shown in the
 * wordmark's capitals (the --font-wordmark token, Big Shoulders ExtraBold, one place to change it), so it's read and
 * copied as a word; the mark stands on the text's baseline, sized and spaced in the face's own cap heights, in the
 * text's color unless markColor says otherwise. As an inline flex row aligned to baselines, it sits on the baseline of
 * whatever is beside it.
 *
 * With lead, the mark is the name's H. The name is still the one word "Harbinger", so it's read, copied, found and
 * indexed as itself: the word is drawn back under the mark, its H transparent (::first-letter) and given the margin
 * that sets the A where the lead lockup says, and the mark, hidden from assistive technology, is drawn over the H.
 */
export function Wordmark({
  size,
  decorative = false,
  markColor,
  lead: isLead = false,
  className,
  style,
  ...props
}: WordmarkProps) {
  return (
    <span
      className={cn(
        "font-wordmark inline-flex items-baseline leading-none font-extrabold tracking-wide whitespace-nowrap uppercase",
        className,
      )}
      style={{ fontSize: typeof size === "number" ? `${size}px` : size, ...style }}
      aria-hidden={decorative || undefined}
      data-lead={isLead || undefined}
      {...props}
    >
      {isLead ? (
        <>
          <LogoMark size={`${leadLockup.markHeight}cap`} title="" style={{ color: markColor }} />
          <span
            data-slot="wordmark-word"
            className="first-letter:me-(--wordmark-h-margin) first-letter:text-transparent"
            style={leadWordStyle}
          >
            Harbinger
          </span>
        </>
      ) : (
        <>
          <LogoMark size={markHeight} title="" style={{ marginInlineEnd: gap, color: markColor }} />
          Harbinger
        </>
      )}
    </span>
  );
}
