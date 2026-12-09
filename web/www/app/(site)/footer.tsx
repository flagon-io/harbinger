import Link from "next/link";
import { connection } from "next/server";
import { Suspense } from "react";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";
import { Separator } from "@harbinger/ui/components/ui/separator";
import { Wordmark } from "@harbinger/ui/components/wordmark";

import { discordUrl, flagonUrl, licenseUrl, repoUrl, trademarksUrl } from "@/lib/marketing";

// The site's footer: a little about Harbinger, what else the site has, then the fine print. Before launch, only the
// copyright: every other page redirects home.
//
// What's decided per request (one image runs in every environment) is only whether it's coming soon, the docs' address
// and the year, so the footer streams in, but its fallback is the same footer with those left blank: the docs links as
// their text, the year as invisible digits of the same width. Nothing moves when the real one lands.
export function Footer() {
  return (
    <Suspense fallback={<SiteFooter />}>
      <LiveFooter />
    </Suspense>
  );
}

async function LiveFooter() {
  await connection();
  const year = new Date().getFullYear();
  if (comingSoon(process.env)) {
    return (
      <footer className="border-t">
        <div className="mx-auto max-w-page px-4 py-6 text-sm text-muted-foreground md:px-6">
          <Copyright year={year} />
        </div>
      </footer>
    );
  }
  return <SiteFooter docs={siteUrls(loadEnvironment(process.env)).docs} year={year} />;
}

function Copyright({ year }: { year?: number }) {
  return (
    <p>
      &copy; <span className="tabular-nums">{year ?? <span className="invisible">0000</span>}</span> Flagon, Inc.
    </p>
  );
}

type FooterLink = { label: string; href: string } | { label: string; docs: string };

const linkClass = "text-foreground hover:text-brand";

// The lockup's font size, in hundredths of its container's width, that makes it as wide as the container: the name and
// the mark together are 5.65 times their font size wide in the wordmark's face, so a little under 100 / 5.65.
const wordmarkFill = 17.6;

// The open site's footer. Without docs (the fallback, before the address is known) a docs link is its text alone, at
// the same place and size.
function SiteFooter({ docs, year }: { docs?: string; year?: number }) {
  const columns: { title: string; links: FooterLink[] }[] = [
    {
      title: "Product",
      links: [
        { label: "Modules", href: "/platform" },
        { label: "Cloud", href: "/cloud" },
        { label: "Pricing", href: "/pricing" },
        { label: "Changelog", href: "/changelog" },
      ],
    },
    {
      title: "Open source",
      links: [
        { label: "GitHub", href: repoUrl },
        { label: "Docs", docs: "" },
        { label: "API reference", docs: "/api/reference" },
        { label: "Contributing", href: "/open-source#contributing" },
      ],
    },
    {
      title: "Company",
      links: [
        { label: "About", href: "/about" },
        { label: "Contact", href: "/contact" },
        { label: "Community", href: discordUrl },
        { label: "Flagon, Inc.", href: flagonUrl },
      ],
    },
    {
      title: "Legal",
      links: [
        { label: "Terms", href: "/terms" },
        { label: "Privacy", href: "/privacy" },
        { label: "Security", href: "/security" },
        { label: "Trademarks", href: trademarksUrl },
      ],
    },
  ];
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-page flex-col gap-12 px-4 pt-14 pb-10 md:px-6 lg:flex-row lg:justify-between">
        <p className="max-w-2xs type-display text-4xl/display">The platform a business runs on.</p>
        <nav aria-label="Footer" className="grid grid-cols-2 gap-x-8 gap-y-10 sm:grid-cols-4 lg:gap-x-16">
          {columns.map((column) => (
            <div key={column.title} className="flex flex-col gap-4 text-sm">
              <h2 className="text-xs font-bold tracking-widest text-muted-foreground uppercase">{column.title}</h2>
              <ul className="flex flex-col gap-3">
                {column.links.map((link) => (
                  <li key={link.label}>
                    <FooterAnchor link={link} docs={docs} />
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
      </div>
      {/* The lockup, the page's width: the name sized to its container (cqi), so it fills it at every width. */}
      <div className="@container mx-auto max-w-page px-4 md:px-6">
        <Link href="/" className="flex">
          <Wordmark markColor="var(--mark)" size={`${wordmarkFill}cqi`} />
        </Link>
      </div>
      <Separator className="mt-8" />
      <div className="mx-auto flex max-w-page flex-col gap-3 px-4 py-6 text-sm text-muted-foreground md:flex-row md:items-center md:justify-between md:px-6">
        <Copyright year={year} />
        <p>
          Open source under the{" "}
          <a href={licenseUrl} className="underline underline-offset-4 hover:text-foreground">
            MIT License
          </a>
          .
        </p>
      </div>
    </footer>
  );
}

// A page here is a Link; another site, a plain anchor; the docs, an anchor once their address is known.
function FooterAnchor({ link, docs }: { link: FooterLink; docs?: string }) {
  if ("docs" in link) {
    return docs === undefined ? (
      <span className={linkClass}>{link.label}</span>
    ) : (
      <a href={`${docs}${link.docs}`} className={linkClass}>
        {link.label}
      </a>
    );
  }
  return link.href.startsWith("/") ? (
    <Link href={link.href} className={linkClass}>
      {link.label}
    </Link>
  ) : (
    <a href={link.href} className={linkClass}>
      {link.label}
    </a>
  );
}
