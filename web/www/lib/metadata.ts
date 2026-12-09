import type { Metadata } from "next";

// What every page says about itself to search engines and link previews. The root layout sets the site's defaults;
// a public page adds its own title, description and canonical address with publicPage. Next merges metadata one key
// deep, so a page that set only openGraph's title would lose the site's name and type: publicPage spreads them back.
// A page's title is its own, never the site's name too: the layout's template adds it ("Sign in · Harbinger"), and
// Open Graph keeps the name in og:site_name.

export const siteName = "Harbinger";
export const siteDescription = "The platform a business runs on.";

const openGraph = { siteName, type: "website", locale: "en_US" } as const;

/** The site's defaults, every address resolved against origin, this environment's www. */
export function siteMetadata(origin: string): Metadata {
  return {
    metadataBase: new URL(origin),
    title: { default: siteName, template: `%s · ${siteName}` },
    description: siteDescription,
    applicationName: siteName,
    openGraph: { ...openGraph, title: siteName, description: siteDescription },
    twitter: { card: "summary" },
  };
}

/** A public page's: its title and description, and its own address as its canonical and og:url. */
export function publicPage({ title, description, path }: { title?: string; description?: string; path: string }) {
  return {
    ...(title ? { title } : {}),
    ...(description ? { description } : {}),
    alternates: { canonical: path },
    openGraph: { ...openGraph, title: title ?? siteName, description: description ?? siteDescription, url: path },
  } satisfies Metadata;
}
