import type { Metadata } from "next";

// What every page says about itself to search engines and link previews. The root layout sets the site's defaults;
// each page adds its own title, description and canonical address with docsPage. Next merges metadata one key deep,
// so a page that set only openGraph's title would lose the site's name and type: docsPage spreads them back. A page's
// title is its own: the layout's template adds the site's name ("API reference · Harbinger Docs"), and Open Graph
// keeps it in og:site_name.

export const siteName = "Harbinger Docs";
export const siteDescription =
  "The platform a business runs on: how to use it, build on it and reach it from your code.";

const openGraph = { siteName, type: "website", locale: "en_US" } as const;

/** The site's defaults, every address resolved against origin, this environment's docs. */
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

/** A page's: its title and description, and its own address as its canonical and og:url. */
export function docsPage({ title, description, path }: { title?: string; description?: string; path: string }) {
  return {
    ...(title ? { title } : {}),
    ...(description ? { description } : {}),
    alternates: { canonical: path },
    openGraph: { ...openGraph, title: title ?? siteName, description: description ?? siteDescription, url: path },
  } satisfies Metadata;
}
