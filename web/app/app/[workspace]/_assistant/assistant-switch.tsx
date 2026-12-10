"use client";

import { useState, useTransition } from "react";

import { Switch } from "@harbinger/ui/components/ui/switch";
import { toast } from "@harbinger/ui/components/ui/toast";

import { setAssistantEnabled } from "./actions";

/**
 * The workspace's switch for the assistant, on its General page, for its owners: changed as it's flipped, nothing to
 * save, and flipped back, with a toast saying why, should the API refuse it.
 */
export function AssistantSwitch({ workspaceId, enabled }: { workspaceId: string; enabled: boolean }) {
  const [on, setOn] = useState(enabled);
  const [pending, start] = useTransition();
  return (
    <Switch
      aria-label="Ask for everyone in the workspace"
      checked={on}
      disabled={pending}
      onCheckedChange={(next) => {
        setOn(next);
        start(async () => {
          const res = await setAssistantEnabled(workspaceId, next);
          if (!res.ok) {
            setOn(!next);
            toast.add({ title: "That wasn't changed", description: res.message, type: "error" });
            return;
          }
          toast.add({ title: next ? "Ask turned on" : "Ask turned off", type: "success" });
        });
      }}
    />
  );
}
