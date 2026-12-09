import Link from "next/link";
import { connection } from "next/server";
import type { Metadata } from "next";
import { Suspense } from "react";

import { comingSoon, loadEnvironment } from "@harbinger/config";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";
import { cta } from "@harbinger/ui/components/cta";

import { AppLink } from "./app-link";
import { Band, Checks, FeatureCard } from "./flare";
import { Closer, MarketingPage, PageHero, PageHeroSkeleton, Section } from "./marketing";
import { AgentDrawing, ContactsMock, IsolationDrawing, LogDrawing, ModulesMock, PeopleDrawing } from "./mocks";
import { AreaGrid, ToolKinds } from "./modules";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { cornerLines } from "@/lib/corners";
import { pages } from "@/lib/pages";

export const metadata: Metadata = publicPage(pages.home);

// Whether it's coming soon is decided as the page is served, never at build time (one image runs in every
// environment), so it's read inside Suspense, and the rest of the page streams in around it. Someone signed in never
// sees this page: the proxy sends them to where they land first.
export default function Home() {
  return (
    <Suspense
      fallback={
        <MarketingPage>
          <PageHeroSkeleton framed />
        </MarketingPage>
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

const core = [
  {
    title: "Workspaces, really isolated",
    body: "Each workspace's data is kept apart by the database itself, so every module inherits the same guarantee.",
    drawing: <IsolationDrawing />,
  },
  {
    title: "One set of people and permissions",
    body: "Who's who and who can do what is decided once, and every module respects it.",
    drawing: <PeopleDrawing />,
  },
  {
    title: "An API and MCP for all of it",
    body: "Every module is in the API from its first day, and agents reach it through MCP with your permissions.",
    drawing: <AgentDrawing />,
  },
  {
    title: "Every change, on the record",
    body: "The audit log keeps who did what, and when, with 90 days of it on every workspace.",
    drawing: <LogDrawing />,
  },
];

function Landing() {
  return (
    <MarketingPage>
      <PageHero
        title="Everything a business runs on."
        lede="Sales, service, marketing, operations, work, people and finance, as modules you switch on, on one modern core. Use all of it, or just the parts you need: it works with what you already have."
        note="Free every month, then pay for what you use."
        aside={<ContactsMock />}
        corners={cornerLines(loadEnvironment(process.env), process.env.FLY_REGION, new Date())}
      >
        <AppLink path="/signup" className={cta()}>
          Get started free
        </AppLink>
        <Link href="/platform" className={cta("secondary")}>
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
      <Band id="ways" title="Use it, then make it yours." aside={<ModulesMock />}>
        <Checks
          onBand
          items={[
            "Switch on the modules you need in a workspace, and get on with the work. No assembly required.",
            "Custom objects, workflows, your own modules and apps, and the API and MCP for everything else. When it doesn't do something yet, you can make it.",
          ]}
        />
        <div className="flex flex-wrap gap-3 pt-2">
          <Link href="/platform" className={cta("band")}>
            See the modules
          </Link>
          <Link href="/platform#platform" className={cta("band-secondary")}>
            About extending it
          </Link>
        </div>
      </Band>
      <Section
        id="bring"
        eyebrow="Bring what you already use"
        title="Start with one module. Keep the rest."
        lede="Nobody switches everything at once. Integrations keep Harbinger in step with the tools you have today, so you adopt it where it helps and move the rest over when you're ready, if ever."
      >
        <ToolKinds />
      </Section>
      <Section
        id="core"
        eyebrow="Underneath"
        title="One core, so it all fits together."
        lede="Every module stands on the same foundation. That's why they agree with each other, and why yours will too."
      >
        <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {core.map((item) => (
            <FeatureCard key={item.title} {...item} />
          ))}
        </ul>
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
        <AppLink path="/signup" className={cta()}>
          Get started free
        </AppLink>
        <Link href="/pricing" className={cta("secondary")}>
          See pricing
        </Link>
      </Closer>
    </MarketingPage>
  );
}
