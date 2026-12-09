"use client";

import { ErrorBoundaryPage } from "@harbinger/ui/components/error-state";

// A page of the site that fails as it renders: in the site's header and footer, so the way around stays, with a way to
// try again and the error's ID for support (ErrorBoundaryPage, which reports it).
export default function SiteError(props: { error: unknown; retry: () => void }) {
  return <ErrorBoundaryPage {...props} display />;
}
