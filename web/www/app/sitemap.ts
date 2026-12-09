import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";

import { publicPaths } from "@/lib/marketing";

// The public pages (lib/marketing.ts), at this environment's address. Coming soon, there's only the coming-soon page.
// No lastmod: these pages carry no date of their own, and a made-up one teaches crawlers to ignore it.
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  await connection();
  const { www } = siteUrls(loadEnvironment(process.env));
  return (comingSoon(process.env) ? ["/"] : publicPaths).map((path) => ({ url: `${www}${path === "/" ? "" : path}` }));
}
