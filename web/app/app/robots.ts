import type { MetadataRoute } from "next";

// robots.txt: crawlers may fetch the app's pages, so they read what every page says (noindex, in the root layout);
// turned away, they'd never see it, and a link from elsewhere could still list a page's address. No sitemap: the app
// has nothing to index.
export default function robots(): MetadataRoute.Robots {
  return { rules: [{ userAgent: "*", allow: "/" }] };
}
