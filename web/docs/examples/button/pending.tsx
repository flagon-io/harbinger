"use client";

import { useState } from "react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

// Busy while the save runs: disabled so it can't be sent twice, with a spinner in the label's place beside it.
export default function ButtonPending() {
  const [pending, setPending] = useState(false);
  return (
    <Button
      disabled={pending}
      onClick={() => {
        setPending(true);
        setTimeout(() => setPending(false), 1500);
      }}
    >
      {pending && <Spinner aria-hidden data-icon="inline-start" />}
      {pending ? "Saving…" : "Save changes"}
    </Button>
  );
}
