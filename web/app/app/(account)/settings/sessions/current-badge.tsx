import { StatusBadge } from "@harbinger/ui/components/status-badge";

// The session this page was asked for with: yours, here.
export function CurrentBadge() {
  return <StatusBadge tone="live">This browser</StatusBadge>;
}
