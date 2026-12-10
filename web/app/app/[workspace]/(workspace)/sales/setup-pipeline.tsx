"use client";

import { KanbanIcon } from "lucide-react";
import { useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import { setUpPipeline } from "./actions";

// Setting up the workspace's first pipeline, in one step: Sales, with the stages most businesses start from (Lead to
// Negotiation, then Won or Lost), and its board opens. One Idempotency-Key for the button's life, so a double click
// makes one pipeline.
export function SetUpPipeline({ slug, workspaceId }: { slug: string; workspaceId: string }) {
  const key = useRef<string>(null);
  const [pending, setPending] = useState(false);

  async function setUp() {
    key.current ??= crypto.randomUUID();
    setPending(true);
    // On success the action goes on to the board; only what went wrong comes back.
    const res = await setUpPipeline(slug, workspaceId, key.current);
    setPending(false);
    if (!res.ok) {
      toast.add({ title: "The pipeline wasn't set up", description: res.message, type: "error" });
    }
  }

  return (
    <Button size="sm" disabled={pending} onClick={setUp}>
      {pending ? <Spinner aria-hidden /> : <KanbanIcon aria-hidden data-icon="inline-start" />}
      Set up a pipeline
    </Button>
  );
}
