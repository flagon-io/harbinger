"use client";

import { ArchiveIcon } from "lucide-react";
import { useRef, useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";
import { toast } from "@harbinger/ui/components/ui/toast";

import type { ActionResult } from "@/app/(account)/settings/_settings/action-result";
import { FailedAlert } from "@/app/(account)/settings/_settings/failed-alert";

import { requestExport } from "./actions";

// Starting an export: one press, one export, under one Idempotency-Key kept for a retry after a lost answer and made
// anew once it's worked. While one is being made the button is disabled, and says why under it. `busy` is the page's
// word for that, from the API.
export function ExportButton({ workspaceId, busy }: { workspaceId: string; busy: boolean }) {
  const key = useRef<string | null>(null);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState<ActionResult & { ok: false }>();

  async function start() {
    key.current ??= crypto.randomUUID();
    setPending(true);
    setFailed(undefined);
    const res = await requestExport(workspaceId, key.current);
    setPending(false);
    if (!res.ok) {
      setFailed(res);
      return;
    }
    key.current = null;
    toast.add({
      title: "Export started",
      description: "It's listed below as it's built, and you're emailed when it's ready to download.",
      type: "success",
    });
  }

  return (
    <div className="flex flex-col gap-3">
      <FailedAlert title="The export wasn't started" message={failed?.message} requestId={failed?.requestId} />
      <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-muted-foreground" id="export-state">
          {busy
            ? "An export is being made. You can start another once it's done."
            : "An export takes a moment or a few minutes, depending on how much the workspace holds."}
        </p>
        <Button onClick={start} disabled={busy || pending} aria-describedby="export-state" className="shrink-0">
          {pending ? <Spinner aria-hidden /> : <ArchiveIcon aria-hidden data-icon="inline-start" />}
          Export workspace
        </Button>
      </div>
    </div>
  );
}
