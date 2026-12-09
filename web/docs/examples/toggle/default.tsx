import { BoldIcon } from "lucide-react";

import { Toggle } from "@harbinger/ui/components/ui/toggle";

export default function ToggleDefault() {
  return (
    <Toggle aria-label="Bold">
      <BoldIcon />
    </Toggle>
  );
}
