"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect } from "react";

/**
 * Puts the browser's time zone in the address (?tz=) when it doesn't say one, so the server knows which day is today
 * and plans in the zone the dispatcher's in. Draws nothing; the page's loading state shows meanwhile.
 */
export function ZoneGate() {
  const router = useRouter();
  const pathname = usePathname();
  const search = useSearchParams();
  useEffect(() => {
    const params = new URLSearchParams(search.toString());
    params.set("tz", Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC");
    router.replace(`${pathname}?${params}`);
  }, [router, pathname, search]);
  return null;
}
