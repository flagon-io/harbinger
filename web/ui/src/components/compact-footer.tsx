import { LogoMark } from "@harbinger/ui/components/logo-mark";

type CompactFooterProps = {
  /** Where the mark goes: Harbinger's site, in this environment. */
  home: string;
  /** The fine print, in order: each link's label and where it goes. */
  links: readonly { label: string; href: string }[];
  /**
   * The element it is: a page's footer by default, or a div when it's the last row of a larger footer (marketing's),
   * which is the page's footer itself.
   */
  as?: "footer" | "div";
  /**
   * The copyright's year: this one by default. Null holds its place with invisible digits of the same width, for a
   * fallback rendered before the year is known, so nothing moves when it arrives.
   */
  year?: number | null;
};

/**
 * The smaller footer, signed with the mark, in the true middle, linking home; the copyright on the left and the fine
 * print on the right. The whole footer of a page outside marketing (the docs'), and the last row of marketing's. On a
 * phone it stacks, centered, the mark first. Three columns, the outer two equal, so the mark is centered whatever sits
 * beside it.
 *
 * The mark is 1.25rem, the line's height: a CSS length, so it's the full drawing (a number under 24 draws the version
 * hinted for 16 pixels, which would blur at 20). Muted like the text beside it; the brand's color on hover and focus.
 */
export function CompactFooter({
  home,
  links,
  as: Element = "footer",
  year = new Date().getFullYear(),
}: CompactFooterProps) {
  return (
    <Element className="border-t">
      <div className="max-w-page text-muted-foreground mx-auto grid grid-cols-1 items-center justify-items-center gap-4 px-4 py-6 text-sm md:grid-cols-[1fr_auto_1fr] md:px-6">
        <p className="text-center md:justify-self-start">
          &copy; <span className="tabular-nums">{year ?? <span className="invisible">0000</span>}</span> Flagon, Inc.
        </p>
        <a
          href={home}
          aria-label="Harbinger"
          className="hover:text-brand focus-visible:text-brand focus-visible:ring-ring/50 order-first inline-flex rounded-sm p-1 transition-colors outline-none focus-visible:ring-3 md:order-0"
        >
          <LogoMark size="1.25rem" title="" />
        </a>
        <nav aria-label="Fine print" className="flex flex-wrap justify-center gap-x-6 gap-y-2 md:justify-self-end">
          {links.map((link) => (
            <a key={link.href} href={link.href} className="hover:text-foreground">
              {link.label}
            </a>
          ))}
        </nav>
      </div>
    </Element>
  );
}
