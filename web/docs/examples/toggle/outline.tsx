import { ItalicIcon } from "lucide-react";

import { Toggle } from "@harbinger/ui/components/ui/toggle";

export default function ToggleOutline() {
  return (
    <Toggle variant="outline" aria-label="Italic">
      <ItalicIcon />
    </Toggle>
  );
}
