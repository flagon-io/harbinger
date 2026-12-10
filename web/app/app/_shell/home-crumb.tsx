import Link from "next/link";

import { LogoMark } from "@harbinger/ui/components/logo-mark";
import { BreadcrumbItem, BreadcrumbLink, BreadcrumbSeparator } from "@harbinger/ui/components/ui/breadcrumb";

// The first crumb of a page's header inside the product, a workspace's or your settings': the mark alone, never the
// full lockup, since you've learned the name by now and the room is the workspace's. A link home ("Harbinger home"):
// in a workspace, its own pages and its settings, to that workspace (href); in your settings, which are no
// workspace's, to / (home), which opens your workspace or, in several, the picker, never prefetched, as no link home
// is (linkPrefetch). Its hit area reaches past the mark to a finger's 44 pixels without moving it. The mark is in the
// brand's mark color (--mark), as it is in every header.
export function HomeCrumb({ href = "/" }: { href?: string }) {
  return (
    <>
      <BreadcrumbItem>
        <BreadcrumbLink
          className="relative text-foreground after:absolute after:-inset-3.5"
          render={<Link href={href} prefetch={href === "/" ? false : undefined} />}
        >
          {/* 16 pixels: the hinted drawing on its own grid, whole pixels sharp. */}
          <LogoMark size={16} title="Harbinger home" className="text-mark" />
        </BreadcrumbLink>
      </BreadcrumbItem>
      <BreadcrumbSeparator />
    </>
  );
}
