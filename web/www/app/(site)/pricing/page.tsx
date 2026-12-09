import { ShieldCheckIcon } from "lucide-react";
import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableRow } from "@harbinger/ui/components/ui/table";
import { cn } from "@harbinger/ui/lib/utils";

import { Checklist, Closer, Faq, MarketingPage, PageHero, Points, Section, textLink } from "../marketing";
import { discordUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";
import {
  examples,
  exampleCost,
  freeAllowance,
  markupLabel,
  markups,
  meters,
  platformFeeUsd,
  rateLabel,
} from "@/lib/pricing";

export const metadata: Metadata = publicPage({
  title: "Pricing",
  description:
    "Free every month, then pay for what you use, at cost plus a markup we print. Every feature for everyone, unlimited members, no per-seat pricing.",
  path: "/pricing",
});

// A meter's markup, short enough for its card.
const shortMarkup = {
  platform: `${markups.platform[0]}× our cost, less at volume`,
  passThrough: markupLabel("passThrough").toLowerCase(),
} as const;

const programs = [
  { title: "Startups", body: "Young companies building on Harbinger from the start." },
  { title: "Non-profits", body: "Organizations doing good on tight budgets." },
  { title: "Education", body: "Schools, teachers and students." },
  { title: "Open-source projects", body: "Projects that run in the open, as Harbinger does." },
];

const questions = [
  {
    q: "Do you charge per seat?",
    a: "No, and we never will. Every workspace has unlimited members. Invite the whole business; you pay for what the business uses, not for who uses it.",
  },
  {
    q: "Why don't big companies get a flat plan?",
    a: "Because a plan is a guess, and someone always pays for it. Big companies pay the same published rates as everyone else. If you want a fixed bill, Enterprise lets you commit to a year of expected usage at those rates and pay a fixed invoice.",
  },
  {
    q: "Why only a little AI for free?",
    a: "Because AI costs us real money every time it's used. The free taste lets you try it; past that, it's our model cost plus 40%, and you see the cost in dollars.",
  },
  {
    q: "Why is audit history 90 days for free?",
    a: "Keeping history costs storage. Past 90 days it's metered as stored history, so you keep exactly as much as your own compliance rules need, and pay only for that.",
  },
  {
    q: "Do paying workspaces get faster support?",
    a: (
      <>
        No. Every workspace, free or paying, gets the same community support on{" "}
        <a href={discordUrl} className={textLink}>
          Discord
        </a>
        , where the team and other people using Harbinger help each other. Paying never buys a faster lane. Dedicated
        support comes with Enterprise: a shared channel in your team&apos;s chat, or ours, with response times and named
        contacts set in the contract.
      </>
    ),
  },
  {
    q: "Is single sign-on extra?",
    a: "No. Single sign-on, SAML, SCIM, audit logs and every other feature are on for everyone, free workspaces included.",
  },
  {
    q: "Does sign-in email count against my allowance?",
    a: "Never. Account email, such as sign-in codes, invitations and security notices, is always free and never counted.",
  },
  {
    q: "What if running Harbinger gets cheaper?",
    a: "Then the rates come down. Prices follow our cost, at the markups printed on this page.",
  },
  {
    q: "Is Harbinger open source? Can I host it myself?",
    a: (
      <>
        <p>
          Yes. It&apos;s open source under the MIT License, with every feature included. There&apos;s no enterprise
          edition and nothing held back for Cloud: what we run is what you get. If you host it yourself, you run and pay
          for your own infrastructure, and bring your own AI keys and email provider. Support comes from the community
          on{" "}
          <a href={discordUrl} className={textLink}>
            Discord
          </a>
          , where the team and other people running Harbinger help when they can, with no guarantees. For most teams,
          Cloud&apos;s free allowance is the easier way to start.
        </p>
        <p className="mt-3">
          <Link href="/open-source" className={textLink}>
            About open source
          </Link>
        </p>
      </>
    ),
  },
];

const cell = "h-auto px-4 py-3 align-top whitespace-normal";

export default function Pricing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Pricing"
        title="Free every month, then pay for what you use."
        lede="At our cost, plus a markup we print. Every workspace gets a free allowance each month; past it, a paid workspace pays a flat platform fee and its usage. No plans to outgrow, no seats to count."
      >
        <div className="flex max-w-measure items-start gap-4 rounded-xl border border-brand/40 bg-brand-tint p-5">
          <ShieldCheckIcon aria-hidden className="mt-0.5 size-5 shrink-0 text-brand" />
          <div className="flex flex-col gap-1">
            <p className="font-medium">Every feature for everyone. Unlimited members.</p>
            <p className="text-sm text-pretty text-muted-foreground">
              Single sign-on, SAML, SCIM, the API and MCP, integrations and every module, on every workspace. No
              per-seat pricing, ever.
            </p>
          </div>
        </div>
      </PageHero>
      <Section
        id="free"
        eyebrow="Free every month"
        title="The free allowance."
        lede="Every workspace, every month. Plenty for a small business to run on, and no card needed."
      >
        <div className="max-w-2xl rounded-xl border">
          <Table>
            <TableBody>
              {freeAllowance.map((a) => (
                <TableRow key={a.name}>
                  <TableHead scope="row" className={cn(cell, "font-medium")}>
                    {a.name}
                  </TableHead>
                  <TableCell className={cn(cell, "text-muted-foreground")}>{a.amount}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <p className="text-sm text-muted-foreground">One free workspace per person.</p>
      </Section>
      <Section
        id="paid"
        eyebrow="Past the allowance"
        title="A platform fee, and your usage at a printed markup."
        lede="Once a workspace adds a card and goes past the free allowance, here's what it pays. Rates drop at volume, and they follow our cost: if running it gets cheaper, they come down."
        muted
      >
        <ul className="grid gap-px overflow-hidden rounded-xl border bg-border md:grid-cols-3">
          <li className="flex flex-col gap-1 bg-background p-6">
            <h3 className="font-medium">Platform fee</h3>
            <p className="font-display text-3xl">${platformFeeUsd} a month</p>
            <p className="text-sm text-pretty text-muted-foreground">
              Per paid workspace: running and billing it, payment fees included.
            </p>
          </li>
          <li className="flex flex-col gap-1 bg-background p-6">
            <h3 className="font-medium">Platform usage</h3>
            <p className="font-display text-3xl">{markups.platform[0]}× our cost</p>
            <p className="text-sm text-pretty text-muted-foreground">
              Stepping down to {markups.platform[1]}× and then {markups.platform[2]}× at volume. Records, files,
              requests, automation runs and audit history: what we run ourselves.
            </p>
          </li>
          <li className="flex flex-col gap-1 bg-background p-6">
            <h3 className="font-medium">Pass-through services</h3>
            <p className="font-display text-3xl">{markupLabel("passThrough")}</p>
            <p className="text-sm text-pretty text-muted-foreground">
              What we buy and resell as it is: AI and email now, SMS later. AI shows as dollar credits, so you see what
              it costs.
            </p>
          </li>
        </ul>
      </Section>
      <Section
        id="rates"
        eyebrow="Rates"
        title="What each meter costs."
        lede="Usage past the free allowance, by volume: every tier starts past the allowance, and each is billed at its own rate. Rates follow our measured cost, so when it goes down, they do."
      >
        <ul className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
          {meters.map((m) => (
            <li key={m.name} className="flex flex-col gap-3 rounded-xl border p-5">
              <div className="flex flex-col gap-0.5">
                <h3 className="font-medium">{m.name}</h3>
                <p className="text-sm text-muted-foreground">
                  {m.unit}, at {shortMarkup[m.markup]}
                </p>
              </div>
              <table className="w-full text-sm">
                <thead className="sr-only">
                  <tr>
                    <th scope="col">Usage</th>
                    <th scope="col">Rate</th>
                  </tr>
                </thead>
                <tbody className="divide-y">
                  {m.tiers.map((tier, i) => (
                    <tr key={i}>
                      <th scope="row" className="py-2 text-left font-normal text-muted-foreground">
                        {tier.range}
                      </th>
                      <td className="py-2 text-right font-mono">{rateLabel(tier.rate)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </li>
          ))}
        </ul>
      </Section>
      <Section
        id="examples"
        eyebrow="Examples"
        title="What a month might cost."
        lede="Worked examples, to show the shape of a bill. Estimates, not quotes: your own usage decides yours."
        muted
      >
        <ul className="grid gap-4 md:grid-cols-3">
          {examples.map((e) => (
            <li key={e.name} className="flex flex-col gap-2 rounded-xl border bg-background p-6">
              <p className="text-xs font-medium tracking-widest text-muted-foreground uppercase">Example</p>
              <h3 className="text-lg font-medium">{e.name}</h3>
              <p>
                <span className="font-display text-4xl">about ${exampleCost(e)}</span>{" "}
                <span className="text-sm text-muted-foreground">a month</span>
              </p>
              <p className="text-sm text-pretty text-muted-foreground">
                In a month: {e.summary} With the ${platformFeeUsd} platform fee, and the free allowance taken off.
              </p>
            </li>
          ))}
        </ul>
      </Section>
      <Section
        id="caps"
        eyebrow="Spend caps"
        title="You decide the most a month can cost."
        lede="Set a cap on each workspace. You're told at 80% and again at 100%."
      >
        <div className="max-w-measure">
          <Checklist
            items={[
              "A cap pauses only the metered extras: usage past the free allowance, and AI past its taste.",
              "It never locks your data. Everything you have stays readable, editable and exportable.",
              "Raise it, lower it or lift it whenever you like.",
            ]}
          />
        </div>
      </Section>
      <Section
        id="enterprise"
        eyebrow="Enterprise"
        title="A fixed bill, at the published rates."
        lede="Enterprise is for when you need cost without volatility, and care. Never a private price, never a feature."
        muted
      >
        <div className="grid gap-10 lg:grid-cols-2">
          <Checklist
            items={[
              "Commit to a year of expected usage at the published rates, with a published commitment discount if you like.",
              "Pay a fixed monthly or annual invoice.",
              "Past the commitment, usage is billed at the same published rates, or rolled into next year's commitment.",
            ]}
          />
          <Checklist
            items={[
              "Dedicated support: a shared channel in your team's chat, or ours, with the people who build it",
              "Response times and named contacts, set in your contract",
              "Contracts and procurement, and the compliance paperwork your auditors ask for",
              "Data residency: where your workspace's data lives",
            ]}
          />
        </div>
        <div>
          <Link href="/contact" className={buttonVariants({ variant: "outline" })}>
            Talk to us about a commitment
          </Link>
        </div>
      </Section>
      <Section
        id="programs"
        eyebrow="Programs"
        title="Help for those building something worth it."
        lede="Discounts and credits for startups, non-profits, education and open-source projects. Ask us about them."
      >
        <Points items={programs} columns={2} />
      </Section>
      <Section id="faq" eyebrow="Questions" title="What people ask." muted>
        <Faq items={questions} />
      </Section>
      <Closer
        title="Start free."
        body="Make a workspace and use the free allowance every month, with every feature and unlimited members. No card needed."
      >
        <Link href="/signup" className={buttonVariants({ size: "lg" })}>
          Get started free
        </Link>
        <Link href="/contact" className={buttonVariants({ size: "lg", variant: "outline" })}>
          Talk to us
        </Link>
      </Closer>
    </MarketingPage>
  );
}
