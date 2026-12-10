import { connection } from "next/server";

import { apiReady } from "@/lib/api";

// The readiness probe: whether this server reaches the API, which on Fly answers only on the private network. The
// deploy's smoke test asks it; Fly's health check never does, so an API outage never gets the console restarted
// (that's /livez). Answered per request, never cached, and outside the gate (proxy.ts), as /livez is.
export async function GET() {
  await connection();
  const ready = await apiReady();
  return new Response(ready ? "ok\n" : "the API can't be reached\n", {
    status: ready ? 200 : 503,
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
