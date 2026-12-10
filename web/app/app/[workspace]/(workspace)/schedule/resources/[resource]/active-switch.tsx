"use client";

import { useState, useTransition } from "react";

import { Switch } from "@harbinger/ui/components/ui/switch";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Resource } from "@/lib/schedule";

import { setResourceActive } from "../../actions";

// Whether the resource can be booked. It changes as it's switched, nothing to save; refused, it goes back, with a
// toast saying why. Its bookings stay either way.
export function ActiveSwitch({ workspaceId, resource }: { workspaceId: string; resource: Resource }) {
  const [on, setOn] = useState(resource.active);
  const [pending, start] = useTransition();
  return (
    <div className="flex items-center gap-2 text-sm">
      <Switch
        aria-labelledby="resource-active-label"
        checked={on}
        disabled={pending}
        onCheckedChange={(next) => {
          setOn(next);
          start(async () => {
            const res = await setResourceActive(workspaceId, resource.id, next);
            if (!res.ok) {
              setOn(!next);
              toast.add({ title: "It didn't change", description: res.message, type: "error" });
              return;
            }
            toast.add({
              title: next ? `${resource.name} can be booked again` : `${resource.name} can't be booked`,
              type: "success",
            });
          });
        }}
      />
      <span id="resource-active-label">Active: can be booked</span>
    </div>
  );
}
