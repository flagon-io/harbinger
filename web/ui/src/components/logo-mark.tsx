import type { SVGProps } from "react";

import { mark, markSmall } from "@harbinger/ui/lib/brand";

type LogoMarkProps = Omit<SVGProps<SVGSVGElement>, "children" | "viewBox"> & {
  /** Its height: pixels, or any CSS length. 1em by default, so it follows the text around it. */
  size?: number | string;
  /**
   * What a screen reader says: "Harbinger" by default. Pass "" where the name is already said beside it (a link that
   * has its own label, the wordmark), and the mark is hidden from assistive technology.
   */
  title?: string;
};

/**
 * Harbinger's mark, Reaper: an H whose crossbar is a scythe blade, raised mid-swing. One flat color, the text's
 * (currentColor), so it takes the theme with the words around it. Under 24 pixels it draws the hinted version, made
 * for a 16-pixel grid. Its box is tight to the shape, and its bottom edge is the stems' feet: the baseline.
 */
export function LogoMark({ size = "1em", title = "Harbinger", ...props }: LogoMarkProps) {
  const small = typeof size === "number" && size < 24;
  const height = typeof size === "number" ? `${size}px` : size;
  const width = small ? height : `calc(${height} * ${mark.width / mark.height})`;
  const label = title ? { role: "img", "aria-label": title } : { "aria-hidden": true };
  return (
    <svg
      viewBox={small ? `0 0 ${markSmall.size} ${markSmall.size}` : `0 0 ${mark.width} ${mark.height}`}
      fill="currentColor"
      focusable="false"
      {...label}
      {...props}
      style={{ width, height, flex: "none", ...props.style }}
    >
      {title && <title>{title}</title>}
      <path d={small ? markSmall.d : mark.d} />
    </svg>
  );
}
