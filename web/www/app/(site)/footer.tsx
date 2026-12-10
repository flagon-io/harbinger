import Link from "next/link";
import { connection } from "next/server";
import { type CSSProperties, Suspense } from "react";

import { comingSoon, resourceUrl } from "@harbinger/config";
import { CompactFooter } from "@harbinger/ui/components/compact-footer";
import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import { SocialIcon } from "@harbinger/ui/components/social-icon";
import { type SocialLogo, brandColor, hasSocialIcon, socialIcons } from "@harbinger/ui/lib/social-icons";
import { Wordmark } from "@harbinger/ui/components/wordmark";

import { flagonUrl, licenseUrl, repoUrl, socialLinks, trademarksUrl } from "@/lib/marketing";
import { docsUrl } from "@/lib/site";

// The site's footer: a little about Harbinger and where to find the people building it, what else the site has, then
// the design system's compact footer, signed with the mark, for the copyright and the fine print. Before launch, only
// the copyright: every other page redirects home.
//
// What's decided per request (one image runs in every environment) is only whether it's coming soon, the docs' address,
// the status page's (STATUS_PAGE_URL, left out where the install has none) and the year, so the footer streams in, but
// its fallback is the same footer with those left blank: the docs and status links as their text, the year as
// invisible digits of the same width. Nothing moves when the real one lands, but for an install without a status page.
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
          <p>
            &copy; <span className="tabular-nums">{year}</span> Flagon, Inc.
          </p>
        </div>
      </footer>
    );
  }
  return <SiteFooter docs={docsUrl()} status={resourceUrl(process.env, "status")} year={year} />;
}

type FooterLink = { label: string; href: string } | { label: string; docs: string } | { label: string; status: true };

const linkClass = "text-foreground hover:text-brand";

const columns: { title: string; links: FooterLink[] }[] = [
  {
    title: "Product",
    links: [
      { label: "Modules", href: "/platform" },
      { label: "Cloud", href: "/cloud" },
      { label: "Pricing", href: "/pricing" },
      { label: "Changelog", href: "/changelog" },
      { label: "Status", status: true },
    ],
  },
  {
    title: "Open source",
    links: [
      { label: "Why open source", href: "/open-source" },
      { label: "GitHub", href: repoUrl },
      { label: "Docs", docs: "" },
      { label: "API reference", docs: "/api/reference" },
    ],
  },
  {
    title: "Company",
    links: [
      { label: "About", href: "/about" },
      { label: "Contact", href: "/contact" },
      { label: "Trademarks", href: trademarksUrl },
      { label: "Flagon, Inc.", href: flagonUrl },
    ],
  },
];

// The fine print, on the compact footer's right, as at the foot of the docs.
const finePrint = [
  { label: "Terms", href: "/terms" },
  { label: "Privacy", href: "/privacy" },
  { label: "Security", href: "/security" },
  { label: "MIT License", href: licenseUrl },
];

// The open site's footer. Without docs (the fallback, before the address is known) a docs link is its text alone, at
// the same place and size, and so is Status; with the addresses known, Status is left out where status is null.
function SiteFooter({ docs, status, year }: { docs?: string; status?: string | null; year?: number }) {
  return (
    <footer className="border-t">
      <div className="mx-auto flex max-w-page flex-col gap-12 px-4 pt-14 pb-10 md:px-6 lg:flex-row lg:justify-between">
        <div className="flex flex-col gap-6">
          <Link href="/" className="flex w-fit">
            <Wordmark markColor="var(--mark)" size="1.75rem" />
          </Link>
          <p className="max-w-2xs type-display text-4xl/display">The platform a business runs on.</p>
          <Community />
        </div>
        <nav aria-label="Footer" className="grid grid-cols-2 gap-x-8 gap-y-10 sm:grid-cols-3 lg:gap-x-16">
          {columns.map((column) => (
            <div key={column.title} className="flex flex-col gap-4 text-sm">
              <h2 className="text-xs font-bold tracking-widest text-muted-foreground uppercase">{column.title}</h2>
              <ul className="flex flex-col gap-3">
                {column.links
                  .filter((link) => !("status" in link) || status !== null)
                  .map((link) => (
                    <li key={link.label}>
                      <FooterAnchor link={link} docs={docs} status={status} />
                    </li>
                  ))}
              </ul>
            </div>
          ))}
        </nav>
      </div>
      <CompactFooter as="div" home="/" links={finePrint} year={year ?? null} />
    </footer>
  );
}

const socialClass = "inline-flex h-11 min-w-11 items-center justify-center rounded-md px-2";

// Where to find the people building Harbinger: a line saying what's there, then the logo of each social network, in
// socialLinks' order. One that's on is a link that opens a new tab, somewhere people go and come back from, and says
// so to a screen reader; it shows no arrow, as another company's logo is plainly another site. Its logo is muted (or
// the text's full color, for a company that allows only its own colors), in its network's color on hover and focus,
// in a target at least 44px square whose logo lines up with the text above it. One that's off shows where Harbinger
// will be: its logo dimmed in the same box, not a link, so it's neither focusable nor clickable, and named as coming
// soon for a screen reader. A network without a logo shows nothing.
function Community() {
  const entries = socialLinks.flatMap(({ network, label, owner = "Harbinger", href, enabled }) => {
    if (!hasSocialIcon(network)) return [];
    const logo: SocialLogo = socialIcons[network];
    const rest = logo.ownColorsOnly ? "text-foreground" : "text-muted-foreground";
    return [
      { network, name: `${owner} on ${label}`, href: enabled ? href : undefined, logo, rest, color: brandColor(logo) },
    ];
  });
  if (!entries.some(({ href }) => href)) return null;
  return (
    <div className="flex max-w-xs flex-col gap-2">
      <p className="text-sm text-muted-foreground">
        Join the community: questions, the roadmap and release notes, in the open.
      </p>
      <ul className="-ms-2 flex flex-wrap gap-1">
        {entries.map(({ network, name, href, logo, rest, color }) => (
          <li key={network}>
            {href ? (
              <NewTabLink
                href={href}
                arrow={false}
                style={color ? ({ "--social": color } as CSSProperties) : undefined}
                className={`${socialClass} ${rest} transition-colors outline-none focus-visible:ring-3 focus-visible:ring-ring/50 ${color ? "hover:text-(--social) focus-visible:text-(--social)" : "hover:text-foreground focus-visible:text-foreground"}`}
              >
                <SocialIcon logo={logo} size="1.5rem" />
                <span className="sr-only">{name}</span>
              </NewTabLink>
            ) : (
              <span role="img" aria-label={`${name}, coming soon`} className={`${socialClass} ${rest} opacity-50`}>
                <SocialIcon logo={logo} size="1.5rem" />
              </span>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

// A page here is a Link; another site, a plain anchor; the docs and the status page, an anchor once their address is
// known.
function FooterAnchor({ link, docs, status }: { link: FooterLink; docs?: string; status?: string | null }) {
  if ("status" in link) {
    return status ? (
      <a href={status} className={linkClass}>
        {link.label}
      </a>
    ) : (
      <span className={linkClass}>{link.label}</span>
    );
  }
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
