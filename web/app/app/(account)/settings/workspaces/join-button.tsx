"use client";

import { useState, useTransition } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { joinWorkspace } from "./actions";

// Joining a workspace at your domain, from its row (named by the row's title, titleId): it goes there once you're in;
// refused, a toast says why.
export function JoinButton({ workspaceId, titleId }: { workspaceId: string; titleId: string }) {
  const [key] = useState(() => crypto.randomUUID());
  const [pending, start] = useTransition();
  return (
    <Button
      size="sm"
      id={`join-${workspaceId}`}
      aria-labelledby={`join-${workspaceId} ${titleId}`}
      disabled={pending}
      onClick={() =>
        start(async () => {
          const res = await joinWorkspace(workspaceId, key);
          if (res && !res.ok) {
            toast.add({ title: "You weren't added", description: res.message, type: "error" });
          }
        })
      }
    >
      {pending && <Spinner aria-hidden />}
      Join
    </Button>
  );
}
