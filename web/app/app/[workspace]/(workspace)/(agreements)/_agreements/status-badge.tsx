import { StatusBadge, type Tone } from "@harbinger/ui/components/status-badge";

import { agreementStatusLabel, occurrenceStatusLabel } from "@/lib/agreements";

// Where an agreement or an occurrence stands, as the workspace's one status badge: what's going on is live, what's
// stopped, done or let go is settled, what's still to come is pending, and what was missed failed.

const agreementTone: Record<string, Tone> = { active: "live", paused: "settled" };

export function AgreementStatusBadge({ status }: { status: string }) {
  return <StatusBadge tone={agreementTone[status] ?? "pending"}>{agreementStatusLabel(status)}</StatusBadge>;
}

const occurrenceTone: Record<string, Tone> = {
  booked: "live",
  completed: "settled",
  skipped: "settled",
  cancelled: "settled",
  missed: "failed",
};

export function OccurrenceStatusBadge({ status }: { status: string }) {
  return <StatusBadge tone={occurrenceTone[status] ?? "pending"}>{occurrenceStatusLabel(status)}</StatusBadge>;
}
