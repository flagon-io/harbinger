import {
  comingSoon,
  cookieDomain,
  loadEnvironment,
  resourceUrl,
  securityContact,
  workspaceMode,
} from "@harbinger/config";
import { analyticsSettings } from "@harbinger/config/analytics";
import { jsonConsole, log } from "@harbinger/config/log";
import { originLock } from "@harbinger/config/origin";

import { appUrl, docsUrl, ownUrl } from "./lib/site";

// Every server-side log line is JSON on stdout, Next's own included (@harbinger/config/log).
jsonConsole();

// A missing or unknown setting stops the process here, as it starts. Logging it and serving on would leave a server up
// that can't do its job, where a stopped one is noticed and restarted. www is the public site alone: it never calls
// the API (the app does, web/app). It links to its own address, the app's and the docs' (lib/site.ts), and, where the
// install has one, its status page (resourceUrl), shares its cookies with them (cookieDomain), says where to report a
// vulnerability (securityContact), is open or coming soon (comingSoon), and has pages of its own unless the install runs
// a single workspace (workspaceMode).
try {
  loadEnvironment(process.env);
  analyticsSettings(process.env);
  originLock(process.env);
  ownUrl();
  appUrl();
  docsUrl();
  resourceUrl(process.env, "status");
  cookieDomain(process.env);
  securityContact(process.env, null);
  comingSoon(process.env);
  workspaceMode(process.env);
} catch (err) {
  log("ERROR", "the environment is incomplete", { error: err instanceof Error ? err.message : String(err) });
  process.exit(1);
}
