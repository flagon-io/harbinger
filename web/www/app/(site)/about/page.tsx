import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { Closer, MarketingPage, PageHero, Section, textLink } from "../marketing";
import { flagonUrl, repoUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "About",
  description:
    "Harbinger is a product of Flagon, Inc.: why it exists, what the name means, and how an open source platform and a hosted cloud fit together.",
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
      <Section id="why" eyebrow="Why it exists" title="Every business ends up building the same things.">
        <div className="flex max-w-measure flex-col gap-4 text-lg text-pretty text-muted-foreground">
          <p>
            Accounts, permissions, a place for the data, an API, the plumbing that keeps one customer&apos;s records
            away from another&apos;s. Every business needs them, and most get them by stitching tools together until the
            seams are the job.
          </p>
          <p>
            Harbinger builds those parts once, in a core that knows nothing about any particular business, and lets
            modules do the rest. The core stays the same for everyone. The modules are free to be exactly what their
            business needs.
          </p>
          <p>
            It&apos;s open source because a business shouldn&apos;t have to trust a black box with how it runs. It has a
            hosted cloud because most businesses would rather not run servers, and because that&apos;s what pays for the
            work.
          </p>
        </div>
      </Section>
      <Section id="name" eyebrow="The name" title="What comes first." muted>
        <div className="flex max-w-measure flex-col gap-4 text-lg text-pretty text-muted-foreground">
          <p>
            A harbinger is what arrives ahead of what&apos;s coming: the first sign, the forerunner. The platform is the
            part that has to be there first, before the modules, before the business on top of it.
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
          See the platform
        </Link>
      </Closer>
    </MarketingPage>
  );
}
