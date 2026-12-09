import { connection } from "next/server";

// The liveness probe, Fly's health check (.deploy/fly/<environment>/*.fly.toml): it says this server is up and
// answering, and touches nothing else, not the API, not a page, so another app's outage never fails it and never gets
// this one restarted. Answered per request, never prerendered or cached. Open while the app is coming soon too.
export async function GET() {
  await connection();
  return new Response("ok\n", {
    headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "no-store" },
  });
}
