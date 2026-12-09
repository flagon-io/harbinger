import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import {
  Checklist,
  Closer,
  DocsLink,
  MarketingPage,
  PageHero,
  Points,
  Related,
  Section,
  Switchboard,
} from "../marketing";
import { ModuleCatalog } from "../modules";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Product",
  description:
    "Every module Harbinger is building, area by area, with how far along each one is: sales, service, marketing, commerce, work, people, finance, insight, integrations and the platform under them.",
  path: "/platform",
});

const core = [
  {
    title: "Workspaces",
    body: "A business is a workspace, and its data is its own. Postgres keeps workspaces apart with row-level security on every table, so isolation doesn't depend on every query getting it right.",
  },
  {
    title: "People and permissions",
    body: "Accounts, sessions, access tokens, and who in a workspace can do what. Decided once, in the core, and respected by every module.",
  },
  {
    title: "The API",
    body: "Every module's operations are in the API, each documented with examples. The reference is generated from the running server, so it can't drift.",
  },
  {
    title: "MCP and agents",
    body: "An MCP server speaks for the same API, so an AI agent works in a workspace the way a person's code does, with the same permissions and no more.",
  },
];

// The suite: every module under its area (lib/modules.ts), then how they're switched on, how they work with the
// tools you have, and the core under them. The address stays /platform, which links already point at.
export default function Product() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Product"
        title="The whole business, one suite."
        lede="Modules for every part of a business, built by us and switched on per workspace, on one core that makes them agree. Turn on what you need today. Extend it when you need more."
        aside={<Switchboard />}
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started on Cloud
        </Link>
        <Link href="/pricing" className={buttonVariants({ size: "lg", variant: "outline" })}>
          See pricing
        </Link>
      </PageHero>
      <Section
        id="modules"
        eyebrow="Modules"
        title="Everything we're building."
        lede="Harbinger is early. Nothing here is finished, and each module says how far along it is. Industry modules for whatever your business does come later, built the same way."
      >
        <ModuleCatalog />
      </Section>
      <Section
        id="switched-on"
        eyebrow="Switched on"
        title="Turn on what you need. Nothing else gets in the way."
        lede="A module is one switch in a workspace's settings. Off, it's out of sight; on, it's there for everyone allowed to see it."
        muted
      >
        <div className="grid gap-10 lg:grid-cols-2">
          <Checklist
            items={[
              "Every module shares the same contacts, people and permissions, so switching one on doesn't mean setting things up again.",
              "Modules talk to each other over the API, so a deal can become an order, and an order an invoice, without glue code.",
              "Keep the tools you already have beside them. Integrations keep both in step while you move over at your own pace.",
            ]}
          />
          <Checklist
            items={[
              "Need a field or a record type we didn't think of? Custom objects and fields, without code.",
              "Need it to do something on its own? Workflows, approvals and automation.",
              <>
                Need more than that? Write your own module or app against the same API. The{" "}
                <DocsLink path="/platform" className="font-medium text-foreground underline underline-offset-4">
                  docs
                </DocsLink>{" "}
                say how.
              </>,
            ]}
          />
        </div>
      </Section>
      <Section
        id="core"
        eyebrow="The core"
        title="One foundation under every module."
        lede="The parts every module needs, done once and done properly. The core knows no domain; each module brings its own words."
      >
        <Points items={core} columns={2} />
      </Section>
      <Related
        links={[
          { href: "/cloud", title: "Harbinger Cloud", line: "The suite, run for you." },
          { href: "/pricing", title: "Pricing", line: "Free every month, then pay for what you use." },
          { href: "/changelog", title: "Changelog", line: "What's arrived so far." },
        ]}
      />
      <Closer title="Start with one module." body="Make a workspace on Cloud in a minute, and switch on what you need.">
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started on Cloud
        </Link>
      </Closer>
    </MarketingPage>
  );
}
