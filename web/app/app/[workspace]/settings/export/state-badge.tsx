import type { ReactNode } from "react";

import { StatusBadge, type Tone as StatusTone } from "@harbinger/ui/components/status-badge";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { Tone } from "@/lib/workspace-exports";

// An export's or an import's state, as the workspace's one status badge: done well, or under way (with a spinner),
// live; gone wrong, failed; and over and done with (expired, undone, discarded), settled.
const tones: Record<Tone, StatusTone> = { success: "live", working: "live", failed: "failed", quiet: "settled" };

export function StateBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <StatusBadge tone={tones[tone]}>
      {tone === "working" && <Spinner aria-hidden data-icon="inline-start" />}
      {children}
    </StatusBadge>
  );
}
