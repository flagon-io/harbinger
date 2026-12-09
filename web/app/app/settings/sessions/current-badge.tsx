import { Badge } from "@harbinger/ui/components/ui/badge";

// The session this page was asked for with: yours, here.
export function CurrentBadge() {
  return (
    <Badge variant="outline" className="border-brand/40 text-brand">
      <span aria-hidden className="size-1.5 rounded-full bg-current" />
      This browser
    </Badge>
  );
}
