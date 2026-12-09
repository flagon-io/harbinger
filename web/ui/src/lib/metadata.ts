import type { Metadata } from "next";

// What every page of www and the app says about itself to search engines and link previews. Each root layout sets the
// defaults; a public page adds its own title, description and canonical address with publicPage. Next merges metadata
// one key deep, so a page that set only openGraph's title would lose the site's name and type: publicPage spreads them
// back.
// A page's title is its own, never the site's name too: the layout's template adds it ("Sign in · Harbinger"), and
// Open Graph keeps the name in og:site_name.
//
// The same merge drops the image a page would inherit (app/opengraph-image.tsx, the home page's card) once it sets
// openGraph at all, so publicPage names that card again. Not for a page with a card of its own (its
// opengraph-image.tsx, said by ownImage): an image named here would win over the page's own file.

export const siteName = "Harbinger";
export const siteDescription = "The platform a business runs on.";

/** The site's card: the home page's, and every page's without one of its own. */
export const defaultImage = {
  url: "/opengraph-image",
  width: 1200,
  height: 630,
  type: "image/png",
  alt: `${siteName}: ${siteDescription}`,
} as const;

const openGraph = { siteName, type: "website" as const, locale: "en_US" };

/** The defaults, every address resolved against origin: this environment's www, or its app. */
export function siteMetadata(origin: string): Metadata {
  return {
    metadataBase: new URL(origin),
    title: { default: siteName, template: `%s · ${siteName}` },
    description: siteDescription,
    applicationName: siteName,
    openGraph: { ...openGraph, title: siteName, description: siteDescription, images: [defaultImage] },
    twitter: { card: "summary_large_image" },
  };
}

/**
 * A public page's: its title and description, its own address as its canonical and og:url, and the site's card, unless
 * it has its own (ownImage).
 */
export function publicPage({
  title,
  description,
  path,
  ownImage = false,
}: {
  title?: string;
  description?: string;
  path: string;
  ownImage?: boolean;
}) {
  return {
    ...(title ? { title } : {}),
    ...(description ? { description } : {}),
    alternates: { canonical: path },
    openGraph: {
      ...openGraph,
      title: title ?? siteName,
      description: description ?? siteDescription,
      url: path,
      ...(ownImage ? {} : { images: [defaultImage] }),
    },
  } satisfies Metadata;
}
