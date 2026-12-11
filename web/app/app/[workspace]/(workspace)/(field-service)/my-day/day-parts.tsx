"use client";

import { MapPinnedIcon } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useSyncExternalStore } from "react";

import { buttonVariants } from "@harbinger/ui/components/ui/button";

import type { Address } from "@/lib/jobs";
import { type Point, mapsHref } from "@/lib/visits";

// The parts of My day that need the browser: its time zone, and its maps app.

/**
 * Puts the browser's time zone in the page's address (?tz=), keeping the day asked for, so the server can draw the
 * day as the person lives it when their resource has no zone of its own. Nothing to see; the page waits behind it.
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

const subscribe = () => () => {};

/**
 * Opens an address in the device's maps app: a geo: link (Android and most phones), or maps: on Apple's devices,
 * which don't take geo:. The server draws the geo: one; the browser swaps it once it knows which device it's on.
 */
export function MapsLink({ address, point, label }: { address: Address; point: Point | null; label: string }) {
  const apple = useSyncExternalStore(
    subscribe,
    () => /iPhone|iPad|iPod|Macintosh/.test(navigator.userAgent),
    () => false,
  );
  return (
    <a
      href={mapsHref(address, point, apple)}
      className={buttonVariants({ variant: "outline", size: "sm" })}
      aria-label={`Directions to ${label}`}
    >
      <MapPinnedIcon aria-hidden data-icon="inline-start" />
      Directions
    </a>
  );
}
