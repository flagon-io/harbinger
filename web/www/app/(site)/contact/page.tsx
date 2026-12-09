import Link from "next/link";
import type { Metadata } from "next";

import { DocsLink, MarketingPage, PageHero, Points, Section, textLink } from "../marketing";
import { discordUrl, issuesUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Contact",
  description:
    "Where to get help with Harbinger: the Discord community for questions and support, GitHub for bugs, and the security page for vulnerabilities.",
  path: "/contact",
});

// The Discord community: a link once its invite is published (discordUrl), its name and a note until then.
function Discord() {
  return discordUrl ? (
    <a href={discordUrl} className={textLink}>
      Join the Discord
    </a>
  ) : (
    <p className="text-sm font-medium text-foreground">Discord invite coming.</p>
  );
}

const routes = [
  {
    title: "Questions and support",
    body: (
      <>
        <p>
          Support happens in the Harbinger community on Discord, for Cloud and self-hosting alike, where the people who
          build it hang out too. Self-hosting? The docs are the place to start.
        </p>
        <Discord />
        <DocsLink path="/get-started" className={textLink}>
          Read the docs
        </DocsLink>
      </>
    ),
  },
  {
    title: "Something's broken",
    body: (
      <>
        <p>
          Bugs and requests go in the repository&apos;s issues, where everyone can see what&apos;s known and what&apos;s
          planned.
        </p>
        <a href={issuesUrl} className={textLink}>
          Open an issue
        </a>
      </>
    ),
  },
  {
    title: "Enterprise and programs",
    body: (
      <>
        <p>
          Custom SLAs, contracts, compliance paperwork or where your data lives; or our programs for startups,
          non-profits, education and open-source projects. A direct address for these is on its way; until then, say
          hello on Discord and we&apos;ll take it somewhere private.
        </p>
        <Discord />
      </>
    ),
  },
  {
    title: "A security problem",
    body: (
      <>
        <p>Please don&apos;t post it in public. How to report a vulnerability privately goes on the security page.</p>
        <Link href="/security" className={textLink}>
          Security
        </Link>
      </>
    ),
  },
];

export default function Contact() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Contact"
        title="Talk to us."
        lede="Harbinger is built in the open, so most conversations happen in the open too: on Discord, and on GitHub. Here's where each kind goes."
      />
      <Section id="routes" title="Where to go.">
        <Points items={routes} columns={2} />
      </Section>
    </MarketingPage>
  );
}
