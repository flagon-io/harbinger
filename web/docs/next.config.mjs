import path from "node:path";
import { createMDX } from "fumadocs-mdx/next";

import { legacyEmailRedirect } from "./lib/emails.ts";

const withMDX = createMDX();

/** @type {import('next').NextConfig} */
const config = {
  reactStrictMode: true,
  // The image runs the standalone server, traced from the repository's root so the workspace packages it uses come
  // along.
  output: "standalone",
  outputFileTracingRoot: path.join(import.meta.dirname, "../.."),
  transpilePackages: ["@harbinger/config", "@harbinger/ui"],
  // PostHog's endpoints end in a slash (/ingest/e/): Next's redirect to the path without it would send every event the
  // long way, to a path PostHog doesn't name, so it's off, and the proxy redirects every other path instead
  // (trailingSlashRedirect in @harbinger/config/analytics).
  skipTrailingSlashRedirect: true,
  // Browser source maps, only for a build that uploads them to PostHog and then deletes them (web/config/sourcemaps.sh):
  // never served.
  productionBrowserSourceMaps: process.env.SOURCE_MAPS === "true",
  // The team's docs are compiled from the repository's docs/ (lib/source.ts), outside this app, where the packages
  // their compiled pages import can't be found by walking up: they're this app's.
  turbopack: {
    resolveAlias: {
      "fumadocs-core/server": {
        browser: "./node_modules/fumadocs-core/dist/server.browser.js",
        default: "./node_modules/fumadocs-core/dist/server.js",
      },
    },
  },
  async redirects() {
    return [
      // Each email had a page of its own: now the gallery's one page, showing it.
      legacyEmailRedirect,
    ];
  },
  async rewrites() {
    return [
      // A page's markdown at its own address: /get-started.md.
      { source: "/:path*.md", destination: "/llms.mdx/:path*.md" },
    ];
  },
};

export default withMDX(config);
