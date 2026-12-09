import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { Closer, MarketingPage, PageHero, Section, textLink } from "../marketing";
import { flagonUrl, repoUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "About",
  description:
    "Harbinger is a product of Flagon, Inc.: why it exists, what the name means, and how an open source business suite and a hosted cloud fit together.",
  path: "/about",
});

export default function About() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="About"
        title="A product of Flagon, Inc."
        lede="Harbinger is built and owned by Flagon, Inc., and open source under the MIT License. This is why it exists, and why it's called what it is."
      />
      <Section id="why" eyebrow="Why it exists" title="A business shouldn't run on a dozen tools that don't agree.">
        <div className="flex max-w-measure flex-col gap-4 text-lg text-pretty text-muted-foreground">
          <p>
            A CRM here, a support desk there, inventory in one place, invoices in another, a spreadsheet holding it all
            together. Most businesses run on tools stitched together until the seams are the job, and the biggest
            all-in-one suites ask for a fortune and a year to set up.
          </p>
          <p>
            Harbinger is the whole suite in one place: sales, service, marketing, operations, work, people, finance and
            insight, as modules you switch on, on one core that keeps them consistent. Use it as it comes, extend it
            when you need more, and keep your other tools connected until you&apos;re ready to let them go.
          </p>
          <p>
            It&apos;s open source because a business shouldn&apos;t have to trust a black box with how it runs, and
            every feature is on every plan because security shouldn&apos;t be an upsell. It has a hosted cloud because
            most businesses would rather not run servers, and because that&apos;s what pays for the work.
          </p>
        </div>
      </Section>
      <Section id="name" eyebrow="The name" title="What comes first." muted>
        <div className="flex max-w-measure flex-col gap-4 text-lg text-pretty text-muted-foreground">
          <p>
            A harbinger is what arrives ahead of what&apos;s coming: the first sign, the forerunner. Harbinger is built
            to be there first, before the next hire, the next product line, the next thing your business takes on.
          </p>
          <p>
            It&apos;s also a fair description of the job: be ready for what your business does next, before it gets
            there.
          </p>
        </div>
      </Section>
      <Section id="flagon" eyebrow="Flagon, Inc." title="Who builds it.">
        <div className="flex max-w-measure flex-col gap-4 text-lg text-pretty text-muted-foreground">
          <p>
            <a href={flagonUrl} className={textLink}>
              Flagon, Inc.
            </a>{" "}
            builds software and keeps it running. Harbinger is built in the open: every change is a pull request in the{" "}
            <a href={repoUrl} className={textLink}>
              repository
            </a>
            .
          </p>
        </div>
      </Section>
      <Closer
        title="Say hello."
        body="Questions, ideas, or a business you'd like to run on Harbinger: we'd like to hear it."
      >
        <Link href="/contact" className={buttonVariants({ size: "lg" })}>
          Contact
        </Link>
        <Link href="/platform" className={buttonVariants({ size: "lg", variant: "outline" })}>
          See the modules
        </Link>
      </Closer>
    </MarketingPage>
  );
}
