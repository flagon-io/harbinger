import path from "node:path";
import { createMDX } from "fumadocs-mdx/next";

import { emailPathRedirect } from "./lib/emails.ts";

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
  // The proxy is handed the address as the server took it (request.url), so a rewrite to one of the site's own pages
  // is on the server's own origin, and Next serves it in the same request (ownUrl in @harbinger/config).
  skipProxyUrlNormalize: true,
  // Browser source maps, only for a build that uploads them to PostHog and then deletes them (web/config/build.sh):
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
      // An email's own path, to the gallery showing it.
      emailPathRedirect,
    ];
  },
  async rewrites() {
    return [
      // A page's markdown at its own address: /get-started.md.
      { source: "/:path*.md", destination: "/llms.mdx/:path*.md" },
      // The touch icon at the paths password managers, browsers and link previews ask for without reading the page:
      // Next serves the app/apple-icon.png file at /apple-icon.png alone.
      { source: "/apple-touch-icon.png", destination: "/apple-icon.png" },
      { source: "/apple-touch-icon-precomposed.png", destination: "/apple-icon.png" },
    ];
  },
};

export default withMDX(config);
