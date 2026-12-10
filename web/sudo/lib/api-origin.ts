/**
 * Where the console's server reaches the API (API_ORIGIN, required outside local, which instrumentation-node.ts checks
 * as the console starts), or locally `make dev`'s. Kept free of Next.js, for the proxy and the pages' calls alike.
 */
export function apiOrigin(): string {
  return process.env.API_ORIGIN ?? "http://127.0.0.1:8080";
}
