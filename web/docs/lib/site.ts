import { noAddress, siteSettings, siteUrls, type SiteUrls } from "@harbinger/config";

/**
 * The install's addresses (@harbinger/config's siteUrls), the docs' own among them: they can't be none here, where the
 * docs are what's running. Read from the settings as each request is served, never at build: one image runs in every
 * install.
 */
export function urls(env: Record<string, string | undefined> = process.env): SiteUrls & { docs: string } {
  const all = siteUrls(env);
  if (!all.docs) {
    throw new Error(`${siteSettings.docs} can't be ${noAddress} for the docs themselves: it takes the docs' origin`);
  }
  return { ...all, docs: all.docs };
}
