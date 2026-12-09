"use client";

import { ErrorState } from "@harbinger/ui/components/error-state";

// Its words where the default doesn't fit: a section that couldn't load, with the API's request ID.
export default function ErrorStateCustomCopy() {
  return (
    <ErrorState
      title="Members couldn't load"
      description="The workspace didn't answer. Try again; if it keeps happening, send support the request ID."
      reference={{ label: "Request ID", id: "0193a5c2-7f1e-7c4b-9d2a-1b3c4d5e6f70" }}
      onRetry={() => undefined}
      home="/design-system/components/error-state"
    />
  );
}
