import { BadgeCheckIcon } from "lucide-react";

import { StatusBadge } from "@harbinger/ui/components/status-badge";

// An app we've verified the publisher of says so beside its name; one we haven't says nothing more, its host on the
// line under it saying who claims it.
export function VerifiedBadge({ verified }: { verified: boolean }) {
  if (!verified) {
    return null;
  }
  return (
    <StatusBadge tone="settled">
      <BadgeCheckIcon aria-hidden data-icon="inline-start" />
      Verified
    </StatusBadge>
  );
}
