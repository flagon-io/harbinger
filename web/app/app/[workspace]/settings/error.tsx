"use client";

import { useParams } from "next/navigation";

import { ErrorBoundaryPage } from "@harbinger/ui/components/error-state";

// A page of a workspace's settings that fails as it renders: in the settings' sidebar, so the way around stays, with a
// way to try again, the way to the workspace's home, and the error's ID for support (ErrorBoundaryPage, which reports
// it).
export default function WorkspaceSettingsError(props: { error: unknown; retry: () => void }) {
  const { workspace } = useParams<{ workspace: string }>();
  return <ErrorBoundaryPage {...props} landmark={false} home={`/${workspace}`} homeLabel="Workspace home" />;
}
