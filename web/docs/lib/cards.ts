// The docs' Open Graph cards: what each page's image says (its opengraph-image.tsx draws it with ogImage). Kept free
// of Next.js, so node --test runs it as it is.

import { type Environment, siteUrls } from "@harbinger/config";

import { siteDescription } from "./metadata.ts";

/**
 * Where the cards say they're from: the docs of the environment drawing them (docs.useharbinger.dev on staging), so a
 * link unfurls saying where it leads. Drawn as they're asked for, never at build: one image runs in every environment.
 */
export function cardSite(environment: Environment): string {
  return new URL(siteUrls(environment).docs).host;
}

/** The site's card: the home page's, and every page's without one of its own. */
export function siteCard(environment: Environment) {
  return {
    eyebrow: "Docs",
    title: siteDescription.slice(0, siteDescription.indexOf(":")),
    description: "How to use it, build on it and reach it from your code.",
    site: cardSite(environment),
  };
}

/** Where a page's card is drawn (app/og/[...slug]): /og, then the page's own path. */
export function cardUrl(pageUrl: string): string {
  return `/og${pageUrl}`;
}

/** The page a card's path is of, or null for any other path: the proxy holds a team page's card back as the page. */
export function pageOfCard(pathname: string): string | null {
  return /^\/og\/./.test(pathname) ? pathname.slice("/og".length) : null;
}

/** A page's card: its section above its title, and its description under it. */
export function pageCard(page: { title: string; description?: string; section?: string }, environment: Environment) {
  return {
    eyebrow: page.section,
    title: page.title,
    description: page.description,
    site: cardSite(environment),
  };
}

/** Markdown's inline marks taken off, as a card sets plain text: a link's text alone, code without its backticks. */
export function plainText(text: string | undefined): string | undefined {
  return text
    ?.replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
    .replace(/[`*]/g, "")
    .trim();
}

/**
 * A rendered card kept per page, as the docs' pages don't change while the server runs: each is drawn once, on its
 * first request, and served from memory after.
 */
export function memo<T>() {
  const made = new Map<string, Promise<T>>();
  return (key: string, make: () => Promise<T>) => {
    let value = made.get(key);
    if (!value) {
      value = make();
      made.set(key, value);
      // A failure isn't kept: the next request tries again.
      value.catch(() => made.delete(key));
    }
    return value;
  };
}

/** The headers a drawn card is served with: cached a day by whatever's between, as it changes only with a deploy. */
export const cardHeaders = {
  "Content-Type": "image/png",
  "Cache-Control": "public, max-age=3600, s-maxage=86400, stale-while-revalidate=86400",
} as const;
