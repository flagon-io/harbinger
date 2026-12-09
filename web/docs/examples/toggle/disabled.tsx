import { LockIcon } from "lucide-react";

import { Toggle } from "@harbinger/ui/components/ui/toggle";

export default function ToggleDisabled() {
  return (
    <Toggle disabled aria-label="Lock">
      <LockIcon />
    </Toggle>
  );
}
