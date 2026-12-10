import { loadEnvironment, siteUrl } from "@harbinger/config";
import { jsonConsole, log } from "@harbinger/config/log";
import { clientSource, internalToken, originLock } from "@harbinger/config/origin";

import { checkKeys, loadGate } from "./lib/gate";
import { sudoUrl } from "./lib/session";

// Every server-side log line is JSON on stdout, Next's own included (@harbinger/config/log).
jsonConsole();

// A missing or unknown setting stops the process here, as it starts, as every app's does. The console calls the API
// (API_ORIGIN) for every page, with the internal token and the operator's address (CLIENT_IP_HEADER,
// TRUSTED_PROXIES), behind the origin lock; is served at its own address (SUDO_PUBLIC_URL), which its cookie belongs
// to; links to the app's security settings, where a passkey is added (APP_PUBLIC_URL); and lets in only what its gate
// does (SUDO_GATE and what its mode needs). Behind the proxy gate it fetches the proxy's keys before it serves, so a
// console whose keys can't be had never starts.
try {
  loadEnvironment(process.env, ["API_ORIGIN"]);
  originLock(process.env);
  clientSource(process.env);
  internalToken(process.env);
  sudoUrl(process.env);
  siteUrl(process.env, "app");
  const gate = loadGate(process.env);
  if (gate.mode === "proxy") {
    await checkKeys(gate.keysUrl);
  }
} catch (err) {
  log("ERROR", "the environment is incomplete", { error: err instanceof Error ? err.message : String(err) });
  process.exit(1);
}
