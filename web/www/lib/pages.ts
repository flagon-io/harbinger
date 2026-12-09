// The public pages' words about themselves, in one place: each page's metadata (publicPage) and its Open Graph image
// (its opengraph-image.tsx, beside it) read the same title and description, so a link's card never says other than
// the page. Kept free of Next.js, so node --test runs it as it is.

import { siteDescription } from "@harbinger/ui/lib/metadata";
import { monthlyMinimumUsd } from "./pricing.ts";

export interface PublicPage {
  /** its own title; the home page has none, and is the site's */
  title?: string;
  description?: string;
  path: string;
  /** the card's line above the title, for pages that belong to a set */
  eyebrow?: string;
  /** whether it has a card of its own, an opengraph-image.tsx beside it; the home page's is the site's */
  ownImage?: boolean;
}

export const pages = {
  home: {
    path: "/",
    description:
      "Everything a business runs on: sales, service, marketing, operations, work, people, finance and insight, as modules you switch on. It works with the tools you already have, and Harbinger Cloud runs it for you, free to start.",
  },
  about: {
    title: "About",
    description: "Harbinger is a product of Flagon, Inc.: why it exists, what the name means, and who builds it.",
    path: "/about",
    ownImage: true,
  },
  changelog: {
    title: "Changelog",
    description: "What's arrived in Harbinger, newest first.",
    path: "/changelog",
    ownImage: true,
  },
  cloud: {
    title: "Harbinger Cloud",
    description:
      "Harbinger, hosted by the people who build it. Hosting, upgrades, backups and security handled for you. Free every month, then pay for what you use.",
    path: "/cloud",
    ownImage: true,
  },
  contact: {
    title: "Contact",
    description:
      "Where to get help with Harbinger: the Discord community for questions and support, GitHub for bugs, and the security page for vulnerabilities.",
    path: "/contact",
    ownImage: true,
  },
  openSource: {
    title: "Open source",
    description:
      "Harbinger, the whole business suite, is open source under the MIT License: every module and every feature, free to run on your own servers. What's in the repository, how to self-host and how to contribute.",
    path: "/open-source",
    ownImage: true,
  },
  platform: {
    title: "Product",
    description:
      "Every module Harbinger is building, area by area, with how far along each one is: sales, service, marketing, commerce, work, people, finance, insight, integrations and the platform under them.",
    path: "/platform",
    ownImage: true,
  },
  pricing: {
    title: "Pricing",
    description: `Free every month, or pay as you go: $${monthlyMinimumUsd} a month, all of it usage credit, at cost plus a markup we print. Every feature on every plan, and never a per-seat price.`,
    path: "/pricing",
    ownImage: true,
  },
  privacy: {
    title: "Privacy Policy",
    description:
      "A draft of how Flagon, Inc. handles your data in Harbinger: what we collect and why, what we never do, where it's kept, and who processes it for us.",
    path: "/privacy",
    eyebrow: "Legal",
    ownImage: true,
  },
  security: {
    title: "Security",
    description:
      "A draft of how Harbinger keeps your data safe and each workspace apart, what's built and what's still to come, and how to report a vulnerability.",
    path: "/security",
    eyebrow: "Legal",
    ownImage: true,
  },
  terms: {
    title: "Terms of Service",
    description:
      "A draft of the terms for using Harbinger Cloud: your account and workspaces, the plans, fair use, your content, and what we promise.",
    path: "/terms",
    eyebrow: "Legal",
    ownImage: true,
  },
} as const satisfies Record<string, PublicPage>;

/** Where the cards say they're from: the brand's own address, whichever environment drew them. */
export const cardSite = "useharbinger.com";

/**
 * A page's Open Graph card. The home page's, which is every page's without one of its own (the signed-in app's and
 * the sign-in pages' too), says what Harbinger is.
 */
export function card(page: PublicPage) {
  return {
    title: page.title ?? siteDescription.replace(/\.$/, ""),
    description: page.description,
    eyebrow: page.eyebrow,
    site: cardSite,
  };
}

/** The image's alt text: what the card says, for a reader that can't see it. */
export function cardAlt(page: PublicPage): string {
  return page.title ? `Harbinger: ${page.title}` : `Harbinger: ${siteDescription}`;
}
