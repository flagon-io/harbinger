// Installs' addresses, for the tests: Harbinger Cloud's production and staging, as their settings name them, and
// `make dev`'s.
import { localUrls, productionUrls, type SiteUrls } from "@harbinger/config";

export const installs: Record<"production" | "staging" | "local", SiteUrls & { docs: string }> = {
  production: productionUrls,
  staging: {
    www: "https://useharbinger.dev",
    app: "https://app.useharbinger.dev",
    api: "https://api.useharbinger.dev",
    mcp: "https://mcp.useharbinger.dev",
    docs: "https://docs.useharbinger.dev",
  },
  local: localUrls,
};
