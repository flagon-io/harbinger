// The web apps' servers' side of PostHog: the errors a request fails with, and the events we name where they happen
// (signing in, making a workspace). posthog-node is imported only when analytics are on, and only on the Node.js
// runtime: a server with them off never loads it. Each call waits for its upload, so nothing is lost when the server
// stops; callers on a request's path run it in after(), once the response is sent.

import type { PostHog } from "posthog-node";

import { analyticsSettings } from "./analytics.ts";
import { loadEnvironment } from "./index.ts";
import { log } from "./log.ts";

/** A property of an event: an ID, a route, a choice. Never anyone's name, address or what they typed. */
export type ServerProperties = Record<string, string | number | boolean | undefined>;

type Client = Pick<PostHog, "captureImmediate" | "captureExceptionImmediate">;

/**
 * The server's analytics, from env: off, every call does nothing. load is how posthog-node is imported: the tests give
 * their own.
 */
export function createServerAnalytics(
  env: Record<string, string | undefined>,
  load: (key: string, host: string) => Promise<Client> = async (key, host) => {
    const { PostHog } = await import("posthog-node");
    return new PostHog(key, { host, flushAt: 1, flushInterval: 0 });
  },
) {
  let client: Promise<Client> | null | undefined;
  const get = () => {
    if (client === undefined) {
      const settings = analyticsSettings(env);
      client = settings && load(settings.key, settings.host);
    }
    return client;
  };
  // Every event says which environment sent it, so one project holds staging's and production's apart.
  const tagged = (properties: ServerProperties) => ({ ...properties, environment: loadEnvironment(env) });
  // Analytics must never be why a request fails: a failure to send is a warning in the log, and no more.
  const guard = async (send: (posthog: Client) => Promise<void>) => {
    const posthog = get();
    if (!posthog) return;
    try {
      await send(await posthog);
    } catch (err) {
      log("WARN", "couldn't send to PostHog", { error: err instanceof Error ? err.message : String(err) });
    }
  };
  return {
    /**
     * An event, by the user it's about (their ID: never their name or address), or by no one: then it makes no
     * person.
     */
    capture(event: string, userId: string | undefined, properties: ServerProperties = {}) {
      return guard((posthog) =>
        posthog.captureImmediate({ event, distinctId: userId, properties: tagged(properties) }),
      );
    },
    /**
     * An error a request failed with, with its request's ID (the proxy's, on every log line for it), so the error in
     * PostHog finds its log lines, and its route's template, never the raw path.
     */
    captureException(error: unknown, properties: ServerProperties = {}) {
      return guard((posthog) => posthog.captureExceptionImmediate(error, { properties: tagged(properties) }));
    },
  };
}

/** This server's analytics, from its environment. */
export const serverAnalytics = createServerAnalytics(process.env);
