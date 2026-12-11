"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect } from "react";

// What's due today depends on where the reader is: the page asks the browser for its zone and puts it in the address
// (?tz=), so the server buckets tasks by the reader's day, and the address can be shared or reloaded as it is.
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
