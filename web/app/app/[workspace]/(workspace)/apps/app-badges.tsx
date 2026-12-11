import { BadgeCheckIcon } from "lucide-react";

import { StatusBadge } from "@harbinger/ui/components/status-badge";
import { Badge } from "@harbinger/ui/components/ui/badge";

import { progressLabel } from "@/lib/app-roadmap";
import type { InstallableApp } from "@/lib/apps";

// What an app's name is shown with, on the marketplace's cards and on its install screen: who it's by, whether this
// workspace has installed it, and, for one of Harbinger's own, how far along it is. Who it's by is the workspace's
// status badge where it's Harbinger (settled); another workspace's app is named in a plain outline badge.
export function AppBadges({
  app,
}: {
  app: Pick<InstallableApp, "by_harbinger" | "verified" | "workspace_name" | "installation_id" | "progress">;
}) {
  const progress = progressLabel(app.progress);
  return (
    <>
      {app.by_harbinger ? (
        <StatusBadge tone="settled">
          <BadgeCheckIcon aria-hidden data-icon="inline-start" />
          By Harbinger
        </StatusBadge>
      ) : (
        app.workspace_name && <Badge variant="outline">By {app.workspace_name}</Badge>
      )}
      {app.installation_id !== null && <StatusBadge tone="live">Installed</StatusBadge>}
      {progress && <StatusBadge tone="pending">{progress}</StatusBadge>}
    </>
  );
}
