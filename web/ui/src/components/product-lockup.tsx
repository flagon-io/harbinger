import { mergeProps } from "@base-ui/react/merge-props";
import { useRender } from "@base-ui/react/use-render";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { lockup, mark, productLockup } from "@harbinger/ui/lib/brand";
import { cn } from "@harbinger/ui/lib/utils";

type ProductLockupProps = Omit<useRender.ComponentProps<"span">, "children"> & {
  /** The product's name, after the slash: "Docs", "Status". */
  product: string;
  /** Its font size: pixels, or any CSS length. By default the text's, so a text-* class sizes it. */
  size?: number | string;
  /** The mark's color, where it differs from the name's: the brand's green (var(--mark)) in a header. */
  markColor?: string;
};

// Measured, as Wordmark's are, in cap heights of the wordmark's face (CSS's cap unit), so they follow whatever face
// --font-wordmark names. The mark is the full lockup's height; the slash is spaced evenly between it and the name, by
// eye (brand.ts says how).
const markHeight = `${lockup.markHeight}cap`;
const markWidth = (lockup.markHeight * mark.width) / mark.height;
const slashStyle = {
  marginInlineStart: `${markWidth * (productLockup.space - productLockup.nudge)}cap`,
  marginInlineEnd: `${markWidth * (productLockup.space + productLockup.nudge)}cap`,
  transform: `translateY(-${productLockup.lift}cap)`,
};

/** What a product's lockup is called, said whole: "Harbinger Docs". */
export function productLabel(product: string) {
  return `Harbinger ${product}`;
}

/**
 * A product of Harbinger's own, such as the docs: the mark, a slash, then the product's name, on one baseline. The mark
 * and the name are sized as the full lockup's mark and word are, so the name sits on the mark's baseline and, being as
 * tall in capitals, on its middle. The slash is muted (the text's color at half strength, so it's quieter on any
 * ground), spaced evenly, unselectable (copying the header gives "Docs", never "/ Docs") and hidden from assistive
 * technology. The mark is in the text's color unless markColor says otherwise.
 *
 * Rendered as something to name, such as a link home (render={<Link href="/" />}) or a dialog's title, that element is
 * labelled "Harbinger Docs" and the mark is hidden inside it. As a plain span, the mark says "Harbinger" itself.
 */
export function ProductLockup({ product, size, markColor, render, className, style, ...props }: ProductLockupProps) {
  const named = render !== undefined;
  return useRender({
    defaultTagName: "span",
    render,
    props: mergeProps<"span">(
      {
        className: cn(
          "font-wordmark inline-flex items-baseline leading-none font-extrabold tracking-wide whitespace-nowrap uppercase",
          className,
        ),
        style: { fontSize: typeof size === "number" ? `${size}px` : size, ...style },
        "aria-label": named ? productLabel(product) : undefined,
        children: (
          <>
            <LogoMark size={markHeight} title={named ? "" : "Harbinger"} style={{ color: markColor }} />
            <span
              aria-hidden
              data-slot="product-lockup-slash"
              className="font-normal opacity-50 select-none"
              style={slashStyle}
            >
              /
            </span>
            {product}
          </>
        ),
      },
      props,
    ),
  });
}
