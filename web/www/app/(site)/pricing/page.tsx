import { CheckIcon } from "lucide-react";
import Link from "next/link";
import type { Metadata } from "next";

import { NewTabLink } from "@harbinger/ui/components/new-tab-link";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "@harbinger/ui/components/ui/card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";
import { cn } from "@harbinger/ui/lib/utils";

import { buttonLink, Checklist, Closer, Faq, MarketingPage, PageHero, Points, Section, textLink } from "../marketing";
import { heading } from "../flare";
import { AppLink } from "../app-link";
import { Estimator } from "./estimator";
import { discordUrl, licenseUrl } from "@/lib/marketing";
import { publicPage } from "@harbinger/ui/lib/metadata";
import { pages } from "@/lib/pages";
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

export const metadata: Metadata = publicPage(pages.pricing);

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

// What's billed at the pass-through markup, by name: "notification email and AI".
const lowered = (s: string) => (s === s.toUpperCase() ? s : s[0].toLowerCase() + s.slice(1));
const resold = listed(meters.filter((m) => m.markup === "passThrough").map((m) => lowered(m.name)));
const auditHistory = freeAllowance.find((a) => a.name === "Audit log history")?.amount;

// The minimum, worked both ways: a month whose usage is under it, and one over.
const under = monthlyMinimumUsd * 0.4;
const over = monthlyMinimumUsd * 3.2;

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
    body: "The plans differ in capacity, never features: every Harbinger app, the API and MCP, and every security feature are on for every workspace.",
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
    a: "What would go past the allowance pauses until the month turns over: new records and files, automation runs, notification email, envelopes sent for signature and AI. Nothing is deleted: reading, editing and exporting keep working, documents already signed included. Add a card and it carries on.",
  },
  {
    q: `What does the $${monthlyMinimumUsd} buy?`,
    a: `Usage. It's pay as you go's monthly minimum, and all of it is usage credit: a month costs $${monthlyMinimumUsd} or your usage past the allowance, whichever is more, never both. Use $${under} and you pay $${monthlyMinimumUsd}; use $${over} and you pay $${over}.`,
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
    a: `Because AI costs us real money every time it's used. The free taste lets you try it; past that, it's our model cost plus ${Math.round(markups.passThrough * 100)}%, and you see the cost in dollars.`,
  },
  {
    q: `Why is audit history ${auditHistory}?`,
    a: `Keeping history costs storage. Both plans keep ${auditHistory}; on pay as you go, older history is metered as stored history, so you keep exactly as much as your own compliance rules need.`,
  },
  {
    q: "What support comes with each plan?",
    a: (
      <>
        Free gets the community on{" "}
        <NewTabLink href={discordUrl} className={textLink}>
          Discord
        </NewTabLink>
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
          <NewTabLink href={discordUrl} className={textLink}>
            Discord
          </NewTabLink>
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
      <AppLink path={signup} className={buttonLink()}>
        {label}
      </AppLink>
      {note && <p className="text-sm text-muted-foreground">{note}</p>}
    </div>
  );
}

const reassurance = ["No card for Free", `A $${defaultSpendCapUsd} spend cap on pay as you go`, "Never per seat"];

// A cell's text wraps, so a table's long answers read on a phone.
const cell = "whitespace-normal";

/**
 * The hero's card: both plans side by side (stacked on a phone), each a heading, its price and what it is, with its own
 * way to start. A list of the two plans, so a screen reader hears two, and each by its heading. The allowance both get
 * is the hero's foot (Allowance), not the card's, so the card stays about as tall as the words beside it.
 */
function PlanCard() {
  return (
    <ul aria-label="The two plans" className="grid gap-4 sm:grid-cols-2">
      {plans.map((plan) => (
        <li key={plan.id}>
          <Card className="h-full">
            <CardHeader>
              <CardTitle>
                <h2 className={heading.card}>{plan.name}</h2>
              </CardTitle>
              <CardDescription className="flex flex-col gap-1">
                <span className="flex items-baseline gap-2">
                  <span className="text-4xl font-semibold tracking-tight text-foreground">{plan.price}</span>
                  <span>{plan.priceNote}</span>
                </span>
                <span className="font-mono text-xs">{plan.priceMeans}</span>
              </CardDescription>
            </CardHeader>
            <CardContent>
              <ul className="flex flex-col gap-2">
                {plan.points.map((point) => (
                  <li key={point} className="flex gap-2 text-pretty">
                    <CheckIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-primary" />
                    {point}
                  </li>
                ))}
              </ul>
            </CardContent>
            <CardFooter className="mt-auto">
              <AppLink path={plan.start.path} className={cn(textLink, "text-sm")}>
                {plan.start.label}
              </AppLink>
            </CardFooter>
          </Card>
        </li>
      ))}
    </ul>
  );
}

/**
 * Under the hero, the page's full width: the allowance both plans get, once, as a row of figures (two to a row on a
 * phone, four on a tablet, all seven on a desktop), each its amount over its name.
 */
function Allowance() {
  return (
    <div className="flex flex-col gap-4 border-t pt-6">
      <h2 className="text-lg font-semibold tracking-tight">The same allowance on both, every month</h2>
      <dl className="grid grid-cols-2 gap-x-6 gap-y-5 sm:grid-cols-4">
        {freeAllowance.map((a) => (
          <div key={a.name} className="flex flex-col gap-1">
            <dt className="order-last text-sm text-muted-foreground">{a.name}</dt>
            <dd className="font-mono font-medium text-pretty">{a.amount}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

export default function Pricing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Pricing"
        title="Two plans. Every feature."
        lede={`Free up to a ceiling, or $${monthlyMinimumUsd} a month in usage credit past it. Both get the same allowance and every feature; past the allowance, you pay for what you use, never per seat.`}
        aside={<PlanCard />}
        foot={<Allowance />}
      >
        <AppLink path={signup} className={buttonLink()}>
          Make a workspace
        </AppLink>
        <a href="#estimate" className={buttonLink("outline")}>
          Estimate your bill
        </a>
        <ul aria-label="What it takes to start" className="flex basis-full flex-wrap gap-x-5 gap-y-2 pt-1 text-sm">
          {reassurance.map((r) => (
            <li key={r} className="flex items-center gap-1.5 text-muted-foreground">
              <CheckIcon aria-hidden className="size-4 text-primary" />
              {r}
            </li>
          ))}
        </ul>
      </PageHero>
      <Section
        id="plans"
        eyebrow="Plans"
        title="Where the plans differ."
        lede="Capacity and care, never features. Free isn't a trial: its allowance comes back every month, for as long as you like."
      >
        <div className="rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">
                  <span className="sr-only">Where they differ</span>
                </TableHead>
                {plans.map((p) => (
                  <TableHead key={p.id} scope="col">
                    {p.name}
                  </TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {planDifferences.map((row) => (
                <TableRow key={row.name}>
                  <TableHead scope="row" className={cell}>
                    {row.name}
                  </TableHead>
                  <TableCell className={cn(cell, "text-muted-foreground")}>{row.free}</TableCell>
                  <TableCell className={cell}>{row.payg}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
        <Card id="security" className="lg:grid lg:grid-cols-[minmax(0,2fr)_minmax(0,3fr)] lg:items-center">
          <CardHeader>
            <CardTitle>
              <h3 className={heading.card}>Security is on every plan.</h3>
            </CardTitle>
            <CardDescription className="text-base text-pretty">
              Every workspace has them all, Free included: never a higher plan, never an add-on. Account and security
              email is always free.
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ul aria-label="On every plan" className="flex flex-wrap gap-2">
              {securityFeatures.map((f) => (
                <li key={f} className="flex items-center gap-2 rounded-md border px-3 py-2 font-mono text-sm">
                  <CheckIcon aria-hidden className="size-4 text-primary" />
                  {capitalized(f.replace(/^the /, ""))}
                </li>
              ))}
            </ul>
          </CardContent>
        </Card>
        <SignUp note="Free to start. No card until you want to go past the ceiling." />
      </Section>
      <Section
        id="estimate"
        title="What would your month cost?"
        lede={`Move the sliders to your business. The total uses the rates printed on this page, and says which plan fits: Free while you're inside the allowance, then pay as you go, at $${monthlyMinimumUsd} or your usage, whichever is more, with the volume steps and your cap applied.`}
      >
        <Estimator
          signup={
            <AppLink path={signup} className={buttonLink("default", "w-full")}>
              Make a workspace
            </AppLink>
          }
        />
        <p className="text-sm text-pretty text-muted-foreground">
          Estimates, not quotes: your own usage decides your bill.
        </p>
      </Section>
      <Section
        id="rates"
        eyebrow="Rates"
        title="Every rate, printed."
        lede="Usage past the free allowance, by volume: every tier starts past the allowance, and each is billed at its own rate. Rates follow our measured cost, so when it goes down, they do."
      >
        <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {meters.map((m) => (
            <li key={m.name}>
              <Card className="h-full">
                <CardHeader>
                  <CardTitle>
                    <h3 className={heading.card}>{m.name}</h3>
                  </CardTitle>
                  <CardDescription className="text-pretty">
                    {m.unit}, at {shortMarkup[m.markup]}
                  </CardDescription>
                </CardHeader>
                <CardContent className="mt-auto">
                  <Table>
                    <TableHeader className="sr-only">
                      <TableRow>
                        <TableHead scope="col">Usage</TableHead>
                        <TableHead scope="col">Rate</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {m.tiers.map((tier, i) => (
                        <TableRow key={i}>
                          <TableHead scope="row" className="font-normal text-muted-foreground">
                            {tier.range}
                          </TableHead>
                          <TableCell className="text-right font-mono">{rateLabel(tier.rate)}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </CardContent>
              </Card>
            </li>
          ))}
          <li>
            <Card className="h-full">
              <CardHeader>
                <CardTitle>
                  <h3 className={heading.card}>The markup, printed</h3>
                </CardTitle>
              </CardHeader>
              <CardContent>
                <dl className="flex flex-col gap-4">
                  <div className="flex flex-col gap-1">
                    <dt className="text-muted-foreground">What we run ourselves</dt>
                    <dd className="font-medium text-pretty">{markupLabel("platform")}</dd>
                  </div>
                  <div className="flex flex-col gap-1">
                    <dt className="text-muted-foreground">What we buy and resell as it is: {resold}</dt>
                    <dd className="font-medium">{markupLabel("passThrough")}</dd>
                  </div>
                </dl>
              </CardContent>
            </Card>
          </li>
        </ul>
      </Section>
      <Section
        id="packages"
        eyebrow="Packages"
        title="Care and commitments, on top."
        lede="Optional, on top of pay as you go. Packages sell service and guarantees, never features."
      >
        <ul className="grid gap-4 md:grid-cols-3">
          {packages.map((p) => (
            <li key={p.id}>
              <Card className="h-full">
                <CardHeader className="gap-2">
                  <p className="font-mono text-xs text-muted-foreground">{p.status}</p>
                  <CardTitle>
                    <h3 className={heading.card}>{p.name}</h3>
                  </CardTitle>
                  <CardDescription className="text-base text-pretty">{p.summary}</CardDescription>
                </CardHeader>
                <CardContent>
                  <ul className="flex flex-col gap-2 border-t pt-4">
                    {p.includes.map((item) => (
                      <li key={item} className="flex gap-2">
                        <CheckIcon aria-hidden className="mt-0.5 size-4 shrink-0 text-primary" />
                        {item}
                      </li>
                    ))}
                  </ul>
                </CardContent>
              </Card>
            </li>
          ))}
        </ul>
        <div>
          <Link href="/contact" className={buttonLink("outline")}>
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
        <div className="max-w-4xl rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col">When</TableHead>
                <TableHead scope="col">Per-seat pricing</TableHead>
                <TableHead scope="col">Harbinger</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {perSeat.map((row) => (
                <TableRow key={row.moment}>
                  <TableHead scope="row" className={cell}>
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
        id="promises"
        eyebrow="No surprises"
        title="What we promise, in writing."
        lede="The things people worry about with usage pricing, and how this page answers them."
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
        <div className="grid gap-4 lg:grid-cols-2">
          <Card>
            <CardHeader>
              <CardTitle>
                <h3 className={heading.card}>A fixed annual cost</h3>
              </CardTitle>
            </CardHeader>
            <CardContent className="text-base">
              <Checklist
                items={[
                  "Commit to a year of expected usage at the published rates, with a published commitment discount if you like.",
                  "Pay a fixed monthly or annual invoice.",
                  "Past the commitment, usage is billed at the same published rates, or rolled into next year's commitment.",
                ]}
              />
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>
                <h3 className={heading.card}>Care, by contract</h3>
              </CardTitle>
            </CardHeader>
            <CardContent className="text-base">
              <Checklist
                items={[
                  "Every package, Support, Assurance and Retention, on terms set in your contract",
                  "Dedicated support: a shared channel in your team's chat, or ours, with named contacts",
                  "Contracts and procurement, the way your company buys",
                ]}
              />
            </CardContent>
          </Card>
        </div>
        <div>
          <Link href="/contact" className={buttonLink("outline")}>
            Talk to us about Enterprise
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
      <Section id="faq" eyebrow="Questions" title="What people ask before they start.">
        <Faq items={questions} />
      </Section>
      <Closer
        title="Make your workspace. It's free."
        body={`Every feature, for up to ${freeMemberCap} people, on Free every month. When you outgrow it, add a card: $${monthlyMinimumUsd} a month, all of it usage credit, with a cap you set, and invite everyone.`}
      >
        <AppLink path={signup} className={buttonLink()}>
          Make a workspace
        </AppLink>
        <Link href="/contact" className={buttonLink("outline")}>
          Talk to us
        </Link>
      </Closer>
    </MarketingPage>
  );
}
