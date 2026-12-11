import type { ReactNode } from "react";

import { Badge } from "./ui/badge";

/**
 * What a state looks like, the same on every page: what's live or done well is the brand's (active, running,
 * installed, succeeded, current); what's settled is quiet (paused, completed, verified); what hasn't started is an
 * outline (scheduled, waiting, coming soon); what failed is danger. A page maps its own states to these four, never to
 * a badge's variant itself.
 */
export type Tone = "live" | "settled" | "pending" | "failed";

const variant = { live: "default", settled: "secondary", pending: "outline", failed: "destructive" } as const;

export function StatusBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <Badge variant={variant[tone]}>{children}</Badge>;
}
