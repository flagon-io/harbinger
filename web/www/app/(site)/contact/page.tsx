import Link from "next/link";
import type { Metadata } from "next";

import { DocsLink, MarketingPage, PageHero, Points, Section, textLink } from "../marketing";
import { issuesUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Contact",
  description:
    "Where to get help with Harbinger, report a bug or a vulnerability, or talk to Flagon, Inc. about Cloud.",
  path: "/contact",
});

const routes = [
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
    title: "Help self-hosting",
    body: (
      <>
        <p>
          Start with the docs. If they don&apos;t answer it, ask on GitHub, and the answer helps the next person too.
        </p>
        <DocsLink path="/get-started" className={textLink}>
          Read the docs
        </DocsLink>
      </>
    ),
  },
  {
    title: "A security problem",
    body: (
      <>
        <p>Please don&apos;t open a public issue. How to report a vulnerability privately goes on the security page.</p>
        <Link href="/security" className={textLink}>
          Security
        </Link>
      </>
    ),
  },
  {
    title: "Cloud, and everything else",
    body: (
      <p>
        Plans, agreements, partnerships, or a business you&apos;d like to run on Harbinger. A direct address for these
        is on its way; until then, GitHub reaches the team.
      </p>
    ),
  },
];

export default function Contact() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Contact"
        title="Talk to us."
        lede="Harbinger is built in the open, so most conversations start on GitHub. Here's where each kind goes."
      />
      <Section id="routes" title="Where to go.">
        <Points items={routes} columns={2} />
      </Section>
    </MarketingPage>
  );
}
