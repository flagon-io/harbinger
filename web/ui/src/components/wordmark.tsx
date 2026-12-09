import type { SVGProps } from "react";

import { mark } from "@harbinger/ui/lib/brand";
import { arbinger, besideLockup, capitalH, letterLockup, metrics } from "@harbinger/ui/lib/wordmark-outlines";

type WordmarkProps = Omit<SVGProps<SVGSVGElement>, "children" | "viewBox"> & {
  /**
   * - letter (the default): the mark is the H of Harbinger. For headers, the sign-in page, anywhere the name is said.
   * - beside: the mark, then the whole word, for where the H as a mark would read wrong (beside another name, or
   *   stacked over a line of type).
   */
  variant?: "letter" | "beside";
  /**
   * Its font size: pixels, or any CSS length. It's set as Cormorant Garamond Bold would be at that size (the same cap
   * height, x-height and baseline), so it inherits the text's size by default and sits on its baseline.
   */
  size?: number | string;
  /** What a screen reader says: "Harbinger" by default. Pass "" where a label beside it says it already. */
  title?: string;
};

const em = (units: number) => `${units / 1000}em`;

/**
 * Harbinger's name, drawn: the mark and the letters as outlines, in the text's color (currentColor), so it needs no
 * font and looks the same everywhere. Its box runs from the ascender to the descender, and its baseline is the text's,
 * inline or in a flex row aligned to baselines.
 */
export function Wordmark({ variant = "letter", size, title = "Harbinger", ...props }: WordmarkProps) {
  const { ascender, descender, cap } = metrics;
  const beside = variant === "beside";
  // The mark beside the word stands a cap height and a half tall, centered on the cap height, so it reaches above
  // the ascenders.
  const markHeight = mark.height * besideLockup.markScale;
  const top = beside ? Math.max(ascender, cap / 2 + markHeight / 2) : ascender;
  const wordX = beside ? mark.width * besideLockup.markScale + besideLockup.gap : letterLockup.arbingerX;
  const width = beside ? wordX + capitalH.advance + arbinger.width : letterLockup.width;
  const label = title ? { role: "img", "aria-label": title } : { "aria-hidden": true };
  return (
    <svg
      viewBox={`0 ${-top} ${width} ${top + descender}`}
      fill="currentColor"
      focusable="false"
      {...label}
      {...props}
      style={{
        fontSize: typeof size === "number" ? `${size}px` : size,
        width: em(width),
        height: em(top + descender),
        // The box's bottom edge is the descender; pulled up to the baseline, it lines up with the text beside it.
        marginBottom: em(-descender),
        flex: "none",
        ...props.style,
      }}
    >
      {title && <title>{title}</title>}
      {beside ? (
        <>
          <path transform={`translate(0 ${-(cap / 2 + markHeight / 2)}) scale(${besideLockup.markScale})`} d={mark.d} />
          <path transform={`translate(${wordX} 0)`} d={capitalH.d} />
          <path transform={`translate(${wordX + capitalH.advance} 0)`} d={arbinger.d} />
        </>
      ) : (
        <>
          <path transform={`translate(0 ${-mark.height})`} d={mark.d} />
          <path transform={`translate(${wordX} 0)`} d={arbinger.d} />
        </>
      )}
    </svg>
  );
}
