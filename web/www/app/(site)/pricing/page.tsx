import { CheckIcon } from "lucide-react";
import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";
import { cn } from "@harbinger/ui/lib/utils";

import { Checklist, Closer, Faq, MarketingPage, PageHero, Points, Section, Streak, textLink } from "../marketing";
import { Estimator } from "./estimator";
import { discordUrl, licenseUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";
import {
  defaultSpendCapUsd,
  freeAllowance,
  freeMemberCap,
  markupLabel,
  markups,
  meters,
  monthlyMinimumUsd,
  packages,
  planDifferences,
  plans,
  rateLabel,
  securityFeatures,
} from "@/lib/pricing";

export const metadata: Metadata = publicPage({
  title: "Pricing",
  description: `Free every month, or pay as you go: $${monthlyMinimumUsd} a month, all of it usage credit, at cost plus a markup we print. Every feature on every plan, and never a per-seat price.`,
  path: "/pricing",
});

/** Where every call to sign up goes. */
const signup = "/signup";

// "single sign-on, SAML and the audit log".
const listed = (items: readonly string[]) => `${items.slice(0, -1).join(", ")} and ${items[items.length - 1]}`;
const capitalized = (s: string) => s[0].toUpperCase() + s.slice(1);

// A meter's markup, short enough for its card.
const shortMarkup = {
  platform: `${markups.platform[0]}× our cost, less at volume`,
  passThrough: markupLabel("passThrough").toLowerCase(),
} as const;

const perSeat = [
  {
    moment: "You add a person",
    seats: "Another seat, every month",
    ours: "Nothing, on pay as you go. Members are unlimited.",
  },
  {
    moment: "Someone signs in once a quarter",
    seats: "A full seat, all year",
    ours: "Nothing. You pay for use, not for logins.",
  },
  {
    moment: "You need single sign-on and audit logs",
    seats: "Often a higher plan",
    ours: "On for every workspace, on every plan.",
  },
  { moment: "A quiet month", seats: "The same bill", ours: "A smaller bill, or none." },
  {
    moment: "A busy month",
    seats: "The same bill, until you outgrow the plan",
    ours: "What you used, up to your cap.",
  },
];

const promises = [
  {
    title: "No surprise bills",
    body: `We email you at 80% and 100% of your allowance or your cap. Pay as you go starts with a $${defaultSpendCapUsd} cap you can change, and at a cap only the metered extras pause.`,
  },
  {
    title: "Nothing deleted, nothing locked",
    body: "At Free's ceiling or your cap, reading, editing and exporting keep working. Moving to Free removes no one. Export is free on every plan, always.",
  },
  {
    title: "Every feature, every plan",
    body: "The plans differ in capacity, never features: every module, the API and MCP, and every security feature are on for every workspace.",
  },
  {
    title: "A markup you can check",
    body: `Platform usage is ${markups.platform[0]}× our cost, falling to ${markups.platform[2]}× at volume; what we resell is our cost plus ${Math.round(markups.passThrough * 100)}%. Limits are published, and changes come with notice.`,
  },
  {
    title: "Leave whenever you like",
    body: "No contract and no term to sit out. Moving to Free or leaving is self-serve, any time, with no call to cancel.",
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
    a: "No trial needed. Free isn't a countdown: the allowance comes back every month, with every feature on, for as long as you like.",
  },
  {
    q: "Do I need a card to start?",
    a: "No. Free needs no card. You add one when you want to go past the ceiling, and the workspace moves to pay as you go.",
  },
  {
    q: "What happens when a Free workspace reaches the ceiling?",
    a: "What would go past the allowance pauses until the month turns over: new records and files, automation runs, notification email and AI. Nothing is deleted, and reading, editing and exporting keep working. Add a card and it carries on.",
  },
  {
    q: `What does the $${monthlyMinimumUsd} buy?`,
    a: `Usage. It's pay as you go's monthly minimum, and all of it is usage credit: a month costs $${monthlyMinimumUsd} or your usage past the allowance, whichever is more, never both. Use $10 and you pay $${monthlyMinimumUsd}; use $80 and you pay $80.`,
  },
  {
    q: "How many free workspaces can I have?",
    a: "You can own one Free workspace. You can be a member of as many workspaces as you're invited to, Free or not. A second workspace you make starts on pay as you go.",
  },
  {
    q: "Could I end up with a huge bill?",
    a: `No. Free never bills. Pay as you go starts with a $${defaultSpendCapUsd} spend cap; you're told at 80% and again at 100%, and at the cap only the metered extras pause. Raise it, lower it or lift it whenever you like.`,
  },
  {
    q: "How many people can be in a workspace?",
    a: `On Free, up to ${freeMemberCap}: the owner and two more, pending invitations included. Apps and MCP connections aren't people, so they don't count. On pay as you go, as many as you like, never priced per seat: you pay for what the business uses, not for who uses it. Moving to Free removes no one; a workspace over ${freeMemberCap} just can't add or invite anyone until it's under the cap or back on pay as you go.`,
  },
  {
    q: "Why only a little AI for free?",
    a: "Because AI costs us real money every time it's used. The free taste lets you try it; past that, it's our model cost plus 40%, and you see the cost in dollars.",
  },
  {
    q: "Why is audit history 90 days?",
    a: "Keeping history costs storage. Both plans keep 90 days; on pay as you go, older history is metered as stored history, so you keep exactly as much as your own compliance rules need.",
  },
  {
    q: "What support comes with each plan?",
    a: (
      <>
        Free gets the community on{" "}
        <a href={discordUrl} className={textLink}>
          Discord
        </a>
        , where the team and other people using Harbinger help each other, and security reports are always answered. Pay
        as you go adds email, with a reply within one business day. Response-time targets, a private channel and
        onboarding help are the Support package; Enterprise sets them in its contract.
      </>
    ),
  },
  {
    q: "Is security extra?",
    a: `No. ${capitalized(listed(securityFeatures))} are on for every workspace, on every plan, Free included.`,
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
        lede={`Every workspace gets a free allowance every month, with every feature, for up to ${freeMemberCap} people. When you outgrow it, pay as you go: $${monthlyMinimumUsd} a month, all of it usage credit, at our cost plus a markup we print.`}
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
              <p className="text-sm font-medium">Every feature. Up to {freeMemberCap} members.</p>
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
        id="plans"
        eyebrow="Plans"
        title="Two plans. The same features."
        lede="Not a trial: Free doesn't run out after two weeks. The plans differ in how far a workspace can go, never in what it can do."
      >
        <ul className="grid gap-4 md:grid-cols-2">
          {plans.map((plan) => (
            <li
              key={plan.id}
              className={cn(
                "flex flex-col gap-5 rounded-xl border bg-background p-6 md:p-8",
                plan.needsCard && "border-brand",
              )}
            >
              <div className="flex flex-col gap-1">
                <h3 className="text-lg font-medium">{plan.name}</h3>
                <p>
                  <span className="font-mono text-4xl tracking-tight">{plan.price}</span>{" "}
                  <span className="text-muted-foreground">{plan.priceNote}</span>
                </p>
                <p className="text-pretty text-muted-foreground">{plan.summary}</p>
              </div>
              <Checklist items={plan.points} />
              {plan.needsCard && (
                <p className="text-sm text-pretty text-muted-foreground">
                  Platform usage at {markups.platform[0]}× our cost, less at volume; AI and email at our cost plus{" "}
                  {Math.round(markups.passThrough * 100)}%.{" "}
                  <a href="#rates" className={textLink}>
                    Every rate
                  </a>
                </p>
              )}
              <div className="mt-auto flex flex-wrap items-center gap-x-5 gap-y-3 pt-2">
                <Link
                  href={signup}
                  className={buttonVariants({ size: "lg", variant: plan.needsCard ? "outline" : "default" })}
                >
                  Make a workspace
                </Link>
                <p className="text-sm text-muted-foreground">{plan.note}</p>
              </div>
            </li>
          ))}
        </ul>
        <div className="overflow-x-auto rounded-xl border bg-background">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col" className={cell}>
                  <span className="sr-only">Where they differ</span>
                </TableHead>
                {plans.map((p) => (
                  <TableHead key={p.id} scope="col" className={cn(cell, "text-foreground")}>
                    {p.name}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {planDifferences.map((row) => (
                <TableRow key={row.name}>
                  <TableHead scope="row" className={cn(cell, "font-medium text-foreground")}>
                    {row.name}
                  </TableHead>
                  <TableCell className={cn(cell, "text-muted-foreground")}>{row.free}</TableCell>
                  <TableCell className={cell}>{row.payg}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <p id="security" className="max-w-measure text-lg text-pretty">
          <span className="font-medium">Security is on every plan.</span>{" "}
          <span className="text-muted-foreground">
            {capitalized(listed(securityFeatures))}: every workspace has them all, Free included. Account and security
            email is always free.
          </span>
        </p>
      </Section>
      <Section
        id="packages"
        eyebrow="Packages"
        title="Care and commitments, on top."
        lede="Optional, on top of pay as you go. Packages sell service and guarantees, never features."
        muted
      >
        <ul className="grid gap-px overflow-hidden rounded-xl border bg-border md:grid-cols-3">
          {packages.map((p) => (
            <li key={p.id} className="flex flex-col gap-3 bg-background p-6">
              <div className="flex items-baseline justify-between gap-3">
                <h3 className="text-lg font-medium">{p.name}</h3>
                <p className="font-mono text-xs text-muted-foreground">{p.status}</p>
              </div>
              <p className="text-pretty text-muted-foreground">{p.summary}</p>
              <ul className="flex flex-col gap-1.5 text-sm">
                {p.includes.map((item) => (
                  <li key={item} className="flex gap-2">
                    <CheckIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-brand" />
                    {item}
                  </li>
                ))}
              </ul>
            </li>
          ))}
        </ul>
        <div>
          <Link href="/contact" className={buttonVariants({ size: "lg", variant: "outline" })}>
            Talk to us about a package
          </Link>
        </div>
      </Section>
      <Section
        id="per-seat"
        eyebrow="No seats to count"
        title="Invite everyone on pay as you go. The bill doesn't notice."
        lede="Per-seat pricing charges for who might use the tools. Harbinger charges for what the business does with them."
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
      <section id="estimate" aria-labelledby="estimate-title" className="border-b bg-brand text-brand-foreground">
        <div className="mx-auto flex max-w-page flex-col gap-10 px-4 py-16 md:px-6 md:py-20">
          <div className="flex max-w-measure flex-col gap-4">
            <p className="text-sm font-medium tracking-widest uppercase">Estimate</p>
            <h2 id="estimate-title" className="font-display text-3xl text-balance md:text-5xl">
              What would your month cost?
            </h2>
            <p className="text-lg text-pretty">
              Move the sliders to your business. The total uses the rates printed on this page, and says which plan
              fits: Free while you&apos;re inside the allowance, then pay as you go, at ${monthlyMinimumUsd} or your
              usage, whichever is more, with the volume steps and your cap applied.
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
        <SignUp note="Free to start. No card until you want to go past the ceiling." />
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
                "Every package, Support, Assurance and Retention, on terms set in your contract",
                "Dedicated support: a shared channel in your team's chat, or ours, with named contacts",
                "Contracts and procurement, the way your company buys",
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
        body={`Every feature, for up to ${freeMemberCap} people, on Free every month. When you outgrow it, add a card: $${monthlyMinimumUsd} a month, all of it usage credit, with a cap you set, and invite everyone.`}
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
