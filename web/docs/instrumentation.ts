import type { Instrumentation } from "next";

import { requestIdHeader } from "@harbinger/config";
import { headerValue, log } from "@harbinger/config/log";

// Runs once as the server starts. The check is Node-only (it can stop the process), so it's loaded only there.
export async function register() {
  if (process.env.NEXT_RUNTIME === "nodejs") {
    await import("./instrumentation-node");
  }
}

// A request that failed on the server, as one log line with its request's ID (the proxy's) and its route's template,
// never the raw path or its query string; and, on Node.js, reported to PostHog with the same ID and template, so the
// error there finds its log lines (@harbinger/config/analytics-server).
export const onRequestError: Instrumentation.onRequestError = async (err, request, context) => {
  const fields = {
    request_id: headerValue(request.headers, requestIdHeader),
    method: request.method,
    route: context.routePath,
    route_type: context.routeType,
    render_source: context.renderSource,
    digest: err instanceof Error && "digest" in err && typeof err.digest === "string" ? err.digest : undefined,
  };
  log("ERROR", "request failed", { ...fields, error: err instanceof Error ? err : String(err) });
  if (process.env.NEXT_RUNTIME === "nodejs") {
    const { serverAnalytics } = await import("@harbinger/config/analytics-server");
    await serverAnalytics.captureException(err, fields);
  }
};
