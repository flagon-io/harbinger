import { StatusBadge } from "@harbinger/ui/components/status-badge";

// The four tones a page maps its own states to.
export default function StatusBadgeDemo() {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <StatusBadge tone="live">Active</StatusBadge>
      <StatusBadge tone="settled">Completed</StatusBadge>
      <StatusBadge tone="pending">Scheduled</StatusBadge>
      <StatusBadge tone="failed">Failed</StatusBadge>
    </div>
  );
}
