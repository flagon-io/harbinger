import Link from "next/link";
import type { Metadata } from "next";

import { buttonVariants } from "@harbinger/ui/components/ui/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@harbinger/ui/components/ui/table";
import { cn } from "@harbinger/ui/lib/utils";

import { Checklist, Closer, Faq, MarketingPage, PageHero, Section } from "../marketing";
import { repoUrl } from "@/lib/marketing";
import { publicPage } from "@/lib/metadata";

export const metadata: Metadata = publicPage({
  title: "Pricing",
  description:
    "Harbinger Cloud's plans, with prices coming soon, beside self-hosting, which is free under the MIT License. Compare them, and read the questions people ask.",
  path: "/pricing",
});

type Plan = {
  name: string;
  price: string;
  line: string;
  features: string[];
  cta: { label: string; href: string };
  featured?: boolean;
};

// Cloud's plans: their shape, before their prices. Each line is what the plan is for, not a promise of a limit.
const plans: Plan[] = [
  {
    name: "Free",
    price: "$0",
    line: "For trying Harbinger, and for a small team getting started.",
    features: ["One workspace", "The core, and the API", "Community support"],
    cta: { label: "Get started", href: "/signup" },
  },
  {
    name: "Team",
    price: "Coming soon",
    line: "For a business running on Harbinger day to day.",
    features: ["Everything in Free", "More people and more data", "Modules as they arrive", "Email support"],
    cta: { label: "Get started", href: "/signup" },
    featured: true,
  },
  {
    name: "Business",
    price: "Coming soon",
    line: "For a business with more people, more rules and more at stake.",
    features: [
      "Everything in Team",
      "Single sign-on and audit logs",
      "Priority support",
      "Agreements your lawyers ask for",
    ],
    cta: { label: "Talk to us", href: "/contact" },
  },
];

// Cloud against self-hosted, a row a concern. What each side says is who does it, not a feature held back.
const comparison: { concern: string; cloud: string; self: string }[] = [
  { concern: "The code", cloud: "The open source code", self: "The same code, MIT" },
  { concern: "Price", cloud: "Plans, coming soon", self: "Free" },
  { concern: "Hosting", cloud: "We run it", self: "You run it" },
  { concern: "Upgrades", cloud: "Applied for you", self: "When you choose" },
  { concern: "Backups", cloud: "Handled for you", self: "Yours to run" },
  { concern: "Security patches", cloud: "Applied for you", self: "Yours to apply" },
  { concern: "Modules and the API", cloud: "Included", self: "Included" },
  { concern: "Your own modules", cloud: "Yes", self: "Yes" },
  { concern: "Support", cloud: "From the team that builds it", self: "Community, on GitHub" },
];

const questions = [
  {
    q: "When will prices be published?",
    a: "Before Cloud opens to everyone. Until then the Free plan is the one you can use, and nobody is charged.",
  },
  {
    q: "Is self-hosting really free?",
    a: "Yes. The code is under the MIT License: run it, change it and use it commercially, at no cost. What you pay for is your own servers.",
  },
  {
    q: "Is Cloud a different edition?",
    a: "No. Cloud runs the code that's public. Nothing is held back from the open source project to make Cloud worth paying for; what you pay for is not having to run it.",
  },
  {
    q: "Can I move between Cloud and self-hosting?",
    a: "That's the intent, and why both run the same code and the same schema. The tools to move a workspace either way will be documented before Cloud opens to everyone.",
  },
  {
    q: "What does support look like if I host it myself?",
    a: "Issues and discussions on GitHub, answered by the community and by us when we can. If you need more than that, Cloud is the way to get it.",
  },
  {
    q: "Who's behind Harbinger?",
    a: "Flagon, Inc. builds and owns it. Cloud is how the work gets paid for.",
  },
];

export default function Pricing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Pricing"
        title="Pay us to run it, or run it yourself."
        lede="Harbinger Cloud has plans for every size of business, with prices coming soon. Self-hosting is free, forever, under the MIT License."
      />
      <Section
        id="cloud"
        eyebrow="Harbinger Cloud"
        title="Cloud's plans."
        lede="Pricing coming soon. The shape is here; the numbers follow."
      >
        <ul className="grid gap-4 lg:grid-cols-3">
          {plans.map((plan) => (
            <li
              key={plan.name}
              className={cn(
                "flex flex-col gap-6 rounded-xl border bg-card p-6 text-card-foreground md:p-8",
                plan.featured && "border-brand",
              )}
            >
              <div className="flex flex-col gap-2">
                <h3 className="text-lg font-medium">{plan.name}</h3>
                <p className="font-display text-3xl">{plan.price}</p>
                <p className="text-sm text-pretty text-muted-foreground">{plan.line}</p>
              </div>
              <Checklist items={plan.features} />
              <Link
                href={plan.cta.href}
                className={cn(buttonVariants({ variant: plan.featured ? "default" : "outline" }), "mt-auto")}
              >
                {plan.cta.label}
              </Link>
            </li>
          ))}
        </ul>
      </Section>
      <Section
        id="self-hosted"
        eyebrow="Self-hosted"
        title="Free, under the MIT License."
        lede="The whole platform on your own servers, at no cost. You run it; the community, and we when we can, help on GitHub."
        muted
      >
        <div className="flex flex-col gap-6">
          <div className="max-w-measure">
            <Checklist
              items={[
                "Every feature, the same code Cloud runs",
                "Your servers, your data, your rules",
                "Community support on GitHub",
              ]}
            />
          </div>
          <div className="flex flex-wrap gap-3">
            <a href={repoUrl} className={buttonVariants({ variant: "outline" })}>
              Self-host on GitHub
            </a>
            <Link href="/open-source" className={buttonVariants({ variant: "ghost" })}>
              About open source
            </Link>
          </div>
        </div>
      </Section>
      <Section id="compare" eyebrow="Compare" title="Cloud or self-hosted.">
        <div className="rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col" className="h-auto px-4 py-3 align-top whitespace-normal">
                  <span className="sr-only">Concern</span>
                </TableHead>
                <TableHead scope="col" className="h-auto px-4 py-3 align-top whitespace-normal">
                  Cloud
                </TableHead>
                <TableHead scope="col" className="h-auto px-4 py-3 align-top whitespace-normal">
                  Self-hosted
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {comparison.map((row) => (
                <TableRow key={row.concern}>
                  <TableHead scope="row" className="h-auto px-4 py-3 align-top font-medium whitespace-normal">
                    {row.concern}
                  </TableHead>
                  <TableCell className="h-auto px-4 py-3 align-top whitespace-normal text-muted-foreground">
                    {row.cloud}
                  </TableCell>
                  <TableCell className="h-auto px-4 py-3 align-top whitespace-normal text-muted-foreground">
                    {row.self}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </Section>
      <Section id="faq" eyebrow="Questions" title="What people ask." muted>
        <Faq items={questions} />
      </Section>
      <Closer
        title="Start free."
        body="Make a workspace on Cloud's Free plan, or clone the repository and run it yourself."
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
