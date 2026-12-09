import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { comingSoon, loadEnvironment, siteUrls } from "@harbinger/config";

// The public pages, at this environment's address. Coming soon, there's only the coming-soon page. No lastmod: these
// pages carry no date of their own, and a made-up one teaches crawlers to ignore it.
const pages = ["/", "/signup", "/login", "/privacy", "/security", "/terms"];

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  await connection();
  const { www } = siteUrls(loadEnvironment(process.env));
  return (comingSoon(process.env) ? ["/"] : pages).map((path) => ({ url: `${www}${path === "/" ? "" : path}` }));
}
