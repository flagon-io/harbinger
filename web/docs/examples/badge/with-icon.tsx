import { CheckIcon, ClockIcon } from "lucide-react";

import { Badge } from "@harbinger/ui/components/ui/badge";

export default function BadgeWithIcon() {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Badge variant="secondary">
        <CheckIcon data-icon="inline-start" aria-hidden />
        Verified
      </Badge>
      <Badge variant="outline">
        <ClockIcon data-icon="inline-start" aria-hidden />
        Expires in 3 days
      </Badge>
    </div>
  );
}
