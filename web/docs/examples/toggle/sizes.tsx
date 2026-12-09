import { StarIcon } from "lucide-react";

import { Toggle } from "@harbinger/ui/components/ui/toggle";

export default function ToggleSizes() {
  return (
    <div className="flex items-center gap-2">
      <Toggle size="sm" variant="outline" aria-label="Star, small">
        <StarIcon />
      </Toggle>
      <Toggle variant="outline" aria-label="Star">
        <StarIcon />
      </Toggle>
      <Toggle size="lg" variant="outline" aria-label="Star, large">
        <StarIcon />
      </Toggle>
    </div>
  );
}
