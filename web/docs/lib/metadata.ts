import type { Metadata } from "next";

// What every page says about itself to search engines and link previews. The root layout sets the site's defaults;
// each page adds its own title, description and canonical address with docsPage. Next merges metadata one key deep,
// so a page that set only openGraph's title would lose the site's name and type: docsPage spreads them back. A page's
// title is its own: the layout's template adds the site's name ("API reference · Harbinger Docs"), and Open Graph
// keeps it in og:site_name.
//
// The same merge drops the image a page would inherit (app/opengraph-image.tsx, the site's card) once it sets
// openGraph at all, so docsPage names that card again. Not for a page with a card of its own (an opengraph-image.tsx
// in its segment, said by ownImage): an image named here would win over the page's own file.

export const siteName = "Harbinger Docs";
export const siteDescription =
  "The platform a business runs on: how to use it, build on it and reach it from your code.";

/** The site's card: the home page's, and every page's without one of its own. */
export const defaultImage = {
  url: "/opengraph-image",
  width: 1200,
  height: 630,
  type: "image/png",
  alt: siteName,
} as const;

const openGraph = { siteName, type: "website" as const, locale: "en_US" };

/** The site's defaults, every address resolved against origin, this environment's docs. */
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
 * A page's: its title and description, its own address as its canonical and og:url, and its card: image, the address
 * of one drawn for it; none, when it has its own file (ownImage); otherwise the site's. A page with markdown of its own
 * names it as an alternate (<link rel="alternate" type="text/markdown">), for an agent that reads the page's head.
 */
export function docsPage({
  title,
  description,
  path,
  image,
  ownImage = false,
  markdown,
}: {
  title?: string;
  description?: string;
  path: string;
  image?: string;
  ownImage?: boolean;
  markdown?: string;
}) {
  const images = image ? [{ ...defaultImage, url: image, alt: title ?? siteName }] : ownImage ? null : [defaultImage];
  return {
    ...(title ? { title } : {}),
    ...(description ? { description } : {}),
    alternates: { canonical: path, ...(markdown ? { types: { "text/markdown": markdown } } : {}) },
    openGraph: {
      ...openGraph,
      title: title ?? siteName,
      description: description ?? siteDescription,
      url: path,
      ...(images ? { images } : {}),
    },
  } satisfies Metadata;
}
