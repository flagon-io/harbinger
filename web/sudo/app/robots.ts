import type { MetadataRoute } from "next";

// robots.txt: crawlers that get past the gate may fetch the console's pages, so they read what every page says
// (noindex, in the root layout); turned away, they'd never see it. No sitemap: the console has nothing to index.
export default function robots(): MetadataRoute.Robots {
  return { rules: [{ userAgent: "*", allow: "/" }] };
}
