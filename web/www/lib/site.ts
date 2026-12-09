// The addresses www links to, from the install's settings (@harbinger/config's siteUrl), read as each request is
// served, never at build: one image runs in every install.
import { noAddress, productionUrls, siteSettings, siteUrl } from "@harbinger/config";

type Env = Record<string, string | undefined>;

/** www's own address: SITE_PUBLIC_URL, which can't be none here, where the site is what's running. */
export function ownUrl(env: Env = process.env): string {
  const www = siteUrl(env, "www");
  if (!www) {
    throw new Error(`${siteSettings.www} can't be ${noAddress} for the site itself: it takes the site's origin`);
  }
  return www;
}

/** The app's address, for "Sign in", "Open app" and the pages that moved there. */
export function appUrl(env: Env = process.env): string {
  return siteUrl(env, "app");
}

/**
 * The docs' address: the install's, or with none (DOCS_PUBLIC_URL=none), Harbinger's public docs, which the site's
 * pages are about all the same.
 */
export function docsUrl(env: Env = process.env): string {
  return siteUrl(env, "docs") ?? productionUrls.docs;
}
