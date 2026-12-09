"use client";

import { useEffect } from "react";

import { ErrorState, errorReference } from "@harbinger/ui/components/error-state";

// Any page that fails as it renders: never a blank page, always a way to try again, and the error's ID for support.
// The server has already logged it, under the same ID; this logs it in the browser too.
export default function ErrorPage({ error, retry }: { error: unknown; retry: () => void }) {
  useEffect(() => {
    console.error(error);
  }, [error]);
  return <ErrorState reference={errorReference(error)} onRetry={retry} />;
}
