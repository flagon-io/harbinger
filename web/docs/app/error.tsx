"use client";

import { ErrorBoundaryPage } from "@harbinger/ui/components/error-state";

// Any page that fails as it renders, outside a frame of its own: never a blank page, always a way to try again, and
// the error's ID for support, the same ID as on the server's log line. ErrorBoundaryPage reports it to error tracking.
export default function ErrorPage(props: { error: unknown; retry: () => void }) {
  return <ErrorBoundaryPage {...props} />;
}
