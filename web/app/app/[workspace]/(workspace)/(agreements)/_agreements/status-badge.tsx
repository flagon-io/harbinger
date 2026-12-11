import { StatusBadge, type Tone } from "@harbinger/ui/components/status-badge";

import { agreementStatusLabel, visitStatusLabel } from "@/lib/agreements";

// Where an agreement or a visit stands, as the workspace's one status badge: what's going on is live, what's stopped
// or done is settled, and what hasn't started yet (or ended without happening) is pending.

const agreementTone: Record<string, Tone> = { active: "live", paused: "settled" };

export function AgreementStatusBadge({ status }: { status: string }) {
  return <StatusBadge tone={agreementTone[status] ?? "pending"}>{agreementStatusLabel(status)}</StatusBadge>;
}

const visitTone: Record<string, Tone> = { in_progress: "live", completed: "settled" };

export function VisitStatusBadge({ status }: { status: string }) {
  return <StatusBadge tone={visitTone[status] ?? "pending"}>{visitStatusLabel(status)}</StatusBadge>;
}
