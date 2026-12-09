import { comingSoon, cookieDomain, loadEnvironment, policyUrl, securityContact } from "@harbinger/config";
import { analyticsSettings } from "@harbinger/config/analytics";
import { jsonConsole, log } from "@harbinger/config/log";
import { internalToken, originLock } from "@harbinger/config/origin";

import { urls } from "./lib/site";

// Every server-side log line is JSON on stdout, Next's own included (@harbinger/config/log).
jsonConsole();

// A missing or unknown setting stops the process here, as it starts. Logging it and serving on would leave a server up
// that can't do its job, where a stopped one is noticed and restarted. The docs name the install's addresses (urls,
// their own among them), link to its policies (policyUrl), share their cookies with its other sites (cookieDomain), say
// where to report a vulnerability (securityContact), and are open or coming soon (comingSoon).
try {
  loadEnvironment(process.env, ["API_ORIGIN"]);
  analyticsSettings(process.env);
  originLock(process.env);
  internalToken(process.env);
  urls();
  for (const policy of ["terms", "privacy", "security"] as const) policyUrl(process.env, policy);
  cookieDomain(process.env);
  securityContact(process.env, null);
  comingSoon(process.env);
} catch (err) {
  log("ERROR", "the environment is incomplete", { error: err instanceof Error ? err.message : String(err) });
  process.exit(1);
}
