"use client";

import { ErrorBoundaryPage } from "@harbinger/ui/components/error-state";

// A settings page that fails as it renders: in the settings' sidebar, so the way around stays, with a way to try again
// and the error's ID for support (ErrorBoundaryPage, which reports it).
export default function SettingsError(props: { error: unknown; retry: () => void }) {
  return <ErrorBoundaryPage {...props} landmark={false} home="/settings/profile" homeLabel="Your settings" />;
}
