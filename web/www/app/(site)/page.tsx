import Link from "next/link";
import { connection } from "next/server";
import type { Metadata } from "next";
import { Suspense } from "react";

import { comingSoon } from "@harbinger/config";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { Closer, MarketingPage, PageHero, Points, Section, Switchboard, textLink } from "./marketing";
import { AreaGrid, ToolKinds } from "./modules";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  path: "/",
  description:
    "Everything a business runs on: sales, service, marketing, operations, work, people, finance and insight, as modules you switch on. It works with the tools you already have, and Harbinger Cloud runs it for you, free to start.",
});

// Whether it's coming soon is decided as the page is served, never at build time (one image runs in every
// environment), so it's read inside Suspense, and the rest of the page streams in around it. Someone signed in never
// sees this page: the proxy sends them to where they land first.
export default function Home() {
  return (
    <Suspense
      fallback={
        <main id="content" className="flex flex-1 flex-col items-center justify-center gap-4 p-16">
          <Skeleton className="h-10 w-full max-w-lg" />
          <Skeleton className="h-5 w-40" />
          <Skeleton className="h-9 w-28" />
        </main>
      }
    >
      <HomeOrComingSoon />
    </Suspense>
  );
}

async function HomeOrComingSoon() {
  await connection();
  if (comingSoon(process.env)) {
    return <ComingSoon />;
  }
  return <Landing />;
}

const ways = [
  {
    label: "01",
    title: "Use it as it comes",
    body: (
      <>
        <p>Switch on the modules you need in a workspace, and get on with the work. No assembly required.</p>
        <Link href="/platform" className={textLink}>
          See the modules
        </Link>
      </>
    ),
  },
  {
    label: "02",
    title: "Extend it",
    body: (
      <>
        <p>
          Custom objects, workflows, your own modules and apps, and the API and MCP for everything else. When it
          doesn&apos;t do something yet, you can make it.
        </p>
        <Link href="/platform#platform" className={textLink}>
          About extending it
        </Link>
      </>
    ),
  },
];

const core = [
  {
    title: "Workspaces, really isolated",
    body: "Each workspace's data is kept apart by the database itself, so every module inherits the same guarantee.",
  },
  {
    title: "One set of people and permissions",
    body: "Who's who and who can do what is decided once, and every module respects it.",
  },
  {
    title: "An API and MCP for all of it",
    body: "Every module is in the API from its first day, and agents reach it through MCP with your permissions.",
  },
];

function Landing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Harbinger Cloud"
        title="Everything a business runs on."
        lede="Sales, service, marketing, operations, work, people and finance, as modules you switch on, on one modern core. Use all of it, or just the parts you need: it works with what you already have."
        aside={<Switchboard />}
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started free
        </Link>
        <Link href="/platform" className={buttonVariants({ size: "lg", variant: "outline" })}>
          See the modules
        </Link>
      </PageHero>
      <Section
        id="suite"
        eyebrow="The suite"
        title="Every part of the business, in one place."
        lede="Built by us, switched on per workspace. Harbinger is early and building fast: each module says honestly how far along it is."
      >
        <AreaGrid />
      </Section>
      <Section
        id="bring"
        eyebrow="Bring what you already use"
        title="Start with one module. Keep the rest."
        lede="Nobody switches everything at once. Integrations keep Harbinger in step with the tools you have today, so you adopt it where it helps and move the rest over when you're ready, if ever."
        muted
      >
        <ToolKinds />
      </Section>
      <Section id="ways" eyebrow="Your way" title="Use it, then make it yours.">
        <Points items={ways} columns={2} />
      </Section>
      <Section
        id="core"
        eyebrow="Underneath"
        title="One core, so it all fits together."
        lede="Every module stands on the same foundation. That's why they agree with each other, and why yours will too."
        muted
      >
        <Points items={core} />
        <p className="text-sm text-muted-foreground">
          <Link href="/open-source" className="underline underline-offset-4 hover:text-foreground">
            Open source under MIT, if you&apos;d rather run it yourself
          </Link>
        </p>
      </Section>
      <Closer
        title="What's coming, first."
        body="Harbinger is early, and building fast. Start a workspace on Cloud: there's a free allowance every month, and beyond it you pay only for what you use."
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started free
        </Link>
        <Link href="/pricing" className={buttonVariants({ size: "lg", variant: "outline" })}>
          See pricing
        </Link>
      </Closer>
    </MarketingPage>
  );
}
