import { connection } from "next/server";

import { apiReady } from "@/lib/api";

// The readiness probe: whether this server reaches the API, which on Fly answers only on the private network. The
// deploy's smoke test asks it (scripts/smoke.sh); Fly's health check never does, so an API outage never gets the app
// restarted (that's /livez). Answered per request, never cached, open while the app is coming soon too.
export async function GET() {
  await connection();
  const ready = await apiReady();
  return new Response(ready ? "ok\n" : "the API can't be reached\n", {
    status: ready ? 200 : 503,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
