import { loadEnvironment } from "@harbinger/config";
import { analyticsSettings } from "@harbinger/config/analytics";
import { jsonConsole, log } from "@harbinger/config/log";
import { originLock } from "@harbinger/config/origin";

// Every server-side log line is JSON on stdout, Next's own included (@harbinger/config/log).
jsonConsole();

// A missing or unknown setting stops the process here, as it starts. Logging it and serving on would leave a server up
// that can't do its job, where a stopped one is noticed and restarted. www is the public site alone: it never calls
// the API (the app does, web/app).
try {
  loadEnvironment(process.env);
  analyticsSettings(process.env);
  originLock(process.env);
} catch (err) {
  log("ERROR", "the environment is incomplete", { error: err instanceof Error ? err.message : String(err) });
  process.exit(1);
}
