import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { comingSoon, workspaceMode } from "@harbinger/config";

import { publicPaths } from "@/lib/marketing";
import { ownUrl } from "@/lib/site";

// The public pages (lib/marketing.ts), at this environment's address. Coming soon, there's only the coming-soon page;
// where the install runs a single workspace, none: every page goes to the app.
// No lastmod: these pages carry no date of their own, and a made-up one teaches crawlers to ignore it.
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  await connection();
  const www = ownUrl();
  if (!comingSoon(process.env) && workspaceMode(process.env) === "single") {
    return [];
  }
  return (comingSoon(process.env) ? ["/"] : publicPaths).map((path) => ({ url: `${www}${path === "/" ? "" : path}` }));
}
