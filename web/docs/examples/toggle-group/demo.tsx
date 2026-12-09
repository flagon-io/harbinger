import { LayoutGridIcon, ListIcon } from "lucide-react";

import { ToggleGroup, ToggleGroupItem } from "@harbinger/ui/components/ui/toggle-group";

// One of several: how a list of records is laid out.
export default function ToggleGroupDemo() {
  return (
    <ToggleGroup defaultValue={["list"]} variant="outline" aria-label="Layout">
      <ToggleGroupItem value="list" aria-label="List">
        <ListIcon />
      </ToggleGroupItem>
      <ToggleGroupItem value="grid" aria-label="Grid">
        <LayoutGridIcon />
      </ToggleGroupItem>
    </ToggleGroup>
  );
}
