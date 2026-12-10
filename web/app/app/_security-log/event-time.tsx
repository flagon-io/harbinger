"use client";

import { useSyncExternalStore } from "react";

import { ago } from "@/lib/security-log";

const subscribe = () => () => {};

/**
 * When an event happened, as how long ago ("3 minutes ago"), reckoned from the moment the server drew the page, so the
 * words are the same in the browser and nothing moves; the exact moment is the title, for anyone who hovers, in the
 * reader's own time zone once the page is in the browser (in UTC, saying so, until then).
 */
export function EventTime({ value, now }: { value: string; now: number }) {
  const local = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  const date = new Date(value);
  const full = local
    ? date.toLocaleString(undefined, { dateStyle: "full", timeStyle: "long" })
    : date.toLocaleString("en-US", { dateStyle: "full", timeStyle: "long", timeZone: "UTC" });
  return (
    <time dateTime={value} title={full} className="text-sm whitespace-nowrap text-muted-foreground">
      {ago(value, now)}
    </time>
  );
}
