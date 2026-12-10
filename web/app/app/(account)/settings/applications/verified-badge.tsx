import { BadgeCheckIcon } from "lucide-react";

import { Badge } from "@harbinger/ui/components/ui/badge";

// An app we've verified the publisher of says so beside its name; one we haven't says nothing more, its host on the
// line under it saying who claims it.
export function VerifiedBadge({ verified }: { verified: boolean }) {
  if (!verified) {
    return null;
  }
  return (
    <Badge variant="secondary">
      <BadgeCheckIcon aria-hidden data-icon="inline-start" />
      Verified
    </Badge>
  );
}
