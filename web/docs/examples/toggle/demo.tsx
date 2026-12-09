import { PinIcon } from "lucide-react";

import { Toggle } from "@harbinger/ui/components/ui/toggle";

export default function ToggleDemo() {
  return (
    <Toggle aria-label="Pin to sidebar">
      <PinIcon />
    </Toggle>
  );
}
