import type { ReactNode } from "react";

import { Badge } from "@harbinger/ui/components/ui/badge";
import { Spinner } from "@harbinger/ui/components/ui/spinner";

import type { Tone } from "@/lib/workspace-exports";

// An export's or an import's state, as a badge: done well in the main color, under way with a spinner, gone wrong in
// the destructive color, and over and done with (expired, undone, discarded) quiet.
export function StateBadge({ tone, children }: { tone: Tone; children: ReactNode }) {
  switch (tone) {
    case "success":
      return <Badge>{children}</Badge>;
    case "working":
      return (
        <Badge variant="secondary">
          <Spinner aria-hidden data-icon="inline-start" />
          {children}
        </Badge>
      );
    case "failed":
      return <Badge variant="destructive">{children}</Badge>;
    case "quiet":
      return (
        <Badge variant="outline" className="text-muted-foreground">
          {children}
        </Badge>
      );
  }
}
