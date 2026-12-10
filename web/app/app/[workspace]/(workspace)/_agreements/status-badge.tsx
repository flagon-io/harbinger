import { Badge } from "@harbinger/ui/components/ui/badge";

import { agreementStatusLabel, visitStatusLabel } from "@/lib/agreements";

// Where an agreement or a visit stands, as a badge: what's going on in the plain one, what's stopped in the quiet
// one, and what ended in the outline, so a list's statuses read at a glance in either theme.

export function AgreementStatusBadge({ status }: { status: string }) {
  const variant = status === "active" ? "default" : status === "paused" ? "secondary" : "outline";
  return <Badge variant={variant}>{agreementStatusLabel(status)}</Badge>;
}

export function VisitStatusBadge({ status }: { status: string }) {
  const variant =
    status === "in_progress"
      ? "default"
      : status === "completed"
        ? "secondary"
        : status === "scheduled"
          ? "outline"
          : "ghost";
  return <Badge variant={variant}>{visitStatusLabel(status)}</Badge>;
}
