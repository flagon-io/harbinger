import { Badge } from "@harbinger/ui/components/ui/badge";

import { agreementStatusLabel, occurrenceStatusLabel } from "@/lib/agreements";

// Where an agreement or an occurrence stands, as a badge: what's going on in the plain one, what's done or stopped in
// the quiet one, what's still to come in the outline, and what ended undone in the ghost, so a list's statuses read at
// a glance in either theme.

export function AgreementStatusBadge({ status }: { status: string }) {
  const variant = status === "active" ? "default" : status === "paused" ? "secondary" : "outline";
  return <Badge variant={variant}>{agreementStatusLabel(status)}</Badge>;
}

export function OccurrenceStatusBadge({ status }: { status: string }) {
  const variant =
    status === "booked"
      ? "default"
      : status === "completed"
        ? "secondary"
        : status === "upcoming" || status === "open"
          ? "outline"
          : "ghost";
  return <Badge variant={variant}>{occurrenceStatusLabel(status)}</Badge>;
}
