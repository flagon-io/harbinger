import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import { Checklist, Closer, MarketingPage, PageHero, Points, Related, Section } from "../marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Harbinger Cloud",
  description:
    "Harbinger, hosted by the people who build it. Hosting, upgrades, backups and security handled for you, on the same open source code you could run yourself.",
  path: "/cloud",
});

const handled = [
  {
    title: "Hosting",
    body: "Your workspace runs on infrastructure we operate and watch. Nothing to provision, nothing to keep alive at 3 a.m.",
  },
  {
    title: "Upgrades",
    body: "New releases arrive on their own, their migrations run beside the old code, so an upgrade is never an outage you had to plan for.",
  },
  {
    title: "Backups",
    body: "Your data is backed up and restorable, and restores get rehearsed, because a backup nobody has restored is only a hope.",
  },
  {
    title: "Security",
    body: "Patches applied as they're published, secrets kept out of logs, every connection over HTTPS, and workspaces isolated by the database itself.",
  },
  {
    title: "Monitoring",
    body: "Errors and slow requests reach us before they reach you. Every request carries an ID, so a report that quotes it leads straight to the cause.",
  },
  {
    title: "Your data, portable",
    body: "Cloud runs the code that's public, so you're never locked in. If you'd rather run it yourself one day, you can.",
  },
];

export default function Cloud() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Harbinger Cloud"
        title="We run it. You run your business."
        lede="Harbinger Cloud is the whole suite, hosted by the people who build it: every module, every integration and every feature, without the servers, the upgrades or the pager."
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started
        </Link>
        <Link href="/pricing" className={buttonVariants({ size: "lg", variant: "outline" })}>
          See pricing
        </Link>
      </PageHero>
      <Section
        id="handled"
        eyebrow="What we handle"
        title="The work around the work."
        lede="Running a business suite well is a job of its own. On Cloud, it's ours."
      >
        <Points items={handled} />
      </Section>
      <Section
        id="why"
        eyebrow="Why Cloud"
        title="Same code, less to carry."
        lede="Cloud isn't a different product. It's the open source suite, operated for you, and it's what pays for the open source project."
        muted
      >
        <div className="max-w-measure">
          <Checklist
            items={[
              "Every feature on every plan, single sign-on included: Cloud and self-hosted run the same code.",
              "Integrations included, so it works beside the tools you already have from the first day.",
              "Make a workspace in a minute, and invite your team when you're ready.",
              "Free every month, then pay for what you use at a printed markup, with a spend cap you set.",
            ]}
          />
        </div>
      </Section>
      <Related
        links={[
          { href: "/pricing", title: "Pricing", line: "Cloud's plans, and self-hosting, side by side." },
          { href: "/platform", title: "Product", line: "Every module, area by area, and how far along each is." },
          { href: "/open-source", title: "Self-host instead", line: "Run the same code on your own servers." },
        ]}
      />
      <Closer title="Get in early." body="Cloud is opening in stages. Sign up now and your workspace is first in line.">
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started
        </Link>
      </Closer>
    </MarketingPage>
  );
}
