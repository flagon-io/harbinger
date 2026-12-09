import type { MetadataRoute } from "next";
import { connection } from "next/server";

import { comingSoon } from "@harbinger/config";

import { historyOf } from "@/lib/page-history";
import { loadReference } from "@/lib/reference/load";
import { urls } from "@/lib/site";
import { repoPath, source } from "@/lib/source";
import { isVisible } from "@/lib/team";

// Every page this server shows, at this environment's address: the docs' own, dated by their last change in git
// (lib/page-history.ts, left off where it couldn't be read), and the API reference's, from the running API. Coming
// soon, there's only the coming-soon page.
export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  await connection();
  const { docs } = urls();
  const at = (path: string) => `${docs}${path === "/" ? "" : path}`;
  if (comingSoon(process.env)) {
    return [{ url: at("/") }];
  }
  const pages: MetadataRoute.Sitemap = [{ url: at("/") }];
  for (const page of source.getPages()) {
    if (!isVisible(page.url)) continue;
    const updated = historyOf(repoPath(page))?.updated.date;
    pages.push({ url: at(page.url), ...(updated ? { lastModified: updated } : {}) });
  }
  const reference = await loadReference();
  pages.push({ url: at("/api/reference") });
  for (const group of reference?.groups ?? []) {
    pages.push({ url: at(`/api/reference/${group.slug}`) });
  }
  return pages;
}
