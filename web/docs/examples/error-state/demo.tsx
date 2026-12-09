"use client";

import { ErrorState } from "@harbinger/ui/components/error-state";
import { toast } from "@harbinger/ui/components/ui/toast";

export default function ErrorStateDemo() {
  return (
    <ErrorState
      reference={{ label: "Error ID", id: "2481936502" }}
      onRetry={() => toast.add({ title: "Tried again" })}
      home={null}
    />
  );
}
