import path from "node:path";
import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  // The image runs the standalone server, traced from the repository's root so the workspace packages it uses come
  // along.
  output: "standalone",
  outputFileTracingRoot: path.join(import.meta.dirname, "../.."),
  transpilePackages: ["@harbinger/config", "@harbinger/ui"],
  cacheComponents: true,
  partialPrefetching: true,
  // PostHog's endpoints end in a slash (/ingest/e/): Next's redirect to the path without it would send every event the
  // long way, to a path PostHog doesn't name, so it's off, and the proxy redirects every other path instead
  // (trailingSlashRedirect in @harbinger/config/analytics).
  skipTrailingSlashRedirect: true,
  // Browser source maps, only for a build that uploads them to PostHog and then deletes them (web/config/build.sh):
  // never served.
  productionBrowserSourceMaps: process.env.SOURCE_MAPS === "true",
  // The touch icon at the paths password managers, browsers and link previews ask for without reading the page
  // (/apple-touch-icon.png and its -precomposed twin): Next serves the app/apple-icon.png file at /apple-icon.png alone.
  async rewrites() {
    return [
      { source: "/apple-touch-icon.png", destination: "/apple-icon.png" },
      { source: "/apple-touch-icon-precomposed.png", destination: "/apple-icon.png" },
    ];
  },
  turbopack: {
    rules: {
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
