"use client";

import { MapPinnedIcon, UserPlusIcon } from "lucide-react";
import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useEffect, useState, useSyncExternalStore } from "react";

import { Button, buttonVariants } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { type Address, type Point, mapsHref } from "@/lib/agreements";

import { isStale } from "@/app/[workspace]/(workspace)/(agreements)/_agreements/write-result";
import { takeVisit } from "./actions";

// The parts of My day that need the browser: its time zone, its maps app, and taking a visit onto your day.

/**
 * Puts the browser's time zone in the page's address (?tz=), keeping the day asked for, so the server can draw the
 * day as the person lives it: it can't know their zone otherwise. Nothing to see; the page waits behind it.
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

/** Takes a visit nobody has yet onto your day, last on your route; told and reloaded when someone took it first. */
export function TakeVisit({
  workspaceId,
  visitId,
  version,
  userId,
  position,
  label,
}: {
  workspaceId: string;
  visitId: string;
  version: number;
  userId: string;
  position: number;
  label: string;
}) {
  const router = useRouter();
  const [pending, setPending] = useState(false);
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={pending}
      aria-label={`Take it: the visit at ${label}`}
      onClick={async () => {
        setPending(true);
        const res = await takeVisit(workspaceId, visitId, version, userId, position);
        setPending(false);
        if (res.ok) {
          toast.add({ title: `The visit at ${label} is on your day`, type: "success" });
        } else {
          toast.add({
            title: isStale(res) ? "Someone changed that visit first: here's the latest" : res.message,
            type: "error",
          });
          router.refresh();
        }
      }}
    >
      {pending ? <Spinner aria-hidden /> : <UserPlusIcon aria-hidden data-icon="inline-start" />}
      Take it
    </Button>
  );
}
