import type { MetadataRoute } from "next";

import { pageColors } from "@harbinger/ui/lib/brand";
import { siteDescription, siteName } from "@harbinger/ui/lib/metadata";

// What installing the app uses: its name, where it opens (your workspace, once you're signed in), its icons, and the
// page's own background color.
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: siteName,
    short_name: siteName,
    description: siteDescription,
    start_url: "/",
    display: "standalone",
    background_color: pageColors.light,
    theme_color: pageColors.light,
    icons: [
      { src: "/icon.svg", sizes: "any", type: "image/svg+xml" },
      { src: "/icons/192.png", sizes: "192x192", type: "image/png" },
      { src: "/icons/512.png", sizes: "512x512", type: "image/png" },
      { src: "/icons/maskable-512.png", sizes: "512x512", type: "image/png", purpose: "maskable" },
    ],
  };
}
