import { Badge } from "@harbinger/ui/components/ui/badge";

// Soon, on what's planned but not built: the design system's Badge in its outline, as every status that hasn't
// started is (StatusBadge's pending), with room for a layout class (hidden when a sidebar is collapsed). A screen
// reader hears "coming soon" from the row it's in, never the bare word, so the badge itself is hidden from it. Its own
// file, apart from the sidebar's SoonItem, so a page that shows only the badge (sign-in's buttons) doesn't ship the
// sidebar with it.
export function SoonBadge({ className }: { className?: string }) {
  return (
    <Badge aria-hidden variant="outline" className={className}>
      Soon
    </Badge>
  );
}
