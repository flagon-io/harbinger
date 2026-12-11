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
// --font-wordmark names. The mark and the name are the full lockup's, mark, gap and all; the slash is spaced evenly
// between the name and the product's (brand.ts says how).
const markHeight = `${lockup.markHeight}cap`;
const markWidth = (lockup.markHeight * mark.width) / mark.height;
const gap = `${markWidth * lockup.gap}cap`;
const slashStyle = {
  marginInline: `${markWidth * productLockup.space}cap`,
  transform: `translateY(-${productLockup.lift}cap)`,
};

/** What a product's lockup is called, said whole: "Harbinger Docs". */
export function productLabel(product: string) {
  return `Harbinger ${product}`;
}

/**
 * A product of Harbinger's own, such as the docs: Harbinger's lockup (the mark and the name, written in full, as the
 * brand always is), a slash, then the product's name, on one baseline. The product's name is set as Harbinger's is, in
 * the wordmark's capitals. The slash is muted (the text's color at half strength, so it's quieter on any ground),
 * spaced evenly, unselectable and hidden from assistive technology, so copying the header gives "Harbinger Docs",
 * never "Harbinger / Docs". The mark is in the text's color unless markColor says otherwise.
 *
 * Rendered as something to name, such as a link home (render={<Link href="/" />}) or a dialog's title, that element is
 * labelled "Harbinger Docs". The mark is always hidden: the name beside it says "Harbinger".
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
            <LogoMark size={markHeight} title="" style={{ marginInlineEnd: gap, color: markColor }} />
            Harbinger
            <span
              aria-hidden
              data-slot="product-lockup-slash"
              className="font-normal opacity-50 select-none"
              style={slashStyle}
            >
              /
            </span>
            <span data-slot="product-lockup-space" className="sr-only">
              {" "}
            </span>
            {product}
          </>
        ),
      },
      props,
    ),
  });
}
