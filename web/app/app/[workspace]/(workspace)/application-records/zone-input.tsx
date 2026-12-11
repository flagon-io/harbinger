"use client";

import { useSyncExternalStore } from "react";

const subscribe = () => () => {};

/**
 * The browser's time zone, sent with a form as `tz`, so the dates it names are read as the person lives them: the
 * server can't know their zone otherwise, and reads UTC until the browser says.
 */
export function ZoneInput() {
  const zone = useSyncExternalStore(
    subscribe,
    () => Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC",
    () => "UTC",
  );
  return <input type="hidden" name="tz" value={zone} />;
}
