import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import {
  Checklist,
  Closer,
  DocsLink,
  MarketingPage,
  ModuleStack,
  PageHero,
  Points,
  Related,
  Section,
  textLink,
} from "../marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Platform",
  description:
    "Harbinger's core: workspaces isolated by the database, people and permissions, an API and an MCP server for everything. Modules sit on top, each in its own words.",
  path: "/platform",
});

const core = [
  {
    title: "Workspaces",
    body: "A business is a workspace, and its data is its own. Postgres keeps workspaces apart with row-level security on every table, so isolation doesn't depend on every query getting it right. People can belong to several.",
  },
  {
    title: "People and permissions",
    body: "Accounts, sessions, email addresses and access tokens, and who in a workspace can do what. Built once, in the core, so no module has to invent it.",
  },
  {
    title: "Settings",
    body: "Each person's preferences and each workspace's configuration, in one place. Harbinger fits a business by configuration first, and by code only where configuration runs out.",
  },
  {
    title: "The API",
    body: "Everything Harbinger does is an operation in its API, each one documented with examples. The reference is generated from the running server, so it can't drift.",
  },
  {
    title: "MCP for agents",
    body: "An MCP server speaks for the same API, so an agent works with a workspace the way a person's code does, with the same permissions and no more.",
  },
  {
    title: "Apps and extensions",
    body: "Your own tools connect as apps with their own access. Installable workspace apps come next, built on the same pieces.",
  },
];

export default function Platform() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Platform"
        title="One core, any business."
        lede="Harbinger is a platform, not an application. The core is what every business needs whatever it does. Modules on top do what a particular business does."
        aside={<ModuleStack />}
      >
        <DocsLink path="/platform" className={buttonVariants({ size: "lg" })}>
          Read the docs
        </DocsLink>
        <Link href="/pricing" className={buttonVariants({ size: "lg", variant: "outline" })}>
          See pricing
        </Link>
      </PageHero>
      <Section
        id="core"
        eyebrow="The core"
        title="What the core gives you."
        lede="The parts that are the same for every business, done once and done properly."
      >
        <Points items={core} />
      </Section>
      <Section
        id="modules"
        eyebrow="Modules"
        title="Modules sit on top, in their own words."
        lede="The core knows no domain. A deal, an invoice or a stock count lives in its module, never in the core, which keeps the core the same for everyone and each module free to fit its business exactly."
        muted
      >
        <div className="grid gap-10 lg:grid-cols-2">
          <Checklist
            items={[
              "A module owns its routes, its tables and its migrations, and keeps to itself: it never reaches into another's data.",
              "It inherits workspaces, permissions and the API from the core, so its first line of code is about the business.",
              "Modules talk to each other over the API, the same way your code does, so any of them can be replaced.",
            ]}
          />
          <Checklist
            items={[
              "A CRM and an ERP are the first planned. Whatever else a business needs can be built the same way.",
              "Where a module doesn't exist yet, you can write it. That's what the platform is for.",
              <>
                How a module is put together is in the{" "}
                <DocsLink path="/platform" className={textLink}>
                  platform docs
                </DocsLink>
                .
              </>,
            ]}
          />
        </div>
      </Section>
      <Related
        links={[
          { href: "/cloud", title: "Harbinger Cloud", line: "The platform, run for you." },
          { href: "/open-source", title: "Open source", line: "The same code, on your own servers." },
          { href: "/changelog", title: "Changelog", line: "What's arrived so far." },
        ]}
      />
      <Closer title="Start with the core." body="Make a workspace on Cloud in a minute, and see what's there.">
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started on Cloud
        </Link>
      </Closer>
    </MarketingPage>
  );
}
