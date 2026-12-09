import Link from "next/link";
import { connection } from "next/server";
import type { Metadata } from "next";
import { Suspense } from "react";

import { comingSoon } from "@harbinger/config";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";
import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Skeleton } from "@harbinger/ui/components/ui/skeleton";

import { Closer, MarketingPage, ModuleStack, PageHero, Points, Section, textLink } from "./marketing";
import { repoUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({ path: "/" });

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
    title: "Harbinger Cloud",
    body: (
      <>
        <p>We run it, you use it. Hosting, upgrades, backups and security are ours to worry about.</p>
        <Link href="/cloud" className={textLink}>
          About Cloud
        </Link>
      </>
    ),
  },
  {
    label: "02",
    title: "Self-hosted",
    body: (
      <>
        <p>The same code on your own servers, under the MIT License. Free, and yours to change.</p>
        <Link href="/open-source" className={textLink}>
          About self-hosting
        </Link>
      </>
    ),
  },
  {
    label: "03",
    title: "Build on it",
    body: (
      <>
        <p>Write a module for what your business does, or reach everything from your own code through the API.</p>
        <Link href="/platform" className={textLink}>
          About the platform
        </Link>
      </>
    ),
  },
];

const pillars = [
  {
    title: "Workspaces, really isolated",
    body: "Each workspace's data is kept apart by the database itself, not by code remembering to check. A query that forgets its workspace sees nothing.",
  },
  {
    title: "Modules",
    body: "The core knows no domain. A CRM, an ERP, or whatever else you need sits on top, in its own words, without bending the core.",
  },
  {
    title: "An API and an MCP server",
    body: "Everything Harbinger does is in its API, documented as it's built. Agents get the same reach through MCP.",
  },
  {
    title: "Apps and extensions",
    body: "Connect your own tools, and add what Harbinger doesn't do yet. What it can't do today, you can build it to do.",
  },
  {
    title: "Open source",
    body: "Every line is public, under the MIT License. Read it, run it, change it. No edition with the good parts held back.",
  },
  {
    title: "Fail closed",
    body: "A missing setting stops the server from starting rather than guessing. Boring on purpose: the business runs on it.",
  },
];

function Landing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Open source · MIT"
        title="The platform a business runs on."
        lede="One core every business needs: workspaces, people, permissions and an API. Modules on top for what yours does. Run it on our cloud, or on your own servers."
        aside={<ModuleStack />}
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started on Cloud
        </Link>
        <a href={repoUrl} className={buttonVariants({ size: "lg", variant: "outline" })}>
          Self-host on GitHub
        </a>
      </PageHero>
      <Section
        id="ways"
        eyebrow="Three ways in"
        title="Use it, host it, or build on it."
        lede="It's one product whichever you choose. Cloud and self-hosted run the same code; nothing is held back for either."
      >
        <Points items={ways} />
      </Section>
      <Section
        id="pillars"
        eyebrow="The platform"
        title="What every business needs, once."
        lede="The parts no business should have to build again, done properly, so a module can spend its time on what makes the business different."
        muted
      >
        <Points items={pillars} />
      </Section>
      <Closer
        title="See what's coming before it arrives."
        body="Harbinger is early, and building in the open. Start a workspace on Cloud, or clone the repository and run it yourself."
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started on Cloud
        </Link>
        <a href={repoUrl} className={buttonVariants({ size: "lg", variant: "outline" })}>
          Self-host on GitHub
        </a>
      </Closer>
    </MarketingPage>
  );
}
