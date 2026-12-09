import { Badge } from "@harbinger/ui/components/ui/badge";
import { cn } from "@harbinger/ui/lib/utils";

// Soon, on what's planned but not built: the design system's Badge, outlined in the border's color with the muted
// text's, so it reads in both themes without competing with what you can use. A screen reader hears "coming soon"
// from the row it's in, never the bare word, so the badge itself is hidden from it. Its own file, apart from the
// sidebar's SoonItem, so a page that shows only the badge (sign-in's buttons) doesn't ship the sidebar with it.
export function SoonBadge({ className }: { className?: string }) {
  return (
    <Badge aria-hidden variant="outline" className={cn("font-normal text-muted-foreground", className)}>
      Soon
    </Badge>
  );
}
