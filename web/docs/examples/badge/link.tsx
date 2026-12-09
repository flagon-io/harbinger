import Link from "next/link";

import { Badge } from "@harbinger/ui/components/ui/badge";

// A badge that goes somewhere renders as a link, and keeps a link's behavior.
export default function BadgeLink() {
  return (
    <Badge variant="link" render={<Link href="/design-system/components/badge" />}>
      3 open tasks
    </Badge>
  );
}
