import Link from "next/link";
import { connection } from "next/server";
import type { Metadata } from "next";
import { Suspense } from "react";

import { comingSoon } from "@harbinger/config";
import { ComingSoon } from "@harbinger/ui/components/coming-soon";

import { AppLink } from "./app-link";
import { Checks, FeatureCard } from "./flare";
import { buttonLink, Closer, MarketingPage, PageHero, PageHeroSkeleton, Section } from "./marketing";
import { AgentDrawing, ContactsMock, IsolationDrawing, LogDrawing, AppsMock, PeopleDrawing } from "./mocks";
import { AreaGrid, ToolKinds } from "./apps";
import { publicPage } from "@harbinger/ui/lib/metadata";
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
          <PageHeroSkeleton />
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
    body: "Each workspace's data is kept apart by the database itself, so every app inherits the same guarantee.",
    drawing: <IsolationDrawing />,
  },
  {
    title: "One set of people and permissions",
    body: "Who's who and who can do what is decided once, and every app respects it.",
    drawing: <PeopleDrawing />,
  },
  {
    title: "An API and MCP for all of it",
    body: "Every app is in the API from its first day, and agents reach it through MCP with your permissions.",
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
        lede="Sales, service, marketing, operations, work, people and finance, as apps you switch on, on one modern core. Use all of it, or just the parts you need: it works with what you already have."
        note="Free every month, then pay for what you use."
        aside={<ContactsMock />}
      >
        <AppLink path="/signup" className={buttonLink()}>
          Get started free
        </AppLink>
        <Link href="/platform" className={buttonLink("outline")}>
          See the apps
        </Link>
      </PageHero>
      <Section
        id="suite"
        eyebrow="The suite"
        title="Every part of the business, in one place."
        lede="Built by us, switched on per workspace. Harbinger is early and building fast: each app says honestly how far along it is."
      >
        <AreaGrid />
      </Section>
      <Section id="ways" title="Use it, then make it yours.">
        <div className="grid gap-10 lg:grid-cols-2 lg:items-center lg:gap-12">
          <div className="flex flex-col gap-6 text-lg">
            <Checks
              items={[
                "Switch on the apps you need in a workspace, and get on with the work. No assembly required.",
                "Custom objects, workflows, your own apps, and the API and MCP for everything else. When it doesn't do something yet, you can make it.",
              ]}
            />
            <div className="flex flex-wrap gap-3">
              <Link href="/platform" className={buttonLink()}>
                See the apps
              </Link>
              <Link href="/platform#platform" className={buttonLink("outline")}>
                About extending it
              </Link>
            </div>
          </div>
          <AppsMock />
        </div>
      </Section>
      <Section
        id="bring"
        eyebrow="Bring what you already use"
        title="Start with one app. Keep the rest."
        lede="Nobody switches everything at once. Integrations keep Harbinger in step with the tools you have today, so you adopt it where it helps and move the rest over when you're ready, if ever."
      >
        <ToolKinds />
      </Section>
      <Section
        id="core"
        eyebrow="Underneath"
        title="One core, so it all fits together."
        lede="Every app stands on the same foundation. That's why they agree with each other, and why yours will too."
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
        <AppLink path="/signup" className={buttonLink()}>
          Get started free
        </AppLink>
        <Link href="/pricing" className={buttonLink("outline")}>
          See pricing
        </Link>
      </Closer>
    </MarketingPage>
  );
}
