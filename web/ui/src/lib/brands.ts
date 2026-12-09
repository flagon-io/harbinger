import { preferenceCookieName } from "@harbinger/config";

/**
 * The brands, each a file in themes/ setting every token for light and dark under its name (data-brand on <html>).
 * Adding one is adding its file, its name here and its faces in lib/fonts; web/ui's README says how.
 */
export const brands = ["flare"] as const;

export type Brand = (typeof brands)[number];

/** The brand both web apps wear: one place to change it. */
export const defaultBrand: Brand = "flare";

/** The cookie that previews another brand, on a machine of your own: honored only with APP_ENV=local. */
export const brandCookieName = preferenceCookieName("brand");

/**
 * The brand to put on <html>, from the server, as the theme's class is, so the first frame wears it. The default,
 * unless APP_ENV is local and the preview cookie names a brand there is: anywhere else the cookie is ignored, so a
 * deployed site only ever wears the default.
 */
export function chosenBrand(cookie: string | undefined, appEnv: string | undefined): Brand {
  if (appEnv === "local" && (brands as readonly string[]).includes(cookie ?? "")) {
    return cookie as Brand;
  }
  return defaultBrand;
}
