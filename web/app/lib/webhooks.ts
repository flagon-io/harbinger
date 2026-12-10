// A workspace's webhooks, as the API answers them (GET /workspaces/{id}/webhooks and below), and what their pages
// work out from them. Kept free of Next.js so node --test runs it as it is.

import { idPrefixes, isTypeId } from "@harbinger/config/typeid";

/** One of a workspace's webhooks: never its secret, only its hint. */
export type Webhook = {
  id: string;
  url: string;
  description: string;
  active: boolean;
  event_types: string[];
  secret_hint: string;
  previous_secret_expires_at: string | null;
  created_at: string;
  updated_at: string;
};

/** A webhook just added: its secret, shown this once, absent from a replay. */
export type NewWebhook = Webhook & { secret?: string };

/** A rotation's answer: the new secret, shown this once, and when the one before stops signing. */
export type RotatedSecret = { secret?: string; secret_hint: string; previous_secret_expires_at: string | null };

/** One attempt at a delivery: what was sent, and what came back, if anything. */
export type Attempt = {
  id: string;
  attempted_at: string;
  outcome: "succeeded" | "failed";
  request_headers: Record<string, string>;
  response_status: number | null;
  response_headers: Record<string, string> | null;
  response_body: string | null;
  response_body_truncated: boolean;
  duration_ms: number;
  error: string | null;
};

/** An event's delivery to a webhook, with its latest attempt. */
export type Delivery = {
  id: string;
  webhook_id: string;
  event_id: string;
  event_type: string;
  redelivery_of: string | null;
  state: "pending" | "succeeded" | "failed";
  attempt_count: number;
  next_attempt_at: string | null;
  created_at: string;
  request_body: string;
  last_attempt?: Attempt;
};

/** A type of event a webhook can be sent (GET /webhook-event-types). */
export type EventType = { name: string; description: string; scope: string; always: boolean };

/** Whether id is a webhook's ID as the API writes them (webhook_…), and nothing that could be a path. */
export function isWebhookId(id: string): boolean {
  return isTypeId(idPrefixes.webhook, id);
}

/** The types a webhook may choose: those not sent to every webhook anyway. */
export function choosable(types: readonly EventType[]): EventType[] {
  return types.filter((t) => !t.always);
}

/** What a webhook is sent, in a few words: the ping alone, or the ping and how many types besides. */
export function eventsSummary(types: readonly string[]): string {
  if (types.length === 0) {
    return "Pings only";
  }
  return types.length === 1 ? `Pings and ${types[0]}` : `Pings and ${types.length} event types`;
}

/** How a delivery stands, in words: delivered, failed, or still trying (with how many tries so far). */
export function deliveryState(d: Pick<Delivery, "state" | "attempt_count">): string {
  switch (d.state) {
    case "succeeded":
      return "Delivered";
    case "failed":
      return d.attempt_count === 0 ? "Not sent" : "Failed";
    default:
      return d.attempt_count === 0 ? "Sending" : `Retrying (${d.attempt_count} ${tries(d.attempt_count)} so far)`;
  }
}

const tries = (n: number) => (n === 1 ? "try" : "tries");

/** A header map as lines, by name, the way a request reads: `name: value`. */
export function headerLines(headers: Record<string, string> | null | undefined): string {
  return Object.entries(headers ?? {})
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([name, value]) => `${name}: ${value}`)
    .join("\n");
}

/** A body to read: JSON laid out, anything else as it came. */
export function readableBody(body: string | null | undefined): string {
  if (!body) {
    return "";
  }
  try {
    return JSON.stringify(JSON.parse(body), null, 2);
  } catch {
    return body;
  }
}

/** A webhook's name on its pages: its description, or else its URL's host and path. */
export function webhookName(w: Pick<Webhook, "url" | "description">): string {
  if (w.description) {
    return w.description;
  }
  try {
    const u = new URL(w.url);
    return u.host + (u.pathname === "/" ? "" : u.pathname);
  } catch {
    return w.url;
  }
}
