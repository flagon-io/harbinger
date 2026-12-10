"use client";

import { useRouter } from "next/navigation";
import { useEffect, useTransition } from "react";

import { REFRESH_EVERY_MS } from "@/lib/workspace-exports";

// While something on the page is being made or worked on (an export built, an import checked, applied or undone), the
// page asks the server for itself again every few seconds, so its progress moves and it changes once it's done. Drawn
// only while there's something to wait for; it waits while the tab is hidden, and asks at once when it's shown again.
export function AutoRefresh() {
  const router = useRouter();
  const [, start] = useTransition();
  useEffect(() => {
    const ask = () => {
      if (document.visibilityState === "visible") {
        start(() => router.refresh());
      }
    };
    const timer = window.setInterval(ask, REFRESH_EVERY_MS);
    document.addEventListener("visibilitychange", ask);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", ask);
    };
  }, [router]);
  return null;
}
