import {
  appComingSoon,
  cookieDomain,
  loadEnvironment,
  policyUrl,
  resourceUrl,
  statusSummaryUrl,
  siteUrl,
  userContentOrigins,
  workspaceMode,
} from "@harbinger/config";
import { analyticsSettings } from "@harbinger/config/analytics";
import { mapTilesUrl } from "@harbinger/config/maps";
import { jsonConsole, log } from "@harbinger/config/log";
import { clientSource, internalToken, originLock } from "@harbinger/config/origin";

// Every server-side log line is JSON on stdout, Next's own included (@harbinger/config/log).
jsonConsole();

// A missing or unknown setting stops the process here, as it starts. Logging it and serving on would leave a server up
// that can't do its job, where a stopped one is noticed and restarted. The app is the signed-in product: its server
// calls the API (API_ORIGIN) for every page, shows and uploads people's pictures (userContentOrigins), draws its maps' streets from the install's
// storage (mapTilesUrl), and links to
// its own address, the site's and the docs' (siteUrl), shows the API's public address and the MCP server's for other
// systems to reach (a workspace's SCIM endpoint, the MCP server to connect agents to), links to the install's policies (policyUrl) and, where it has them,
// its status page and help (resourceUrl) and the status page's summary (statusSummaryUrl), shares its cookies with
// the install's other sites (cookieDomain), and offers more than one workspace unless the install runs a single one
// (workspaceMode).
try {
  loadEnvironment(process.env, ["API_ORIGIN"]);
  analyticsSettings(process.env);
  originLock(process.env);
  clientSource(process.env);
  internalToken(process.env);
  userContentOrigins(process.env);
  mapTilesUrl(process.env);
  for (const site of ["app", "www", "docs", "api", "mcp"] as const) siteUrl(process.env, site);
  for (const policy of ["terms", "privacy", "security"] as const) policyUrl(process.env, policy);
  for (const resource of ["status", "support"] as const) resourceUrl(process.env, resource);
  statusSummaryUrl(process.env);
  cookieDomain(process.env);
  appComingSoon(process.env);
  workspaceMode(process.env);
} catch (err) {
  log("ERROR", "the environment is incomplete", { error: err instanceof Error ? err.message : String(err) });
  process.exit(1);
}
