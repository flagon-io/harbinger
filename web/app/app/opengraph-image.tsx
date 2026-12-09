import { siteDescription, siteName } from "@harbinger/ui/lib/metadata";
import { ogContentType, ogImage, ogSize } from "@harbinger/ui/lib/og-image";

// The app's card, every page's: the site's, as www's home page has it, so a link to sign in or to a workspace unfurls
// as Harbinger and never as anything of the workspace's. Static, so it's drawn once, at build.
export const alt = `${siteName}: ${siteDescription}`;
export const size = ogSize;
export const contentType = ogContentType;

export default function Image() {
  return ogImage({ title: siteDescription.replace(/\.$/, ""), site: "useharbinger.com" });
}
