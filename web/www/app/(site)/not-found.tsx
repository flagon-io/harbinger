import Link from "next/link";

import { cta } from "@harbinger/ui/components/cta";
import { RequestedPath } from "@harbinger/ui/components/requested-path";

import { DocsLink, MarketingPage, PageHero, Related } from "./marketing";

// Where to go from a page that isn't here: what Harbinger is, what it costs, and who to ask.
const elsewhere = [
  { href: "/platform", title: "Product", line: "What Harbinger is, and what a workspace runs on." },
  { href: "/pricing", title: "Pricing", line: "Free to start, then pay as you go." },
  { href: "/contact", title: "Contact", line: "Support, bugs and anything else, each to the people who answer it." },
] as const;

// The site's 404, in its header and footer: said once, loudly, in the site's own opening (the streak, the display
// face), with the address that was asked for and the ways on. A page of the site that finds nothing to show gets it in
// this group's layout; an address that matches no page gets it from the root's not-found.tsx, in the same layout.
export default function SiteNotFound() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="404"
        title="This page isn't here."
        lede="The link may be old, or the address mistyped. Harbinger is right where it was."
        note={<RequestedPath />}
      >
        <Link href="/" className={cta()}>
          Go home
        </Link>
        <DocsLink className={cta("secondary")}>Read the docs</DocsLink>
      </PageHero>
      <Related links={elsewhere} />
    </MarketingPage>
  );
}
