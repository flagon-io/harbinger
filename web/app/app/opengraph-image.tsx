import { connection } from "next/server";

import { siteUrl } from "@harbinger/config";
import { siteDescription, siteName } from "@harbinger/ui/lib/metadata";
import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

// The app's card, every page's: the site's, as www's home page has it, so a link to sign in or to a workspace unfurls
// as Harbinger and never as anything of the workspace's. It names the install's app (APP_PUBLIC_URL), so it's drawn as
// it's first asked for, never at build, where one image runs in every install, and served from memory after.
export const alt = `${siteName}: ${siteDescription}`;
export const size = ogSize;
export const contentType = ogContentType;

let drawn: Promise<ArrayBuffer> | undefined;

export default async function Image() {
  await connection();
  drawn ??= ogImage({
    title: siteDescription.replace(/\.$/, ""),
    site: new URL(siteUrl(process.env, "app")).host,
  })
    .then((image) => image.arrayBuffer())
    .catch((err: unknown) => {
      drawn = undefined;
      throw err;
    });
  return new Response(await drawn, { headers: { "Content-Type": contentType } });
}
