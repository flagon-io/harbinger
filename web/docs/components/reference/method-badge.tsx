import { Badge } from "@harbinger/ui/components/ui/badge";
import { cn } from "@harbinger/ui/lib/utils";

import type { Method } from "@/lib/reference/operations";

// An operation's method, as a badge: reading is quiet, writing is the brand's, removing is destructive.
const variants: Record<Method, "secondary" | "default" | "outline" | "destructive"> = {
  get: "secondary",
  post: "default",
  put: "outline",
  patch: "outline",
  delete: "destructive",
};

export function MethodBadge({ method, className }: { method: Method; className?: string }) {
  return (
    <Badge variant={variants[method]} className={cn("font-mono tracking-wide uppercase", className)}>
      {method}
    </Badge>
  );
}
