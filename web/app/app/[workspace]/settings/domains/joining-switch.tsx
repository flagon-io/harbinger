"use client";

import { useState, useTransition } from "react";

import { Switch } from "@harbinger/ui/components/ui/switch";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { Domain } from "@/lib/api";

import { setJoining } from "./actions";

// Whether anyone with a verified address at a verified domain may join the workspace without an invitation, for its
// owners: off until one turns it on. It changes as it's switched, nothing to save; refused, it goes back, with a toast
// saying why.
export function JoiningSwitch({ workspaceId, domain }: { workspaceId: string; domain: Domain }) {
  const [on, setOn] = useState(domain.joining_enabled);
  const [pending, start] = useTransition();
  return (
    <label className="flex items-center gap-2 text-sm">
      <Switch
        checked={on}
        disabled={pending}
        onCheckedChange={(next) => {
          setOn(next);
          start(async () => {
            const res = await setJoining(workspaceId, domain.id, next);
            if (!res.ok) {
              setOn(!next);
              toast.add({ title: "Joining didn't change", description: res.message, type: "error" });
              return;
            }
            toast.add({
              title: next
                ? `Anyone at ${domain.unicode} can join`
                : `People at ${domain.unicode} need an invitation again`,
              type: "success",
            });
          });
        }}
      />
      Anyone at {domain.unicode} can join
    </label>
  );
}
