import { ShieldCheckIcon } from "lucide-react";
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
    "Every feature on every plan, single sign-on included. Harbinger Cloud is priced per workspace, with prices coming soon; self-hosting is free under the MIT License.",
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

// Cloud's plans, priced per workspace: placeholders until the numbers are settled. Whatever they become, they differ by
// usage and the care you get, never by what the software does: every plan has every module and every feature, and
// Enterprise is care, not functionality.
const plans: Plan[] = [
  {
    name: "Free",
    price: "$0",
    line: "Per workspace. For trying Harbinger, and for getting started for real.",
    features: ["Every module and every feature", "Community support on Discord"],
    cta: { label: "Get started", href: "/signup" },
  },
  {
    name: "Paid",
    price: "Coming soon",
    line: "Per workspace. For a business running on Harbinger day to day.",
    features: ["Every module and every feature", "Room to grow beyond Free", "Priority help on Discord"],
    cta: { label: "Get started", href: "/signup" },
    featured: true,
  },
  {
    name: "Enterprise",
    price: "Let's talk",
    line: "For when you need special care, not special features.",
    features: [
      "Dedicated support channels and onboarding help",
      "Custom SLAs and terms",
      "Compliance and contractual paperwork",
      "Data residency and hosting arrangements",
    ],
    cta: { label: "Talk to us", href: "/contact" },
  },
];

// Cloud against self-hosted, a row a concern. Every feature is included on both; only who runs it, and the care you
// get, differ.
const included = "Included";
const comparison: { concern: string; cloud: string; self: string }[] = [
  { concern: "Every module", cloud: included, self: included },
  { concern: "Integrations", cloud: included, self: included },
  { concern: "API and MCP", cloud: included, self: included },
  { concern: "Single sign-on (SAML, OIDC)", cloud: included, self: included },
  { concern: "SCIM provisioning", cloud: included, self: included },
  { concern: "Audit logs", cloud: included, self: included },
  { concern: "Every security feature", cloud: included, self: included },
  { concern: "Price", cloud: "Per workspace, coming soon", self: "Free, MIT" },
  { concern: "Hosting, upgrades, backups", cloud: "Handled for you", self: "Yours to run" },
  { concern: "Support", cloud: "Discord, up to dedicated channels", self: "Community, on Discord and GitHub" },
  { concern: "SLA", cloud: "On Enterprise", self: "Yours to set" },
];

const questions = [
  {
    q: "Is single sign-on extra?",
    a: "No, and it never will be. Single sign-on, SCIM, audit logs and every other security feature come with every plan, Free and self-hosted included. Keeping your business secure isn't an upsell.",
  },
  {
    q: "What am I paying for?",
    a: "A workspace. Every plan includes every module and every integration; plans differ by how much you use and the care you get. The details come before Cloud opens to everyone.",
  },
  {
    q: "What is Enterprise for, then?",
    a: "Care, not features: dedicated support channels, help getting started, custom SLAs and terms, the compliance paperwork your auditors ask for, and arrangements for where your data lives.",
  },
  {
    q: "When will prices be published?",
    a: "Before Cloud opens to everyone. Until then the Free plan is the one you can use, and nobody is charged.",
  },
  {
    q: "Is self-hosting really free?",
    a: "Yes. The code is under the MIT License: run it, change it and use it commercially, at no cost. Every module and every feature is in it. What you pay for is your own servers.",
  },
  {
    q: "Can I move between Cloud and self-hosting?",
    a: "That's the intent, and why both run the same code and the same schema. The tools to move a workspace either way will be documented before Cloud opens to everyone.",
  },
];

const cell = "h-auto px-4 py-3 align-top whitespace-normal";

export default function Pricing() {
  return (
    <MarketingPage>
      <PageHero
        eyebrow="Pricing"
        title="Pay us to run it, or run it yourself."
        lede="Harbinger Cloud is priced per workspace, with prices coming soon. Self-hosting is free, forever, under the MIT License."
      >
        <div className="flex max-w-measure items-start gap-4 rounded-xl border border-brand/40 bg-brand-tint p-5">
          <ShieldCheckIcon aria-hidden className="mt-0.5 size-5 shrink-0 text-brand" />
          <div className="flex flex-col gap-1">
            <p className="font-medium">Every feature on every plan. Single sign-on included.</p>
            <p className="text-sm text-pretty text-muted-foreground">
              SAML and OIDC sign-on, SCIM, audit logs and every security feature, on Free, on Enterprise and when you
              host it yourself. No feature is held back for a bigger plan.
            </p>
          </div>
        </div>
      </PageHero>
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
                "flex flex-col gap-6 rounded-xl border bg-card p-6 text-card-foreground",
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
        lede="The whole suite on your own servers, at no cost: every module, every feature. You run it; the community, and we when we can, help on Discord and GitHub."
        muted
      >
        <div className="flex flex-col gap-6">
          <div className="max-w-measure">
            <Checklist
              items={[
                "Every module and every feature, the same code Cloud runs",
                "Your servers, your data, your rules",
                "Community support on Discord and GitHub",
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
      <Section
        id="compare"
        eyebrow="Compare"
        title="Cloud or self-hosted."
        lede="The features are the same on both. What differs is who runs it, and the care you get."
      >
        <div className="rounded-xl border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead scope="col" className={cell}>
                  <span className="sr-only">Concern</span>
                </TableHead>
                <TableHead scope="col" className={cell}>
                  Cloud, every plan
                </TableHead>
                <TableHead scope="col" className={cell}>
                  Self-hosted
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {comparison.map((row) => (
                <TableRow key={row.concern}>
                  <TableHead scope="row" className={cn(cell, "font-medium")}>
                    {row.concern}
                  </TableHead>
                  <TableCell className={cn(cell, "text-muted-foreground")}>{row.cloud}</TableCell>
                  <TableCell className={cn(cell, "text-muted-foreground")}>{row.self}</TableCell>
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
        body="Make a workspace on Cloud's Free plan, with every feature, or clone the repository and run it yourself."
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
