import { CheckIcon } from "lucide-react";
import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";
import { cn } from "@harbinger/ui/lib/utils";

import { Checklist, Closer, Faq, MarketingPage, PageHero, Points, Section, Streak, textLink } from "../marketing";
import { Estimator } from "./estimator";
import { formatAmount } from "@/lib/estimate";
import { discordUrl, licenseUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";
import { freeAllowance, markupLabel, markups, meters, monthlyMinimumUsd, rateLabel } from "@/lib/pricing";

export const metadata: Metadata = publicPage({
  title: "Pricing",
  description:
    "Free every month, then pay for what you use, at cost plus a markup we print. Every feature for everyone, unlimited members, no per-seat pricing.",
  path: "/pricing",
});

/** Where every call to sign up goes. */
const signup = "/signup";

// A meter's free allowance, spread over a month's days: "about 8k a day".
function perDay(id: string): string {
  const free = meters.find((m) => m.id === id)?.free ?? 0;
  const day = free / 30;
  return `about ${formatAmount("count", day >= 1_000 ? Math.round(day / 1_000) * 1_000 : Math.round(day))} a day`;
}

// What each part of the free allowance is good for, in a team's terms.
const freeMeans: Record<string, string> = {
  Records: "Every contact, company, project and order a small team keeps, with room to grow.",
  "File storage": "The attachments, documents and images that go with them.",
  "API and MCP requests": `That's ${perDay("requests")}, for your integrations, scripts and agents.`,
  "Automation runs": `That's ${perDay("runs")}: follow-ups, assignments and reminders that happen on their own.`,
  "Notification email": `That's ${perDay("email")} of alerts and digests. Sign-in email never counts.`,
  "Audit log history": "Who changed what, a person, an app or an agent, for the last three months.",
  AI: "A taste: enough to try summaries and drafts on your own records.",
};

// A meter's markup, short enough for its card.
const shortMarkup = {
  platform: `${markups.platform[0]}× our cost, less at volume`,
  passThrough: markupLabel("passThrough").toLowerCase(),
} as const;

const perSeat = [
  { moment: "You add a person", seats: "Another seat, every month", ours: "Nothing. Members are unlimited." },
  {
    moment: "Someone signs in once a quarter",
    seats: "A full seat, all year",
    ours: "Nothing. You pay for use, not for logins.",
  },
  {
    moment: "You need single sign-on and audit logs",
    seats: "Often a higher plan",
    ours: "On for every workspace, free ones too.",
  },
  { moment: "A quiet month", seats: "The same bill", ours: "A smaller bill." },
  {
    moment: "A busy month",
    seats: "The same bill, until you outgrow the plan",
    ours: "What you used, up to your cap.",
  },
];

const promises = [
  {
    title: "No surprise bills",
    body: "Set a spend cap on your workspace. You're told at 80% and at 100%, and at the cap only the metered extras pause: your data is never locked.",
  },
  {
    title: "Invite everyone",
    body: "No per-seat pricing, ever. The whole business can use its own tools, and the bill doesn't notice.",
  },
  {
    title: "A markup you can check",
    body: `Platform usage is ${markups.platform[0]}× our cost, falling to ${markups.platform[2]}× at volume; what we resell is our cost plus ${Math.round(markups.passThrough * 100)}%. When our costs fall, so do the rates.`,
  },
  {
    title: "Every feature, every workspace",
    body: "Single sign-on, SAML, SCIM, the API and MCP, and every module. Nothing is held back for a higher tier, because there isn't one.",
  },
  {
    title: "No contract",
    body: "Usage pricing has no term to sit out. Your data is yours to export whenever you like, never behind a fee or a cap.",
  },
  {
    title: "No lock-in",
    body: (
      <p>
        Harbinger is open source under the{" "}
        <a href={licenseUrl} className={textLink}>
          MIT License
        </a>
        , every line of it. What we run is what you could run yourself.
      </p>
    ),
  },
];

const programs = [
  { title: "Startups", body: "Young companies building on Harbinger from the start." },
  { title: "Non-profits", body: "Organizations doing good on tight budgets." },
  { title: "Education", body: "Schools, teachers and students." },
  { title: "Open-source projects", body: "Projects that run in the open, as Harbinger does." },
];

const questions = [
  {
    q: "Is there a free trial?",
    a: "No trial needed. The free allowance isn't a countdown: it comes back every month, for as long as the workspace is inside it, with every feature on.",
  },
  {
    q: "Do I need a card to start?",
    a: "No. Make a workspace and use the free allowance without one. You add a card only when you want to go past it.",
  },
  {
    q: "Could I end up with a huge bill?",
    a: "Not if you set a cap. A cap is the most a month can cost; you're told at 80% and again at 100%, and at the cap only the metered extras pause. Raise it, lower it or lift it whenever you like.",
  },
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

/** The call to sign up, repeated where a reader decides: one primary button, and the line that takes the risk away. */
function SignUp({ label = "Make a workspace", note }: { label?: string; note?: string }) {
  return (
    <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
      <Link href={signup} className={buttonVariants({ size: "lg" })}>
        {label}
      </Link>
      {note && <p className="text-sm text-muted-foreground">{note}</p>}
    </div>
  );
}

const reassurance = ["Free every month", "No card to start", "No per-seat pricing"];

const cell = "h-auto px-4 py-3 align-top whitespace-normal";

export default function Pricing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Pricing"
        title="Free to start. Fair as you grow."
        lede="Every workspace gets a free allowance every month, with every feature and everyone on your team. When you outgrow it, you pay for what you use, at our cost plus a markup we print."
        aside={
          <div className="relative pt-14 lg:pt-20">
            <Streak className="pointer-events-none absolute inset-x-0 top-0 h-16 lg:-left-16 lg:h-24" />
            <div className="relative flex flex-col gap-5 rounded-xl border bg-background p-6 shadow-sm md:p-8">
              <div className="flex flex-col gap-1">
                <p className="text-sm font-medium text-muted-foreground">Free, every month</p>
                <p>
                  <span className="font-mono text-6xl tracking-tight">$0</span>{" "}
                  <span className="text-muted-foreground">a month</span>
                </p>
              </div>
              <ul className="flex flex-col gap-2 text-sm">
                {freeAllowance.map((a) => (
                  <li key={a.name} className="flex justify-between gap-4 border-b pb-2 last:border-b-0 last:pb-0">
                    <span className="text-muted-foreground">{a.name}</span>
                    <span className="text-right font-mono">{a.amount}</span>
                  </li>
                ))}
              </ul>
              <p className="text-sm font-medium">Every feature. Unlimited members.</p>
            </div>
          </div>
        }
      >
        <Link href={signup} className={buttonVariants({ size: "lg" })}>
          Make a workspace
        </Link>
        <a href="#estimate" className={buttonVariants({ size: "lg", variant: "outline" })}>
          Estimate your bill
        </a>
        <ul aria-label="What it takes to start" className="flex basis-full flex-wrap gap-x-5 gap-y-2 pt-1 text-sm">
          {reassurance.map((r) => (
            <li key={r} className="flex items-center gap-1.5 text-muted-foreground">
              <CheckIcon aria-hidden className="size-4 text-brand" />
              {r}
            </li>
          ))}
        </ul>
      </PageHero>
      <Section
        id="free"
        eyebrow="Free every month"
        title="What free gets a team."
        lede="Not a trial: it doesn't run out after two weeks. Every workspace gets this every month, for as long as it stays inside it."
      >
        <ul className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border bg-border lg:grid-cols-4">
          {freeAllowance.map((a) => (
            <li key={a.name} className="flex flex-col gap-2 bg-background p-4 sm:p-6">
              <p className="font-mono text-lg sm:text-2xl">{a.amount}</p>
              <h3 className="font-medium">{a.name}</h3>
              <p className="text-sm text-pretty text-muted-foreground">{freeMeans[a.name]}</p>
            </li>
          ))}
          <li className="flex flex-col gap-2 bg-background p-4 sm:p-6">
            <p className="font-mono text-lg sm:text-2xl">Unlimited</p>
            <h3 className="font-medium">Members</h3>
            <p className="text-sm text-pretty text-muted-foreground">
              Everyone in the business, and every feature for all of them.
            </p>
          </li>
        </ul>
        <SignUp label="Make a free workspace" note="No card, no trial clock." />
      </Section>
      <Section
        id="per-seat"
        eyebrow="No seats to count"
        title="Invite everyone. The bill doesn't notice."
        lede="Per-seat pricing charges for who might use the tools. Harbinger charges for what the business does with them."
        muted
      >
        <div className="max-w-4xl overflow-x-auto rounded-xl border bg-background">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col" className={cell}>
                  When
                </TableHead>
                <TableHead scope="col" className={cell}>
                  Per-seat pricing
                </TableHead>
                <TableHead scope="col" className={cn(cell, "text-foreground")}>
                  Harbinger
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {perSeat.map((row) => (
                <TableRow key={row.moment}>
                  <TableHead scope="row" className={cn(cell, "font-medium text-foreground")}>
                    {row.moment}
                  </TableHead>
                  <TableCell className={cn(cell, "text-muted-foreground")}>{row.seats}</TableCell>
                  <TableCell className={cn(cell, "font-medium")}>{row.ours}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </Section>
      <Section
        id="paid"
        eyebrow="Past the allowance"
        title="Outgrow free, and here's the whole bill."
        lede="Once a workspace adds a card and goes past the free allowance, it pays three things, and nothing else."
      >
        <ol className="grid gap-px overflow-hidden rounded-xl border bg-border md:grid-cols-3">
          <li className="flex flex-col gap-1 bg-background p-6">
            <h3 className="font-medium">Monthly minimum</h3>
            <p className="font-mono text-3xl">${monthlyMinimumUsd} a month</p>
            <p className="text-sm text-pretty text-muted-foreground">
              All of it usage credit: a month costs ${monthlyMinimumUsd} or your usage, whichever is more. Not charged
              while you&apos;re free.
            </p>
          </li>
          <li className="flex flex-col gap-1 bg-background p-6">
            <h3 className="font-medium">Platform usage</h3>
            <p className="font-mono text-3xl">{markups.platform[0]}× our cost</p>
            <p className="text-sm text-pretty text-muted-foreground">
              Stepping down to {markups.platform[1]}× and then {markups.platform[2]}× at volume. Records, files,
              requests, automation runs and audit history: what we run ourselves.
            </p>
          </li>
          <li className="flex flex-col gap-1 bg-background p-6">
            <h3 className="font-medium">Pass-through services</h3>
            <p className="font-mono text-3xl">Cost + {Math.round(markups.passThrough * 100)}%</p>
            <p className="text-sm text-pretty text-muted-foreground">
              What we buy and resell as it is: AI and email now, SMS later. AI shows as dollar credits, so you see what
              it costs.
            </p>
          </li>
        </ol>
      </Section>
      <section id="estimate" aria-labelledby="estimate-title" className="border-b bg-brand text-brand-foreground">
        <div className="mx-auto flex max-w-page flex-col gap-10 px-4 py-16 md:px-6 md:py-20">
          <div className="flex max-w-measure flex-col gap-4">
            <p className="text-sm font-medium tracking-widest uppercase">Estimate</p>
            <h2 id="estimate-title" className="font-display text-3xl text-balance md:text-5xl">
              What would your month cost?
            </h2>
            <p className="text-lg text-pretty">
              Move the sliders to your business. The total uses the rates printed on this page: free while you&apos;re
              inside the allowance, then the platform fee and your usage, with the volume steps and your cap applied.
            </p>
          </div>
          <Estimator />
          <p className="text-sm text-pretty">Estimates, not quotes: your own usage decides your bill.</p>
        </div>
      </section>
      <Section
        id="rates"
        eyebrow="Rates"
        title="Every rate, printed."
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
        id="promises"
        eyebrow="No surprises"
        title="What we promise, in writing."
        lede="The things people worry about with usage pricing, and how this page answers them."
        muted
      >
        <Points items={promises} />
        <SignUp note="Free to start. Set a cap before you ever add a card." />
      </Section>
      <Section
        id="enterprise"
        eyebrow="Enterprise"
        title="A fixed bill, at the published rates."
        lede="For when you need one predictable cost a year, and people on call for it. Never a private price, never a feature."
      >
        <div className="grid gap-10 lg:grid-cols-2">
          <div className="flex flex-col gap-4">
            <h3 className="font-medium">A fixed annual cost</h3>
            <Checklist
              items={[
                "Commit to a year of expected usage at the published rates, with a published commitment discount if you like.",
                "Pay a fixed monthly or annual invoice.",
                "Past the commitment, usage is billed at the same published rates, or rolled into next year's commitment.",
              ]}
            />
          </div>
          <div className="flex flex-col gap-4">
            <h3 className="font-medium">Care, by contract</h3>
            <Checklist
              items={[
                "Dedicated support: a shared channel in your team's chat, or ours, with the people who build it",
                "Response times and named contacts, set in your contract",
                "Contracts and procurement, and the compliance paperwork your auditors ask for",
                "Data residency: where your workspace's data lives",
              ]}
            />
          </div>
        </div>
        <div>
          <Link href="/contact" className={buttonVariants({ size: "lg", variant: "outline" })}>
            Talk to us about Enterprise
          </Link>
        </div>
      </Section>
      <Section
        id="programs"
        eyebrow="Programs"
        title="Help for those building something worth it."
        lede="Discounts and credits for startups, non-profits, education and open-source projects. Ask us about them."
        muted
      >
        <Points items={programs} columns={2} />
      </Section>
      <Section id="faq" eyebrow="Questions" title="What people ask before they start.">
        <Faq items={questions} />
      </Section>
      <Closer
        title="Make your workspace. It's free."
        body="Every feature and everyone on your team, on the free allowance every month. Add a card only when you outgrow it, and set a cap when you do."
      >
        <Link href={signup} className={buttonVariants({ size: "lg" })}>
          Make a workspace
        </Link>
        <Link href="/contact" className={buttonVariants({ size: "lg", variant: "outline" })}>
          Talk to us
        </Link>
      </Closer>
    </MarketingPage>
  );
}
