"use client";

import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

/**
 * A moment, in the reader's own time zone and words ("Dec 8, 2026, 9:30 AM"). The server can't know either, so it
 * renders the moment in UTC, saying so, and the browser puts it in local time as soon as it hydrates: about the same
 * width, so nothing moves. The <time> carries the exact moment for machines, and its title for anyone who hovers.
 */
export function LocalTime({ value, withTime = false }: { value: string; withTime?: boolean }) {
  const local = useSyncExternalStore(
    subscribe,
    () => true,
    () => false,
  );
  const date = new Date(value);
  const style: Intl.DateTimeFormatOptions = withTime
    ? { dateStyle: "medium", timeStyle: "short" }
    : { dateStyle: "medium" };
  const text = local
    ? date.toLocaleString(undefined, style)
    : `${date.toLocaleString("en-US", { ...style, timeZone: "UTC" })}${withTime ? " UTC" : ""}`;
  const full = local
    ? date.toLocaleString(undefined, { dateStyle: "full", timeStyle: "long" })
    : date.toLocaleString("en-US", { dateStyle: "full", timeStyle: "long", timeZone: "UTC" });
  return (
    <time dateTime={value} title={full}>
      {text}
    </time>
  );
}
