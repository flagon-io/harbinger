import { SearchIcon } from "lucide-react";

import { Button } from "@harbinger/ui/components/ui/button";
import { Kbd, KbdGroup } from "@harbinger/ui/components/ui/kbd";

// A shortcut shown on the button it presses, hidden from screen readers, which announce aria-keyshortcuts instead.
export default function KbdInAButton() {
  return (
    <Button variant="outline" className="w-64 justify-start text-muted-foreground" aria-keyshortcuts="Control+K">
      <SearchIcon data-icon="inline-start" />
      Search records
      <KbdGroup className="ms-auto" aria-hidden>
        <Kbd>Ctrl</Kbd>
        <Kbd>K</Kbd>
      </KbdGroup>
    </Button>
  );
}
