"use client";

import { useState, useTransition } from "react";

import { Switch } from "@harbinger/ui/components/ui/switch";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Item } from "@/lib/catalog";

import { setItemActive } from "../actions";

// Whether the item is offered for anything new. It changes as it's switched, nothing to save; refused, it goes back,
// with a toast saying why. What already uses it keeps it either way.
export function ActiveSwitch({ workspaceId, item }: { workspaceId: string; item: Item }) {
  const [on, setOn] = useState(item.active);
  const [pending, start] = useTransition();
  return (
    <div className="flex items-center gap-2 text-sm">
      <Switch
        aria-labelledby="item-active-label"
        checked={on}
        disabled={pending}
        onCheckedChange={(next) => {
          setOn(next);
          start(async () => {
            const res = await setItemActive(workspaceId, item.id, next);
            if (!res.ok) {
              setOn(!next);
              toast.add({ title: "It didn't change", description: res.message, type: "error" });
              return;
            }
            toast.add({
              title: next ? `${item.name} is offered again` : `${item.name} isn't offered for anything new`,
              type: "success",
            });
          });
        }}
      />
      <span id="item-active-label">Active: offered for anything new</span>
    </div>
  );
}
