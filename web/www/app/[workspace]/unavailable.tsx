"use client";

import { useRouter } from "next/navigation";
import { useTransition } from "react";

import { ErrorState } from "@harbinger/ui/components/error-state";

// A workspace the API couldn't answer for: down, slow or failing, which isn't the same as there being no such
// workspace (404). Trying again asks the server for the page afresh.
export function WorkspaceUnavailable({ requestId }: { requestId?: string }) {
  const router = useRouter();
  const [, start] = useTransition();
  return (
    <ErrorState
      title="This workspace can't be loaded just now"
      description="Harbinger didn't answer as it should. Nothing's lost; try again in a moment."
      reference={requestId ? { label: "Request ID", id: requestId } : undefined}
      onRetry={() => start(() => router.refresh())}
    />
  );
}
