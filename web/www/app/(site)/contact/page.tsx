import Link from "next/link";
import type { Metadata } from "next";

import { NewTabLink } from "@harbinger/ui/components/new-tab-link";

import { DocsLink, MarketingPage, PageHero, Points, Section, textLink } from "../marketing";
import { contactEmail, discordUrl, issuesUrl } from "@/lib/marketing";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { pages } from "@/lib/pages";

export const metadata: Metadata = publicPage(pages.contact);

function Discord() {
  return (
    <NewTabLink href={discordUrl} className={textLink}>
      Join the Discord
    </NewTabLink>
  );
}

const routes = [
  {
    title: "Questions and support",
    body: (
      <>
        <p>
          Support happens in the Harbinger community on Discord. The team that builds Harbinger is in there, and so are
          other people using it, who can often help too. Self-hosting? The docs are the place to start.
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
          Dedicated support, procurement, compliance paperwork or where your data lives; or our programs for startups,
          non-profits, education and open-source projects: write to us, and we&apos;ll take it from there.
        </p>
        <a href={`mailto:${contactEmail}`} className={textLink}>
          {contactEmail}
        </a>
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
